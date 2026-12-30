package project

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"

	"github.com/KogenAI/kogen-loop/sys"
)

type ProtectedEdit struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

type ProtectedEditMistake struct {
	Line int
	Text string
}

type StartFileReader func(rel string) (data []byte, mode fs.FileMode, exists bool, err error)

const protectedEditPrefix = "This change edits protected"

var (
	protectedEditLine = regexp.MustCompile(`^This change edits protected file (.*?): (.*)\.$`)
	fenceLine         = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")
	topHeadingLine    = regexp.MustCompile(`^ {0,3}#{1,2}([ \t]|$)`)
	undeclaredHeads   = []string{"## Source comparison", "## Feasibility", "## Tests"}
)

func ProtectedEdits(text string) ([]ProtectedEdit, []ProtectedEditMistake) {
	var edits []ProtectedEdit
	var mistakes []ProtectedEditMistake
	fence, inComment, inUndeclaredSection := "", false, false
	for n, line := range strings.Split(strings.TrimPrefix(text, "\uFEFF"), "\n") {
		line = strings.TrimRight(line, " \r")
		if fence != "" {
			if closesFence(line, fence) {
				fence = ""
			}
			continue
		}
		startsInComment := inComment
		if !startsInComment {
			if strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t") {
				continue
			}
			if m := fenceLine.FindStringSubmatch(line); m != nil && (m[1][0] != '`' || !strings.Contains(m[2], "`")) {
				fence = m[1]
				continue
			}
			if topHeadingLine.MatchString(line) {
				inUndeclaredSection = slices.Contains(undeclaredHeads, strings.TrimSpace(line))
			}
		}
		inComment = commentOpenAfter(line, inComment)
		if startsInComment || inUndeclaredSection || !strings.HasPrefix(line, protectedEditPrefix) {
			continue
		}
		if m := protectedEditLine.FindStringSubmatch(line); m != nil && strings.TrimSpace(m[2]) != "" {
			edits = append(edits, ProtectedEdit{Path: m[1], Reason: strings.TrimSpace(m[2])})
			continue
		}
		mistakes = append(mistakes, ProtectedEditMistake{Line: n + 1, Text: line})
	}
	return edits, mistakes
}

func closesFence(line, fence string) bool {
	m := fenceLine.FindStringSubmatch(line)
	return m != nil && strings.HasPrefix(m[1], fence) && strings.TrimSpace(m[2]) == ""
}

func commentOpenAfter(line string, open bool) bool {
	for {
		if open {
			_, rest, closed := strings.Cut(line, "-->")
			if !closed {
				return true
			}
			line, open = rest, false
			continue
		}
		start := commentStartOutsideCode(line)
		if start < 0 {
			return false
		}
		line, open = line[start+len("<!"):], true
	}
}

func commentStartOutsideCode(line string) int {
	for i := 0; i < len(line); i++ {
		if strings.HasPrefix(line[i:], "<!--") {
			return i
		}
		if line[i] != '`' {
			continue
		}
		ticks := len(line[i:]) - len(strings.TrimLeft(line[i:], "`"))
		if end := strings.Index(line[i+ticks:], line[i:i+ticks]); end >= 0 {
			i += end + ticks
		}
		i += ticks - 1
	}
	return -1
}

func ValidateProtectedEdits(root, slug string, cfg *Config, intent *Intent) ([]ProtectedEdit, error) {
	edits, mistakes := ProtectedEdits(intent.Text)
	var problems []string
	for _, m := range mistakes {
		problems = append(problems, fmt.Sprintf("intent.md line %d: %q must be `%s file <path>: <reason>.`", m.Line, m.Text, protectedEditPrefix))
	}
	var baseline, earlierAccepted []string
	if len(edits) > 0 {
		var err error
		if baseline, err = Baseline(root, slug, cfg); err != nil {
			return nil, err
		}
		if earlierAccepted, err = earlierAcceptance(root, slug); err != nil {
			return nil, err
		}
	}
	declarations := map[string]int{}
	for _, edit := range edits {
		p := edit.Path
		refuse := func(reason string) { problems = append(problems, fmt.Sprintf("%q %s", p, reason)) }
		declarations[p]++
		if declarations[p] > 1 {
			if declarations[p] == 2 {
				refuse("is declared twice")
			}
			continue
		}
		switch {
		case strings.ContainsAny(p, "*?"):
			refuse("is a wildcard, not an exact path")
			continue
		case !normalPath(p):
			refuse("is not a normal repository-relative path")
			continue
		case hasGitComponent(p):
			refuse("has a .git component")
			continue
		}
		if strings.HasPrefix(strings.ToLower(p)+"/", path.Dir(LocalModelsPath)+"/") {
			refuse("is in local custody")
		}
		if strings.HasPrefix(p+"/", IntentDir(slug)+"/") || slices.Contains(intent.Acceptance, p) {
			refuse("belongs to this Intent")
		}
		if regexp.MustCompile(`This change retires ` + regexp.QuoteMeta(p) + `\.(\s|$)`).MatchString(intent.Text) {
			refuse("is also retired by this Intent")
		}
		_, err := exactRegular(root, p)
		present := !errors.Is(err, fs.ErrNotExist)
		if err != nil && present {
			refuse("cannot be edited: " + err.Error())
		}
		protected := p == ModelsPath || slices.Contains(baseline, p) ||
			slices.ContainsFunc(cfg.Protect, func(entry string) bool { return protectMatcher(entry)(p) }) ||
			present && (inOtherIntentDir(p, slug) || slices.Contains(earlierAccepted, p))
		if !protected {
			refuse("is not a protected path")
		}
	}
	if len(problems) > 0 {
		e := sys.Fail("intent", "protected_edits", "the Intent's protected file edits cannot be allowed", 1)
		e.Lines = problems
		return nil, e
	}
	slices.SortFunc(edits, func(a, b ProtectedEdit) int { return strings.Compare(a.Path, b.Path) })
	return edits, nil
}

func inOtherIntentDir(p, slug string) bool {
	rest, inIntents := strings.CutPrefix(p, IntentDir(""))
	other, _, nested := strings.Cut(rest, "/")
	return inIntents && nested && other != slug
}

func earlierAcceptance(root, slug string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, IntentDir("")))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var listed []string
	for _, entry := range entries {
		if entry.Name() == slug || !IntentExists(root, entry.Name()) {
			continue
		}
		other, err := LoadIntent(root, entry.Name())
		if err != nil {
			return nil, err
		}
		listed = append(listed, other.Acceptance...)
	}
	return listed, nil
}

func intentSlugPath(slug string) bool {
	return protectedPath(slug) && !strings.Contains(slug, "/")
}

func protectedPath(p string) bool { return normalPath(p) && !hasGitComponent(p) }

func normalPath(p string) bool {
	return cleanRelative(p) && filepath.IsLocal(p) && !strings.ContainsAny(p, "\\\x00")
}

func hasGitComponent(p string) bool {
	return slices.ContainsFunc(strings.Split(p, "/"), func(part string) bool { return strings.EqualFold(part, ".git") })
}

var (
	errThroughSymlink = errors.New("it is a symlink or is reached through one")
	errNotRegularFile = errors.New("it is not a regular file")
)

func exactRegular(root, p string) (fs.FileInfo, error) {
	if !protectedPath(p) {
		return nil, fs.ErrInvalid
	}
	parts := strings.Split(p, "/")
	for n, part := range parts {
		root = filepath.Join(root, part)
		fi, err := os.Lstat(root)
		if err != nil {
			return nil, err
		}
		if fi.Mode()&fs.ModeSymlink != 0 {
			return nil, errThroughSymlink
		}
		if n == len(parts)-1 && fi.Mode().IsRegular() {
			return fi, nil
		}
		if n == len(parts)-1 || !fi.IsDir() {
			return nil, errNotRegularFile
		}
	}
	return nil, fs.ErrInvalid
}

type fileState struct {
	data   []byte
	mode   fs.FileMode
	exists bool
}

func readCandidate(root, rel string) (fileState, error) {
	info, err := exactRegular(root, rel)
	if errors.Is(err, fs.ErrNotExist) {
		return fileState{}, nil
	}
	if err != nil {
		return fileState{}, err
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok && stat.Nlink > 1 {
		return fileState{}, errors.New("it has more than one hard link")
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return fileState{}, err
	}
	return fileState{data: data, mode: info.Mode(), exists: true}, nil
}

func CheckProtectedEdits(startCfg *Config, readStart StartFileReader, candidateRoot string, allowed []ProtectedEdit) []string {
	var problems []string
	for _, edit := range allowed {
		for _, problem := range checkProtectedEdit(startCfg, readStart, candidateRoot, edit) {
			problems = append(problems, edit.Path+": "+problem)
		}
	}
	return problems
}

func checkProtectedEdit(startCfg *Config, readStart StartFileReader, root string, edit ProtectedEdit) []string {
	if !protectedPath(edit.Path) {
		return []string{"is not a normal repository-relative path"}
	}
	data, mode, exists, err := readStart(edit.Path)
	if err != nil {
		return []string{"cannot read the start file: " + err.Error()}
	}
	before := fileState{data: data, mode: mode, exists: exists}
	after, err := readCandidate(root, edit.Path)
	if err != nil {
		return []string{"refused candidate file: " + err.Error()}
	}
	if !after.exists {
		if !before.exists || edit.Path == ModelsPath && reasonHasVerb(edit.Reason, "remove", "delete", "retire", "drop") {
			return nil
		}
		return []string{"must not be deleted"}
	}
	if before.exists && bytes.Equal(before.data, after.data) && before.mode&0o111 == after.mode&0o111 {
		return nil
	}
	var problems []string
	switch edit.Path {
	case ConfigPath:
		problems = configEditProblems(startCfg, after.data, edit.Reason)
	case ModelsPath:
		problems = modelsEditProblems(after.data)
	}
	switch name := path.Base(edit.Path); name {
	case "package.json":
		problems = append(problems, packageManifestProblems(before, after.data, edit.Reason)...)
	case "go.mod":
		problems = append(problems, goModProblems(before, after.data, edit.Reason)...)
	case "mix.exs":
		problems = append(problems, mixProblems(before, after.data, edit.Reason)...)
	case "pyproject.toml":
		problems = append(problems, tomlProblems(before, after.data, edit.Reason,
			"tool.ruff", "tool.pytest", "tool.mypy", "tool.pylint", "tool.flake8", "tool.black", "tool.isort", "tool.coverage")...)
	case "Cargo.toml":
		problems = append(problems, tomlProblems(before, after.data, edit.Reason, "lints", "workspace.lints", "test", "profile.test")...)
	case "package-lock.json":
		problems = append(problems, packageLockProblems(root, edit.Path, after.data)...)
	case "go.sum":
		problems = append(problems, goSumProblems(root, edit.Path, after.data)...)
	default:
		if isLockfile(name) && len(bytes.TrimSpace(after.data)) == 0 {
			problems = append(problems, "lockfile must not be empty")
		}
	}
	if isCheckScript(startCfg, edit.Path) {
		problems = append(problems, scriptProblems(before, after)...)
	}
	return problems
}

func reasonNames(reason, word string) bool {
	joins := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' }
	for from := 0; ; {
		found := strings.Index(reason[from:], word)
		if found < 0 {
			return false
		}
		start := from + found
		before, _ := utf8.DecodeLastRuneInString(reason[:start])
		after, _ := utf8.DecodeRuneInString(reason[start+len(word):])
		if !joins(before) && !joins(after) {
			return true
		}
		from = start + 1
	}
}

func reasonHasVerb(reason string, verbs ...string) bool {
	lower := strings.ToLower(reason)
	return slices.ContainsFunc(verbs, func(verb string) bool { return reasonNames(lower, verb) })
}

type guardedFlag struct {
	name    string
	pattern *regexp.Regexp
}

func flagWithValue(name, body string) guardedFlag {
	return guardedFlag{name, regexp.MustCompile(`(?:^|[\s'"=;&|()])` + body + `(?:$|[\s'"=;&|()])`)}
}

var (
	guardedFlags = []guardedFlag{
		flagWithValue("--strict", "--strict"),
		flagWithValue("--warnings-as-errors", "--warnings-as-errors"),
		flagWithValue("--max-warnings", "--max-warnings"),
		{"-Werror", regexp.MustCompile(`(?:^|[\s'"=;&|()])-Werror(?:$|[\s'";&|()])`)},
		flagWithValue("-D warnings", `-D\s*warnings`),
		flagWithValue("--check", "--check"),
		flagWithValue("--check-formatted", "--check-formatted"),
		flagWithValue("--frozen-lockfile", "--frozen-lockfile"),
		flagWithValue("--frozen", "--frozen"),
		flagWithValue("--locked", "--locked"),
	}
	swallowedError = regexp.MustCompile(`(?m)\|\|[ \t]*(?:true|:|exit[ \t]+0)(?:$|[\s;&|()<>'"}])`)
)

func commandProblems(run string, replaced []string) []string {
	var problems []string
	switch strings.Join(strings.Fields(run), " ") {
	case "", "true", ":", "exit 0":
		problems = append(problems, fmt.Sprintf("command %q does nothing", run))
	}
	if swallowedError.MatchString(run) {
		problems = append(problems, fmt.Sprintf("command %q swallows errors", run))
	}
	if slices.ContainsFunc(strings.Fields(run), func(word string) bool {
		word = strings.TrimLeft(word, `'"`)
		return strings.HasPrefix(word, "-skip") || strings.HasPrefix(word, "--skip")
	}) {
		problems = append(problems, fmt.Sprintf("command %q skips work", run))
	}
	for _, flag := range guardedFlags {
		if !flag.pattern.MatchString(run) && slices.ContainsFunc(replaced, flag.pattern.MatchString) {
			problems = append(problems, fmt.Sprintf("command %q drops the flag %s", run, flag.name))
		}
	}
	return problems
}

func configEditProblems(start *Config, data []byte, reason string) []string {
	cfg, err := ParseConfig(string(data), ConfigPath)
	if err != nil {
		var failure *sys.Error
		if errors.As(err, &failure) && len(failure.Lines) > 0 {
			return failure.Lines
		}
		return []string{err.Error()}
	}
	var problems []string
	add := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }
	if len(cfg.Checks) == 0 {
		add("commands.checks must not be empty")
	}
	for _, variable := range []string{"KOGEN_ACCEPTANCE_FEATURES", "KOGEN_ACCEPTANCE_REPORT"} {
		if acceptanceUses(start, variable) && !acceptanceUses(cfg, variable) {
			add("commands.acceptance.run must keep $%s", variable)
		}
	}
	mayRemoveChecks := reasonHasVerb(reason, "remove", "delete", "retire", "drop", "replace")
	for _, old := range start.Checks {
		kept := slices.ContainsFunc(cfg.Checks, func(c Check) bool { return c.Name == old.Name && c.Run == old.Run })
		if !kept && !(mayRemoveChecks && reasonNames(reason, old.Name)) {
			add("check %s must keep its name and command (to allow this, the reason must name %s and include remove, delete, retire, drop or replace)", old.Name, old.Name)
		}
	}
	for _, check := range cfg.Checks {
		var prior Check
		if i := slices.IndexFunc(start.Checks, func(c Check) bool { return c.Name == check.Name }); i >= 0 {
			prior = start.Checks[i]
		}
		for _, command := range []struct{ before, after string }{{prior.Run, check.Run}, {prior.Affected, check.Affected}} {
			if command.after == "" || command.after == command.before {
				continue
			}
			var replaced []string
			if command.before != "" {
				replaced = []string{command.before}
			}
			for _, problem := range commandProblems(command.after, replaced) {
				add("check %s: %s", check.Name, problem)
			}
		}
	}
	for _, list := range []struct {
		key           string
		before, after []string
	}{{"setup", start.Setup, cfg.Setup}, {"fix", start.Fix, cfg.Fix}} {
		removed := missingFrom(list.after, list.before)
		if !reasonNames(reason, list.key) {
			for _, entry := range removed {
				add("commands.%s must keep %q (to allow this, the reason must name %s)", list.key, entry, list.key)
			}
		}
		for _, command := range missingFrom(list.before, list.after) {
			replaced := slices.DeleteFunc(slices.Clone(removed), func(old string) bool { return firstWord(old) != firstWord(command) })
			for _, problem := range commandProblems(command, replaced) {
				add("commands.%s: %s", list.key, problem)
			}
		}
	}
	if !reasonNames(reason, "protect") {
		for _, entry := range missingFrom(cfg.Protect, start.Protect) {
			add("protect must keep %q (to allow this, the reason must name protect)", entry)
		}
	}
	return problems
}

func acceptanceUses(cfg *Config, variable string) bool {
	return cfg.Acceptance != nil && (strings.Contains(cfg.Acceptance.Run, "$"+variable) || strings.Contains(cfg.Acceptance.Run, "${"+variable))
}

func missingFrom(have, want []string) []string {
	return slices.DeleteFunc(slices.Clone(want), func(entry string) bool { return slices.Contains(have, entry) })
}

func firstWord(command string) string {
	words := strings.Fields(command)
	if len(words) == 0 {
		return ""
	}
	return words[0]
}

func modelsEditProblems(data []byte) []string {
	var out []string
	_, problems := parseModelsFile(string(data))
	for _, p := range problems {
		out = append(out, fmt.Sprintf("line %d: %s", p.line, p.msg))
	}
	return out
}

func jsonObject(data []byte) (map[string]any, error) {
	var object map[string]any
	if err := json.Unmarshal(data, &object); err != nil {
		return nil, fmt.Errorf("not a JSON object: %w", err)
	}
	if object == nil {
		return nil, errors.New("not a JSON object")
	}
	return object, nil
}

func packageScripts(manifest map[string]any) (map[string]any, bool) {
	value, present := manifest["scripts"]
	scripts, isObject := value.(map[string]any)
	return scripts, isObject || !present
}

func packageManifestProblems(before fileState, data []byte, reason string) []string {
	manifest, err := jsonObject(data)
	if err != nil {
		return []string{err.Error()}
	}
	prior := map[string]any{}
	if before.exists {
		if prior, err = jsonObject(before.data); err != nil {
			return []string{"start file is " + err.Error()}
		}
	}
	scripts, ok := packageScripts(manifest)
	if !ok {
		return []string{"scripts must be an object"}
	}
	priorScripts, _ := packageScripts(prior)
	var problems []string
	if !reasonNames(reason, "scripts") {
		for _, name := range slices.Sorted(maps.Keys(priorScripts)) {
			if !reflect.DeepEqual(scripts[name], priorScripts[name]) {
				problems = append(problems, "scripts."+name+" must keep its value")
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(scripts)) {
		if old, present := priorScripts[name]; present && reflect.DeepEqual(old, scripts[name]) {
			continue
		}
		command, isString := scripts[name].(string)
		if !isString {
			problems = append(problems, "scripts."+name+" must be a string")
			continue
		}
		for _, problem := range commandProblems(command, nil) {
			problems = append(problems, "scripts."+name+": "+problem)
		}
	}
	for _, key := range []string{"eslintConfig", "prettier", "jest", "vitest", "biome"} {
		old, had := prior[key]
		value, has := manifest[key]
		if before.exists && !reasonNames(reason, key) && (had != has || !reflect.DeepEqual(old, value)) {
			problems = append(problems, key+" must stay equal")
		}
	}
	return problems
}

type moduleVersion struct{ Path, Version string }

type goModFile struct {
	Module  *struct{ Path, Deprecated string }
	Require []moduleVersion
	Replace []struct{ Old, New moduleVersion }
	Exclude []moduleVersion
}

func readGoMod(data []byte) (mod goModFile, err error) {
	dir, err := os.MkdirTemp("", "kogen-go-mod-")
	if err != nil {
		return mod, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	file := filepath.Join(dir, "go.mod")
	if err := os.WriteFile(file, data, 0o600); err != nil {
		return mod, err
	}
	cmd := exec.Command("go", "mod", "edit", "-json", file)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "GOTOOLCHAIN=local")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return mod, fmt.Errorf("go.mod cannot be read: %w: %s", err, strings.TrimSpace(strings.ReplaceAll(stderr.String(), file, "go.mod")))
	}
	return mod, json.Unmarshal(out, &mod)
}

func (m goModFile) guardedDirectives() map[string][]string {
	directives := map[string][]string{}
	if m.Module != nil {
		directives["module"] = []string{fmt.Sprintf("%q %q", m.Module.Path, m.Module.Deprecated)}
	}
	for _, r := range m.Replace {
		directives["replace"] = append(directives["replace"], fmt.Sprintf("%q %q %q %q", r.Old.Path, r.Old.Version, r.New.Path, r.New.Version))
	}
	for _, x := range m.Exclude {
		directives["exclude"] = append(directives["exclude"], fmt.Sprintf("%q %q", x.Path, x.Version))
	}
	slices.Sort(directives["replace"])
	slices.Sort(directives["exclude"])
	return directives
}

func (m goModFile) requiresUnreplaced() bool {
	return slices.ContainsFunc(m.Require, func(required moduleVersion) bool {
		return !slices.ContainsFunc(m.Replace, func(r struct{ Old, New moduleVersion }) bool {
			return r.Old.Path == required.Path && (r.Old.Version == "" || r.Old.Version == required.Version)
		})
	})
}

func goModProblems(before fileState, data []byte, reason string) []string {
	mod, err := readGoMod(data)
	if err != nil {
		return []string{err.Error()}
	}
	if !before.exists {
		return nil
	}
	prior, err := readGoMod(before.data)
	if err != nil {
		return []string{"start " + err.Error()}
	}
	old, current := prior.guardedDirectives(), mod.guardedDirectives()
	var problems []string
	for _, directive := range []string{"module", "replace", "exclude"} {
		if !reasonNames(reason, directive) && !slices.Equal(old[directive], current[directive]) {
			problems = append(problems, directive+" directives must stay equal")
		}
	}
	return problems
}

var mixAliasesStart = regexp.MustCompile(`aliases:|^\s*defp?\s+aliases\b`)

func mixWarningLines(data []byte) []string {
	var guarded []string
	for _, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, "warnings_as_errors") {
			guarded = append(guarded, strings.TrimSpace(line))
		}
	}
	return guarded
}

func mixAliasLines(data []byte) []string {
	lines := strings.Split(string(data), "\n")
	indent := func(line string) int { return len(line) - len(strings.TrimLeft(line, " \t")) }
	var guarded []string
	for i, line := range lines {
		if !mixAliasesStart.MatchString(line) {
			continue
		}
		guarded = append(guarded, strings.TrimSpace(line))
		for _, next := range lines[i+1:] {
			trimmed := strings.TrimSpace(next)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") && indent(next) <= indent(line) {
				continue
			}
			if indent(next) <= indent(line) {
				if indent(next) == indent(line) && (trimmed == "end" || strings.ContainsRune("]})", rune(trimmed[0]))) {
					guarded = append(guarded, trimmed)
				}
				break
			}
			guarded = append(guarded, trimmed)
		}
	}
	return guarded
}

func mixProblems(before fileState, data []byte, reason string) []string {
	if !before.exists {
		return nil
	}
	var problems []string
	if !reasonNames(reason, "warnings_as_errors") && !slices.Equal(mixWarningLines(before.data), mixWarningLines(data)) {
		problems = append(problems, "warnings_as_errors lines must stay")
	}
	if !reasonNames(reason, "aliases") && !slices.Equal(mixAliasLines(before.data), mixAliasLines(data)) {
		problems = append(problems, "aliases lines and blocks must stay")
	}
	return problems
}

func tomlStatements(text string) []string {
	var statements, parts []string
	quote, depth := "", 0
	for _, line := range strings.Split(strings.TrimPrefix(text, "\uFEFF"), "\n") {
		line = strings.TrimSuffix(line, "\r")
		startedInString := quote != ""
		end := len(line)
		for i := 0; i < end; i++ {
			switch c := line[i]; {
			case quote != "":
				if quote[0] == '"' && c == '\\' {
					i++
				} else if strings.HasPrefix(line[i:], quote) {
					i += len(quote) - 1
					quote = ""
				}
			case c == '#':
				end = i
			case c == '"' || c == '\'':
				quote = line[i : i+1]
				if triple := strings.Repeat(quote, 3); strings.HasPrefix(line[i:], triple) {
					quote = triple
					i += len(triple) - 1
				}
			case c == '[' || c == '{':
				depth++
			case c == ']' || c == '}':
				depth--
			}
		}
		if len(quote) == 1 {
			quote = ""
		}
		part := line[:end]
		if !startedInString {
			part = strings.TrimLeft(part, " \t")
		}
		if quote == "" {
			part = strings.TrimRight(part, " \t")
		}
		if part != "" || startedInString {
			parts = append(parts, part)
		}
		if quote == "" && depth <= 0 && len(parts) > 0 {
			statements = append(statements, strings.Join(parts, "\n"))
			parts, depth = nil, 0
		}
	}
	if len(parts) > 0 {
		statements = append(statements, strings.Join(parts, "\n"))
	}
	return statements
}

var tomlKeyPart = regexp.MustCompile(`^\s*("(?:[^"\\]|\\.)*"|'[^']*'|[A-Za-z0-9_-]+)\s*`)

func tomlKey(text string) (key []string, rest string) {
	for {
		m := tomlKeyPart.FindStringSubmatch(text)
		if m == nil {
			return key, text
		}
		part := m[1]
		switch part[0] {
		case '"':
			if unquoted, err := strconv.Unquote(part); err == nil {
				part = unquoted
			}
		case '\'':
			part = part[1 : len(part)-1]
		}
		key = append(key, part)
		next, dotted := strings.CutPrefix(text[len(m[0]):], ".")
		if !dotted {
			return key, next
		}
		text = next
	}
}

func keyUnder(key, table []string) bool {
	return len(key) >= len(table) && slices.Equal(key[:len(table)], table)
}

func tomlTable(data []byte, name string) []string {
	table := strings.Split(name, ".")
	var current, entries []string
	for _, statement := range tomlStatements(string(data)) {
		if header, isHeader := strings.CutPrefix(statement, "["); isHeader {
			current, _ = tomlKey(strings.TrimPrefix(header, "["))
			if keyUnder(current, table) {
				kind := "table "
				if strings.HasPrefix(header, "[") {
					kind = "array "
				}
				entries = append(entries, kind+strings.Join(current, "\x00"))
			}
			continue
		}
		key, value := tomlKey(statement)
		full := append(slices.Clone(current), key...)
		value = strings.TrimSpace(strings.TrimPrefix(value, "="))
		if keyUnder(full, table) || keyUnder(table, full) && strings.HasPrefix(value, "{") {
			entries = append(entries, strings.Join(full, "\x00")+"="+value)
		}
	}
	return entries
}

func tomlProblems(before fileState, data []byte, reason string, tables ...string) []string {
	if !before.exists {
		return nil
	}
	var problems []string
	for _, table := range tables {
		if !reasonNames(reason, table) && !slices.Equal(tomlTable(before.data, table), tomlTable(data, table)) {
			problems = append(problems, "table "+table+" must stay equal")
		}
	}
	return problems
}

var urlScheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)

func fetchedFromOutside(resolved string) bool {
	scheme := urlScheme.FindString(resolved)
	return scheme != "" && !strings.EqualFold(scheme, "file:")
}

func packageLockProblems(root, rel string, data []byte) []string {
	lock, err := jsonObject(data)
	if err != nil {
		return []string{err.Error()}
	}
	var problems []string
	add := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }
	if lock["lockfileVersion"] == nil {
		add("lockfileVersion is missing")
	}
	packages, ok := lock["packages"].(map[string]any)
	if !ok {
		add("packages is missing")
		return problems
	}
	for _, name := range slices.Sorted(maps.Keys(packages)) {
		entry, isObject := packages[name].(map[string]any)
		if !isObject {
			add("package %q is not an object", name)
			continue
		}
		value, present := entry["resolved"]
		if !present {
			continue
		}
		resolved, isString := value.(string)
		if !isString {
			add("package %q has a resolved value that is not a string", name)
		} else if integrity, _ := entry["integrity"].(string); fetchedFromOutside(resolved) && integrity == "" {
			add("package %q has no integrity", name)
		}
	}
	rootPackage, ok := packages[""].(map[string]any)
	if !ok {
		add(`packages[""] is missing`)
		return problems
	}
	sibling := path.Join(path.Dir(rel), "package.json")
	file, err := readCandidate(root, sibling)
	if err != nil || !file.exists {
		add("%s is missing or unreadable", sibling)
		return problems
	}
	manifest, err := jsonObject(file.data)
	if err != nil {
		add("%s is %v", sibling, err)
		return problems
	}
	for _, field := range []struct {
		key   string
		empty any
	}{
		{"name", ""}, {"version", ""},
		{"dependencies", map[string]any{}}, {"devDependencies", map[string]any{}},
		{"peerDependencies", map[string]any{}}, {"optionalDependencies", map[string]any{}},
	} {
		valueOf := func(object map[string]any) any {
			if value := object[field.key]; value != nil {
				return value
			}
			return field.empty
		}
		if !reflect.DeepEqual(valueOf(rootPackage), valueOf(manifest)) {
			add(`packages[""].%s differs from %s`, field.key, sibling)
		}
	}
	return problems
}

func validSumHash(field string) bool {
	encoded, ok := strings.CutPrefix(field, "h1:")
	sum, err := base64.StdEncoding.Strict().DecodeString(encoded)
	return ok && err == nil && len(sum) == 32
}

func goSumProblems(root, rel string, data []byte) []string {
	var problems []string
	for n, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 0 && (len(fields) != 3 || !validSumHash(fields[2])) {
			problems = append(problems, fmt.Sprintf("line %d is not `<module> <version> h1:<hash>`", n+1))
		}
	}
	if len(bytes.TrimSpace(data)) != 0 {
		return problems
	}
	sibling := path.Join(path.Dir(rel), "go.mod")
	file, err := readCandidate(root, sibling)
	if err != nil {
		return append(problems, sibling+" is unreadable: "+err.Error())
	}
	if !file.exists {
		return problems
	}
	mod, err := readGoMod(file.data)
	if err != nil {
		return append(problems, sibling+": "+err.Error())
	}
	if mod.requiresUnreplaced() {
		problems = append(problems, "must not be empty while "+sibling+" has requirements")
	}
	return problems
}

func isLockfile(name string) bool {
	return strings.HasSuffix(name, ".lock") || strings.HasSuffix(name, ".lockfile") ||
		strings.HasPrefix(name, "pylock.") && strings.HasSuffix(name, ".toml") || slices.Contains([]string{
		"pnpm-lock.yaml", "bun.lockb", "npm-shrinkwrap.json", "go.work.sum", "Package.resolved", "Cartfile.resolved",
		"cabal.project.freeze", "cpanfile.snapshot", "packages.lock.json", "conda-lock.yml", "gems.locked",
		".terraform.lock.hcl", "Manifest.toml",
	}, name)
}

func isCheckScript(cfg *Config, rel string) bool {
	separates := func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune(`'";&|()<>`, r) }
	return strings.HasSuffix(rel, ".sh") || slices.ContainsFunc(cfg.Checks, func(c Check) bool {
		return slices.ContainsFunc(strings.FieldsFunc(c.Run, separates), func(word string) bool {
			return strings.TrimPrefix(word, "./") == rel
		})
	})
}

var (
	shellQuotedOrComment = regexp.MustCompile(`(?m)'[^'\n]*'|"(?:\\.|[^"\\\n])*"|(?:^|[ \t])#.*$`)
	shellSeparator       = regexp.MustCompile(`\n|;|&&|\|\|`)
	shellExitZero        = regexp.MustCompile(`\bexit[ \t]+0\b`)
)

type shellSummary struct {
	works, errexit                bool
	errexitOff, exitZero, ignored int
}

func summarizeShell(data []byte) shellSummary {
	code := shellQuotedOrComment.ReplaceAllStringFunc(strings.ReplaceAll(string(data), "\r", ""), func(token string) string {
		if token[0] == '\'' || token[0] == '"' {
			return token
		}
		return ""
	})
	summary := shellSummary{
		exitZero: len(shellExitZero.FindAllString(code, -1)),
		ignored:  len(swallowedError.FindAllString(code, -1)),
	}
	for _, command := range shellSeparator.Split(code, -1) {
		words := strings.Fields(command)
		switch {
		case len(words) == 0 || words[0] == "true" || words[0] == ":":
		case words[0] == "set":
			summary.errexit = summary.errexit || setsErrexit(words[1:], "-")
			if setsErrexit(words[1:], "+") {
				summary.errexitOff++
			}
		case words[0] == "exit" && len(words) > 1 && words[1] == "0":
		default:
			summary.works = true
		}
	}
	return summary
}

func setsErrexit(arguments []string, sign string) bool {
	for i, argument := range arguments {
		if argument == "--" {
			break
		}
		flags, signed := strings.CutPrefix(argument, sign)
		if !signed || strings.HasPrefix(flags, sign) {
			continue
		}
		if strings.Contains(flags, "e") || strings.HasSuffix(flags, "o") && i+1 < len(arguments) && arguments[i+1] == "errexit" {
			return true
		}
	}
	return false
}

func scriptProblems(before, after fileState) []string {
	var problems []string
	if before.mode&0o111&^after.mode != 0 {
		problems = append(problems, "check script loses an execute bit")
	}
	old, current := summarizeShell(before.data), summarizeShell(after.data)
	if !current.works {
		problems = append(problems, "check script runs no command")
	}
	if current.exitZero > old.exitZero {
		problems = append(problems, "check script gains exit 0")
	}
	if current.ignored > old.ignored {
		problems = append(problems, "check script gains an ignored error")
	}
	if old.errexit && (!current.errexit || current.errexitOff > old.errexitOff) {
		problems = append(problems, "check script loses set -e")
	}
	return problems
}
