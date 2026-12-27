package silencing

import (
	"path"
	"regexp"
	"sort"
	"strings"
)

// Marker is one silence found in a file.
type Marker struct {
	Line      int    // the line its comment or attribute starts on, from 1
	Tool      string // the tool the silence is for
	Rule      string // the rule, or * for every rule
	WholeFile bool   // the marker has no line limit
	Text      string // the comment or attribute on one line
}

var skipFolders = map[string]bool{".kogen": true, "vendor": true, "third_party": true, "node_modules": true, "deps": true,
	"testdata": true, "_build": true, "Pods": true, "Carthage": true}

var languages = map[string]string{
	".ex": "elixir", ".exs": "elixir", ".go": "go", ".swift": "swift",
	".js": "js", ".jsx": "js", ".mjs": "js", ".cjs": "js", ".ts": "js", ".tsx": "js", ".mts": "js", ".cts": "js",
	".py": "python", ".pyi": "python", ".rs": "rust", ".sh": "shell", ".bash": "shell",
}

// inFolderRead reports whether no folder of p is one that is not read.
func inFolderRead(p string) bool {
	dir := path.Dir(p)
	if dir == "." {
		return true
	}
	for _, part := range strings.Split(dir, "/") {
		if skipFolders[part] {
			return false
		}
	}
	return true
}

func languageOf(p string) string {
	if !inFolderRead(p) {
		return ""
	}
	return languages[strings.ToLower(path.Ext(p))]
}

var (
	headerGo  = regexp.MustCompile(`Code generated .* DO NOT EDIT`)
	headerTag = regexp.MustCompile(`@generated\b`)
)

// headerLine returns the 1-based line number and trimmed text of a generated-file header in
// the first 10 lines of text.
func headerLine(text string) (int, string, bool) {
	for i, ln := range strings.SplitN(text, "\n", 11) {
		if i == 10 {
			break
		}
		if headerGo.MatchString(ln) || headerTag.MatchString(ln) {
			return i + 1, strings.TrimSpace(ln), true
		}
	}
	return 0, "", false
}

// hasHeader reports a generated-file header in the first lines of text.
func hasHeader(text string) bool {
	_, _, ok := headerLine(text)
	return ok
}

// Find returns the markers of one file in order. A file that is not read has none.
func Find(file, text string) []Marker {
	lang := languageOf(file)
	if lang == "" || hasHeader(text) {
		return nil
	}
	l := newLexer(text)
	lex(l, lang, strings.ToLower(path.Ext(file)))
	var out []Marker
	for _, a := range l.attrs {
		for _, r := range rustRules(a.content) {
			out = append(out, Marker{Line: a.line, Tool: "rustc", Rule: r, WholeFile: a.inner && a.depth == 0, Text: a.text})
		}
	}
	for _, c := range l.comments {
		out = append(out, commentMarkers(lang, c, l.first)...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Line < out[j].Line })
	return out
}

func lex(l *lexer, lang, ext string) {
	switch lang {
	case "go":
		scanGo(l)
	case "js":
		scanJS(l, false, ext != ".ts" && ext != ".mts" && ext != ".cts")
	case "python":
		scanPy(l, false)
	case "elixir":
		scanEx(l, false)
	case "swift":
		scanSwift(l, false)
	case "rust":
		scanRust(l)
	case "shell":
		scanSh(l, false)
	}
}

var plain = regexp.MustCompile(`^[@A-Za-z0-9_.:/-]+$`)

// ruleOf reduces a name to the rule: its last part, or * for no name, a pattern that is no
// plain name, and (when all is set) the name all.
func ruleOf(name string, all bool) string {
	name = strings.TrimSpace(name)
	if name == "" || !plain.MatchString(name) || all && name == "all" {
		return "*"
	}
	if i := strings.LastIndexAny(name, "./:"); i >= 0 {
		name = name[i+1:]
	}
	if name == "" {
		return "*"
	}
	return name
}

// rulesOf is ruleOf for each name; no name is the rule *.
func rulesOf(names []string, all bool) []string {
	var out []string
	for _, n := range names {
		out = append(out, ruleOf(n, all))
	}
	if len(out) == 0 {
		out = []string{"*"}
	}
	return out
}

func splitCommas(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// lines returns the text of each line of the comment without its delimiters.
func (c comment) lines() []string {
	var out []string
	for _, ln := range strings.Split(c.body, "\n") {
		ln = strings.TrimSpace(ln)
		switch c.kind {
		case 'b':
			ln = strings.TrimLeft(ln, "*")
		case 'h':
			ln = strings.TrimLeft(ln, "#")
		case 's':
			ln = strings.TrimLeft(ln, "/")
		}
		out = append(out, strings.TrimSpace(ln))
	}
	return out
}

func (c comment) start() string {
	for _, ln := range c.lines() {
		if ln != "" {
			return ln
		}
	}
	return ""
}

// hashParts splits a # comment body on further # characters so markers after another # are
// checked as starts, per D2.
func (c comment) hashParts() []string {
	parts := strings.Split(c.body, "#")
	for i, p := range parts {
		parts[i] = strings.TrimSpace(p)
	}
	return parts
}

var oneLine = regexp.MustCompile(`\s*\n\s*`)

func (c comment) text() string { return oneLine.ReplaceAllString(c.raw, " ") }

// word is s when it begins with name followed by the end or a blank or one of seps.
func after(s, name, seps string) (string, bool) {
	if !strings.HasPrefix(s, name) {
		return "", false
	}
	rest := s[len(name):]
	if rest == "" || strings.ContainsRune(" \t"+seps, rune(rest[0])) {
		return rest, true
	}
	return "", false
}

func commentMarkers(lang string, c comment, first int) []Marker {
	var ms []Marker
	add := func(tool string, whole bool, rules ...string) {
		for _, r := range rules {
			ms = append(ms, Marker{Line: c.line, Tool: tool, Rule: r, WholeFile: whole, Text: c.text()})
		}
	}
	s := c.start()
	switch lang {
	case "elixir":
		for _, part := range c.hashParts() {
			elixirMarkers(part, add)
		}
	case "go":
		goMarkers(c, s, first, add)
	case "swift":
		swiftMarkers(c, s, add)
	case "js":
		jsMarkers(c, s, add)
	case "python":
		if c.kind == 'h' {
			for _, part := range c.hashParts() {
				pythonMarkers(c, part, first, add)
			}
		}
	case "shell":
		for _, part := range c.hashParts() {
			shellMarkers(c, part, first, add)
		}
	}
	return ms
}

type adder func(tool string, whole bool, rules ...string)

var quotedName = regexp.MustCompile(`"([^"]*)"`)

func elixirMarkers(s string, add adder) {
	if rest, ok := strings.CutPrefix(s, "credo:disable-for-"); ok {
		form, arg, _ := strings.Cut(rest, " ")
		switch {
		case form == "this-file", form == "next-line", form == "previous-line", strings.HasPrefix(form, "lines:"):
			add("credo", form == "this-file", credoRules(strings.TrimSpace(arg))...)
		}
		return
	}
	if rest, ok := after(s, "sobelow_skip", "["); ok {
		rest = strings.TrimSpace(rest)
		var names []string
		if strings.HasPrefix(rest, "[") {
			end := strings.IndexByte(rest, ']')
			if end < 0 {
				end = len(rest)
			}
			for _, m := range quotedName.FindAllStringSubmatch(rest[:end], -1) {
				names = append(names, m[1])
			}
		}
		add("sobelow", false, rulesOf(names, false)...)
	}
}

var (
	plainAlt  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.]*$`)
	credoName = regexp.MustCompile(`^[A-Z]\w*(\.[A-Z]\w*)*(,[A-Z]\w*(\.[A-Z]\w*)*)*,?$`)
)

// credoRules reads the check(s) or the /pattern/ a credo comment names.
func credoRules(arg string) []string {
	if arg == "" {
		return []string{"*"}
	}
	if !strings.HasPrefix(arg, "/") {
		words := strings.Fields(arg)
		var parts []string
		for i, w := range words {
			if i > 0 && !strings.HasSuffix(words[i-1], ",") && !strings.Contains(w, ".") {
				break
			}
			if !credoName.MatchString(w) {
				break
			}
			parts = append(parts, w)
		}
		if len(parts) == 0 {
			return []string{ruleOf(words[0], false)}
		}
		return rulesOf(splitCommas(strings.Join(parts, ",")), false)
	}
	end := 1
	for end < len(arg) && arg[end] != '/' {
		if arg[end] == '\\' {
			end++
		}
		end++
	}
	if end >= len(arg) {
		return []string{"*"}
	}
	var names []string
	for _, alt := range strings.Split(arg[1:end], "|") {
		alt = strings.ReplaceAll(alt, `\.`, ".")
		if !plainAlt.MatchString(alt) {
			return []string{"*"}
		}
		names = append(names, alt)
	}
	return rulesOf(names, false)
}

func goMarkers(c comment, s string, first int, add adder) {
	whole := first == 0 || c.line <= first
	if rest, ok := after(s, "nolint", ":"); ok {
		var names []string
		if list, ok := strings.CutPrefix(rest, ":"); ok {
			f := strings.Fields(list)
			if len(f) > 0 {
				names = splitCommas(f[0])
			}
		}
		add("golangci-lint", whole, rulesOf(names, true)...)
	}
	for _, kind := range []string{"lint:ignore", "lint:file-ignore"} {
		if rest, ok := after(s, kind, ""); ok {
			var names []string
			if f := strings.Fields(rest); len(f) > 0 {
				names = splitCommas(f[0])
			}
			add("staticcheck", kind == "lint:file-ignore", rulesOf(names, false)...)
		}
	}
	for _, ln := range c.lines() {
		if rest, ok := after(ln, "#nosec", ""); ok {
			var names []string
			for _, t := range strings.FieldsFunc(rest, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
				if !gosecRule.MatchString(t) {
					break
				}
				names = append(names, t)
			}
			add("gosec", whole, rulesOf(names, false)...)
			break
		}
	}
}

var gosecRule = regexp.MustCompile(`^G\d+$`)

var swiftDisable = regexp.MustCompile(`swiftlint:disable(?::(next|this|previous))?(?:\s|$)`)

func swiftMarkers(c comment, s string, add adder) {
	for _, ln := range c.lines() {
		if m := swiftDisable.FindStringSubmatchIndex(ln); m != nil {
			mod := ""
			if m[2] >= 0 {
				mod = ln[m[2]:m[3]]
			}
			var names []string
			for _, t := range strings.Fields(ln[m[1]:]) {
				if t == "-" || t == "--" {
					break
				}
				names = append(names, t)
			}
			add("swiftlint", mod == "", rulesOf(names, true)...)
		}
	}
	if rest, ok := strings.CutPrefix(s, "swift-format-ignore"); ok {
		switch {
		case rest == "-file" || strings.HasPrefix(rest, "-file "):
			add("swift-format", true, "*")
		case rest == "" || rest[0] == ' ' || rest[0] == '\t':
			add("swift-format", false, "*")
		case rest[0] == ':':
			add("swift-format", false, rulesOf(splitCommas(rest[1:]), false)...)
		}
	}
}

func jsMarkers(c comment, s string, add adder) {
	if strings.HasPrefix(s, "eslint-disable") {
		joined := s
		lines := c.lines()
		for i, ln := range lines {
			if ln != "" {
				var keep []string
				for _, l := range lines[i:] {
					if l != "" {
						keep = append(keep, l)
					}
				}
				joined = strings.Join(keep, " ")
				break
			}
		}
		rest, _ := strings.CutPrefix(joined, "eslint-disable")
		for _, suffix := range []string{"-next-line", "-line", ""} {
			if args, ok := after(rest, suffix, ""); ok {
				if i := strings.Index(" "+args, " --"); i >= 0 {
					args = args[:max(i-1, 0)]
				}
				add("eslint", suffix == "", rulesOf(splitCommas(args), false)...)
				break
			}
		}
		return
	}
	for _, form := range []string{"biome-ignore-all", "biome-ignore-start", "biome-ignore"} {
		if rest, ok := after(s, form, ""); ok {
			category, _, _ := strings.Cut(rest, ":")
			var names []string
			if f := strings.Fields(category); len(f) > 0 && f[0] != "lint" {
				names = f[:1]
			}
			add("biome", form != "biome-ignore", rulesOf(names, false)...)
			return
		}
	}
	for _, name := range []string{"ts-ignore", "ts-expect-error", "ts-nocheck"} {
		if _, ok := after(s, "@"+name, ""); ok {
			add("typescript", name == "ts-nocheck", name)
		}
	}
}

var (
	noqaList   = regexp.MustCompile(`^[A-Za-z]+[0-9]+$`)
	fileNoqa   = regexp.MustCompile(`(?i)^(?:flake8|ruff):\s*noqa(?:\s*:\s*([^#]*))?(?:\s|$|#)`)
	typeIgnore = regexp.MustCompile(`^type:\s*ignore(?:\[([^\]]*)\])?(?:\s|$|#)`)
	pyright    = regexp.MustCompile(`^pyright:\s*ignore(?:\[([^\]]*)\])?(?:\s|$|#)`)
	pylint     = regexp.MustCompile(`pylint:\s*(disable|disable-next)\s*=\s*([^;#]*)`)
)

func noqaRules(list string) []string {
	var names []string
	for _, t := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
		if !noqaList.MatchString(t) {
			break
		}
		names = append(names, t)
	}
	return rulesOf(names, false)
}

func pythonMarkers(c comment, s string, first int, add adder) {
	if c.kind != 'h' {
		return
	}
	if m := fileNoqa.FindStringSubmatch(s); m != nil {
		add("noqa", true, noqaRules(m[1])...)
	} else if _, ok := after(strings.ToLower(s), "noqa", ":"); ok {
		rest := s[len("noqa"):]
		var rules []string
		if list, ok := strings.CutPrefix(rest, ":"); ok {
			rules = noqaRules(list)
		} else {
			rules = []string{"*"}
		}
		add("noqa", false, rules...)
	}
	if m := typeIgnore.FindStringSubmatch(s); m != nil {
		add("mypy", first == 0 || c.line < first, rulesOf(splitCommas(m[1]), false)...)
	}
	if m := pyright.FindStringSubmatch(s); m != nil {
		add("pyright", false, rulesOf(splitCommas(m[1]), false)...)
	}
	for _, m := range pylint.FindAllStringSubmatch(s, -1) {
		var names []string
		for _, p := range splitCommas(m[2]) {
			if f := strings.Fields(p); len(f) > 0 {
				names = append(names, f[0])
			}
		}
		add("pylint", m[1] == "disable" && c.own && c.col == 0, rulesOf(names, true)...)
	}
}

var shellRange = regexp.MustCompile(`^SC\d+-SC\d+$`)

func shellMarkers(c comment, s string, first int, add adder) {
	rest, ok := after(s, "shellcheck", "")
	if !ok {
		return
	}
	var names []string
	for _, t := range strings.Fields(rest) {
		key, value, ok := strings.Cut(t, "=")
		if !ok {
			break
		}
		if key != "disable" {
			continue
		}
		for _, n := range splitCommas(value) {
			if shellRange.MatchString(n) {
				n = "*"
			}
			names = append(names, n)
		}
	}
	if len(names) > 0 {
		add("shellcheck", c.own && (first == 0 || c.line < first), rulesOf(names, true)...)
	}
}

// rustRules returns the rules of the allow and expect attributes in an attribute's content,
// also inside cfg_attr.
func rustRules(content string) []string {
	content = strings.TrimSpace(content)
	name, args, ok := strings.Cut(content, "(")
	if !ok {
		return nil
	}
	args = strings.TrimSuffix(strings.TrimSpace(args), ")")
	switch strings.TrimSpace(name) {
	case "allow", "expect":
		var names []string
		for _, it := range splitTop(args) {
			if it != "" && !strings.Contains(it, "=") {
				names = append(names, it)
			}
		}
		return rulesOf(names, false)
	case "cfg_attr":
		var out []string
		for _, it := range splitTop(args)[1:] {
			out = append(out, rustRules(it)...)
		}
		return out
	}
	return nil
}

// splitTop splits at the commas outside parentheses and strings.
func splitTop(s string) []string {
	var out []string
	depth, start, quote := 0, 0, false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && quote:
			i++
		case c == '"':
			quote = !quote
		case quote:
		case c == '(' || c == '[':
			depth++
		case c == ')' || c == ']':
			depth--
		case c == ',' && depth == 0:
			out = append(out, strings.TrimSpace(s[start:i]))
			start = i + 1
		}
	}
	return append(out, strings.TrimSpace(s[start:]))
}
