package silencing

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// comment is one real comment of a source file.
type comment struct {
	line, col int
	own       bool // only blanks before it on its line
	kind      byte // 'h' for #, 's' for //, 'b' for /* */
	body      string
	raw       string
}

// attr is one Rust attribute.
type attr struct {
	line    int
	text    string
	content string
	inner   bool
	depth   int
}

type lexer struct {
	s           string
	i, line, ls int
	comments    []comment
	docs        []comment
	attrs       []attr
	first       int // the line of the first code token, 0 while there is none
	depth       int // Rust brace depth
}

func newLexer(s string) *lexer { return &lexer{s: s, line: 1} }

func (l *lexer) eof() bool { return l.i >= len(l.s) }

func (l *lexer) adv() {
	if l.s[l.i] == '\n' {
		l.line++
		l.ls = l.i + 1
	}
	l.i++
}

func (l *lexer) skip(n int) {
	for ; n > 0 && !l.eof(); n-- {
		l.adv()
	}
}

func (l *lexer) has(p string) bool { return strings.HasPrefix(l.s[l.i:], p) }

func (l *lexer) code() {
	if l.first == 0 {
		l.first = l.line
	}
}

func (l *lexer) lineComment(open int, kind byte) {
	start, line, col := l.i, l.line, l.i-l.ls
	own := strings.TrimSpace(l.s[l.ls:start]) == ""
	for !l.eof() && l.s[l.i] != '\n' {
		l.i++
	}
	raw := strings.TrimRight(l.s[start:l.i], " \t\r")
	l.comments = append(l.comments, comment{line: line, col: col, own: own, kind: kind, body: raw[open:], raw: raw})
}

func (l *lexer) blockComment(nested bool) {
	start, line, col := l.i, l.line, l.i-l.ls
	own := strings.TrimSpace(l.s[l.ls:start]) == ""
	l.skip(2)
	depth := 1
	for !l.eof() && depth > 0 {
		switch {
		case l.has("*/"):
			depth--
			l.skip(2)
		case nested && l.has("/*"):
			depth++
			l.skip(2)
		default:
			l.adv()
		}
	}
	raw := l.s[start:l.i]
	body := strings.TrimSuffix(raw[2:], "*/")
	l.comments = append(l.comments, comment{line: line, col: col, own: own, kind: 'b', body: body, raw: raw})
}

// quoted skips a string whose opening quote is at l.i; a backslash escapes.
func (l *lexer) quoted(q byte, multiline bool) {
	l.adv()
	for !l.eof() {
		c := l.s[l.i]
		switch {
		case c == '\\':
			l.skip(2)
		case c == q:
			l.adv()
			return
		case c == '\n' && !multiline:
			return
		default:
			l.adv()
		}
	}
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' }

func isIdentStart(c byte) bool {
	return c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func (l *lexer) word() string {
	j := l.i
	for j < len(l.s) && (isIdentStart(l.s[j]) || isDigit(l.s[j])) {
		j++
	}
	return l.s[l.i:j]
}

// ---- Go ----

func scanGo(l *lexer) {
	for !l.eof() {
		c := l.s[l.i]
		switch {
		case isSpace(c):
			l.adv()
		case l.has("//"):
			l.lineComment(2, 's')
		case l.has("/*"):
			l.blockComment(false)
		case c == '"' || c == '\'':
			l.code()
			l.quoted(c, false)
		case c == '`':
			l.code()
			l.adv()
			for !l.eof() && l.s[l.i] != '`' {
				l.adv()
			}
			l.skip(1)
		default:
			l.code()
			l.adv()
		}
	}
}

// ---- JavaScript and TypeScript ----

var regexAfter = map[string]bool{"return": true, "typeof": true, "instanceof": true, "in": true, "of": true, "new": true,
	"delete": true, "void": true, "throw": true, "case": true, "do": true, "else": true, "yield": true, "await": true}

func scanJS(l *lexer, stop, jsx bool) {
	depth := 0
	value := false
	for !l.eof() {
		c := l.s[l.i]
		switch {
		case isSpace(c):
			l.adv()
		case l.has("//"):
			l.lineComment(2, 's')
		case l.has("/*"):
			l.blockComment(false)
		case c == '"' || c == '\'':
			l.quoted(c, false)
			value = true
		case c == '`':
			l.template(jsx)
			value = true
		case c == '/':
			if value {
				l.adv()
				value = false
			} else {
				l.regex()
				value = true
			}
		case c == '{':
			depth++
			l.adv()
			value = false
		case c == '}':
			l.adv()
			if depth == 0 && stop {
				return
			}
			if depth > 0 {
				depth--
			}
			value = false
		case isIdentStart(c):
			w := l.word()
			l.skip(len(w))
			value = !regexAfter[w]
		case isDigit(c):
			for !l.eof() && (isIdentStart(l.s[l.i]) || isDigit(l.s[l.i]) || l.s[l.i] == '.') {
				l.adv()
			}
			value = true
		case c == ')' || c == ']':
			l.adv()
			value = true
		case c == '<' && jsx && !value && l.i+1 < len(l.s) && (l.s[l.i+1] == '>' || l.s[l.i+1] >= 'A' && l.s[l.i+1] <= 'Z' || l.s[l.i+1] >= 'a' && l.s[l.i+1] <= 'z'):
			l.jsxElement(jsx)
			value = true
		default:
			l.adv()
			value = false
		}
	}
}

func (l *lexer) template(jsx bool) {
	l.adv()
	for !l.eof() {
		switch {
		case l.s[l.i] == '\\':
			l.skip(2)
		case l.s[l.i] == '`':
			l.adv()
			return
		case l.has("${"):
			l.skip(2)
			scanJS(l, true, jsx)
		default:
			l.adv()
		}
	}
}

func (l *lexer) regex() {
	save, line, ls := l.i, l.line, l.ls
	l.adv()
	class := false
	for !l.eof() {
		c := l.s[l.i]
		switch {
		case c == '\n':
			l.i, l.line, l.ls = save+1, line, ls // not a regular expression: a division
			return
		case c == '\\':
			l.skip(2)
		case c == '[':
			class = true
			l.adv()
		case c == ']':
			class = false
			l.adv()
		case c == '/' && !class:
			l.adv()
			for !l.eof() && isIdentStart(l.s[l.i]) {
				l.adv()
			}
			return
		default:
			l.adv()
		}
	}
}

// jsxElement skips one JSX element: its attributes and braces are code, its text is neither
// code nor comment.
func (l *lexer) jsxElement(jsx bool) {
	l.adv()
	for !l.eof() {
		c := l.s[l.i]
		switch {
		case c == '>':
			l.adv()
			l.jsxChildren(jsx)
			return
		case l.has("/>"):
			l.skip(2)
			return
		case l.has("//"):
			l.lineComment(2, 's')
		case l.has("/*"):
			l.blockComment(false)
		case c == '{':
			l.adv()
			scanJS(l, true, jsx)
		case c == '"' || c == '\'':
			l.adv()
			for !l.eof() && l.s[l.i] != c {
				l.adv()
			}
			l.skip(1)
		default:
			l.adv()
		}
	}
}

func (l *lexer) jsxChildren(jsx bool) {
	for !l.eof() {
		c := l.s[l.i]
		switch {
		case l.has("</"):
			for !l.eof() && l.s[l.i] != '>' {
				l.adv()
			}
			l.skip(1)
			return
		case c == '<' && l.i+1 < len(l.s) && (l.s[l.i+1] == '>' || isIdentStart(l.s[l.i+1])):
			l.jsxElement(jsx)
		case c == '{':
			l.adv()
			scanJS(l, true, jsx)
		default:
			l.adv()
		}
	}
}

// ---- Python ----

var pyPrefix = map[string]bool{"r": true, "b": true, "u": true, "f": true, "rb": true, "br": true, "fr": true, "rf": true}

func scanPy(l *lexer, stop bool) {
	depth := 0
	for !l.eof() {
		c := l.s[l.i]
		switch {
		case isSpace(c):
			l.adv()
		case c == '#':
			l.lineComment(1, 'h')
		case c == '"' || c == '\'':
			l.code()
			l.pyString(false)
		case isIdentStart(c):
			l.code()
			w := l.word()
			if pyPrefix[strings.ToLower(w)] && l.i+len(w) < len(l.s) && (l.s[l.i+len(w)] == '"' || l.s[l.i+len(w)] == '\'') {
				l.skip(len(w))
				l.pyString(strings.Contains(strings.ToLower(w), "f"))
			} else {
				l.skip(len(w))
			}
		case c == '{':
			depth++
			l.adv()
		case c == '}':
			l.adv()
			if depth == 0 && stop {
				return
			}
			if depth > 0 {
				depth--
			}
		default:
			l.code()
			l.adv()
		}
	}
}

func (l *lexer) pyString(f bool) {
	q := l.s[l.i]
	delim := string(q)
	if l.has(strings.Repeat(delim, 3)) {
		delim = strings.Repeat(delim, 3)
	}
	l.skip(len(delim))
	for !l.eof() {
		c := l.s[l.i]
		switch {
		case c == '\\':
			l.skip(2)
		case l.has(delim):
			l.skip(len(delim))
			return
		case c == '\n' && len(delim) == 1:
			return
		case f && l.has("{{"):
			l.skip(2)
		case f && c == '{':
			l.adv()
			scanPy(l, true)
		default:
			l.adv()
		}
	}
}

// ---- Elixir ----

func scanEx(l *lexer, stop bool) {
	depth := 0
	prev := byte(' ')
	for !l.eof() {
		c := l.s[l.i]
		switch {
		case isSpace(c):
			l.adv()
		case c == '#':
			l.lineComment(1, 'h')
		case c == '"' || c == '\'':
			delim := string(c)
			if l.has(strings.Repeat(delim, 3)) {
				delim = strings.Repeat(delim, 3)
			}
			l.skip(len(delim))
			l.exBody(delim, delim, true)
		case c == '~' && l.i+2 < len(l.s) && (l.s[l.i+1] >= 'a' && l.s[l.i+1] <= 'z' || l.s[l.i+1] >= 'A' && l.s[l.i+1] <= 'Z'):
			l.exSigil()
		case c == '@' && !(isIdentStart(prev) || isDigit(prev)) && l.exDoc():
		case c == '?' && !(isIdentStart(prev) || isDigit(prev)) && l.i+1 < len(l.s):
			l.adv()
			if l.s[l.i] == '\\' {
				l.skip(2)
			} else {
				_, n := utf8.DecodeRuneInString(l.s[l.i:])
				l.skip(n)
			}
		case c == '{':
			depth++
			l.adv()
		case c == '}':
			l.adv()
			if depth == 0 && stop {
				return
			}
			if depth > 0 {
				depth--
			}
		default:
			l.adv()
		}
		prev = c
	}
}

// exBody skips the body of an Elixir string or sigil up to end, after its opening.
func (l *lexer) exBody(open, end string, interpolate bool) {
	for !l.eof() {
		switch {
		case l.has(end):
			l.skip(len(end))
			return
		case l.s[l.i] == '\\':
			l.skip(2)
		case interpolate && l.has("#{"):
			l.skip(2)
			scanEx(l, true)
		default:
			l.adv()
		}
	}
}

func (l *lexer) exSigil() {
	l.adv()
	lower := l.s[l.i] >= 'a'
	l.adv()
	for !l.eof() && !lower && l.s[l.i] >= 'A' && l.s[l.i] <= 'Z' {
		l.adv()
	}
	if l.eof() {
		return
	}
	if l.has(`"""`) || l.has(`'''`) {
		d := l.s[l.i : l.i+3]
		l.skip(3)
		l.exBody(d, d, lower)
		return
	}
	closer := map[byte]string{'(': ")", '[': "]", '{': "}", '<': ">", '/': "/", '|': "|", '"': `"`, '\'': "'"}
	end, ok := closer[l.s[l.i]]
	if !ok {
		return
	}
	l.adv()
	l.exBody("", end, lower)
}

func (l *lexer) exDoc() bool {
	save, line, ls := l.i, l.line, l.ls
	col := l.i - l.ls
	own := strings.TrimSpace(l.s[l.ls:l.i]) == ""
	l.adv()
	w := l.word()
	if w != "doc" && w != "typedoc" {
		l.i, l.line, l.ls = save, line, ls
		return false
	}
	l.skip(len(w))
	for !l.eof() && isSpace(l.s[l.i]) {
		l.adv()
	}
	if l.eof() {
		l.i, l.line, l.ls = save, line, ls
		return false
	}
	bodyStart := l.i
	switch {
	case l.s[l.i] == '"' || l.s[l.i] == '\'':
		delim := string(l.s[l.i])
		if l.has(strings.Repeat(delim, 3)) {
			delim = strings.Repeat(delim, 3)
		}
		l.skip(len(delim))
		l.exBody(delim, delim, true)
	case l.s[l.i] == '~' && l.i+2 < len(l.s) && (l.s[l.i+1] == 's' || l.s[l.i+1] == 'S'):
		l.exSigil()
	default:
		l.i, l.line, l.ls = save, line, ls
		return false
	}
	raw := strings.TrimRight(l.s[save:l.i], " \t\r")
	body := strings.TrimRight(l.s[bodyStart:l.i], " \t\r")
	l.docs = append(l.docs, comment{line: line, col: col, own: own, kind: 'd', body: body, raw: raw})
	return true
}

// ---- Swift ----

func scanSwift(l *lexer, stop bool) {
	depth := 0
	for !l.eof() {
		c := l.s[l.i]
		switch {
		case isSpace(c):
			l.adv()
		case l.has("//"):
			l.lineComment(2, 's')
		case l.has("/*"):
			l.blockComment(true)
		case c == '"':
			l.swiftString(0)
		case c == '#':
			n := 0
			for l.i+n < len(l.s) && l.s[l.i+n] == '#' {
				n++
			}
			if l.i+n < len(l.s) && l.s[l.i+n] == '"' {
				l.skip(n)
				l.swiftString(n)
			} else {
				l.skip(n)
			}
		case c == '(':
			depth++
			l.adv()
		case c == ')':
			l.adv()
			if depth == 0 && stop {
				return
			}
			if depth > 0 {
				depth--
			}
		default:
			l.adv()
		}
	}
}

func (l *lexer) swiftString(hashes int) {
	q := `"`
	if l.has(`"""`) {
		q = `"""`
	}
	l.skip(len(q))
	h := strings.Repeat("#", hashes)
	end, esc := q+h, `\`+h
	for !l.eof() {
		switch {
		case l.has(end):
			l.skip(len(end))
			return
		case l.has(esc + "("):
			l.skip(len(esc) + 1)
			scanSwift(l, true)
		case l.has(esc):
			l.skip(len(esc) + 1)
		case q == `"` && l.s[l.i] == '\n':
			return
		default:
			l.adv()
		}
	}
}

// ---- Rust ----

var rustWhite = regexp.MustCompile(`\s*\n\s*`)

func collapse(s string) string { return strings.TrimSpace(rustWhite.ReplaceAllString(s, " ")) }

func scanRust(l *lexer) {
	for !l.eof() {
		c := l.s[l.i]
		switch {
		case isSpace(c):
			l.adv()
		case l.has("//"):
			l.lineComment(2, 's')
		case l.has("/*"):
			l.blockComment(true)
		case c == '"':
			l.quoted('"', true)
		case isIdentStart(c):
			w := l.word()
			next := byte(0)
			if l.i+len(w) < len(l.s) {
				next = l.s[l.i+len(w)]
			}
			switch {
			case (w == "b" || w == "c") && next == '"':
				l.skip(1)
				l.quoted('"', true)
			case w == "b" && next == '\'':
				l.skip(1)
				l.rustChar()
			case (w == "r" || w == "br" || w == "cr") && (next == '"' || next == '#') && l.rustRaw(len(w)):
			default:
				l.skip(len(w))
			}
		case c == '\'':
			l.rustChar()
		case c == '#':
			l.rustAttr()
		case c == '{':
			l.depth++
			l.adv()
		case c == '}':
			if l.depth > 0 {
				l.depth--
			}
			l.adv()
		default:
			l.adv()
		}
	}
}

func (l *lexer) rustRaw(prefix int) bool {
	n := 0
	for l.i+prefix+n < len(l.s) && l.s[l.i+prefix+n] == '#' {
		n++
	}
	if l.i+prefix+n >= len(l.s) || l.s[l.i+prefix+n] != '"' {
		return false
	}
	l.skip(prefix + n + 1)
	end := `"` + strings.Repeat("#", n)
	for !l.eof() {
		if l.has(end) {
			l.skip(len(end))
			return true
		}
		l.adv()
	}
	return true
}

func (l *lexer) rustChar() {
	if l.i+1 >= len(l.s) {
		l.adv()
		return
	}
	if l.s[l.i+1] == '\\' {
		l.skip(3)
		for !l.eof() && l.s[l.i] != '\'' && l.s[l.i] != '\n' {
			l.adv()
		}
		l.skip(1)
		return
	}
	_, n := utf8.DecodeRuneInString(l.s[l.i+1:])
	if l.i+1+n < len(l.s) && l.s[l.i+1+n] == '\'' {
		l.skip(n + 2)
		return
	}
	l.adv() // a lifetime
}

func (l *lexer) rustAttr() {
	j := l.i + 1
	blank := func() {
		for j < len(l.s) && isSpace(l.s[j]) {
			j++
		}
	}
	blank()
	inner := j < len(l.s) && l.s[j] == '!'
	if inner {
		j++
		blank()
	}
	if j >= len(l.s) || l.s[j] != '[' {
		l.adv()
		return
	}
	start, line := l.i, l.line
	l.skip(j + 1 - l.i)
	var content strings.Builder
	depth := 1
	for !l.eof() {
		c := l.s[l.i]
		switch {
		case l.has("//"):
			for !l.eof() && l.s[l.i] != '\n' {
				l.i++
			}
			content.WriteByte(' ')
		case l.has("/*"):
			l.skip(2)
			for !l.eof() {
				if l.has("*/") {
					l.skip(2)
					break
				}
				l.adv()
			}
			content.WriteByte(' ')
		case c == '"':
			qStart := l.i
			l.quoted('"', true)
			content.WriteString(l.s[qStart:l.i])
		case c == '[':
			depth++
			content.WriteByte(c)
			l.adv()
		case c == ']':
			depth--
			if depth == 0 {
				l.adv()
				l.attrs = append(l.attrs, attr{line: line, text: collapse(l.s[start:l.i]), content: content.String(), inner: inner, depth: l.depth})
				return
			}
			content.WriteByte(c)
			l.adv()
		default:
			content.WriteByte(c)
			l.adv()
		}
	}
}

// ---- shell ----

type heredoc struct {
	delim string
	strip bool
}

func scanSh(l *lexer, stop bool) {
	var pending []heredoc
	depth := 0
	for !l.eof() {
		c := l.s[l.i]
		prev := byte('\n')
		if l.i > 0 {
			prev = l.s[l.i-1]
		}
		switch {
		case c == '\n':
			l.adv()
			for _, h := range pending {
				l.heredocBody(h)
			}
			pending = nil
		case c == ' ' || c == '\t' || c == '\r':
			l.adv()
		case c == '#' && strings.IndexByte(" \t\r\n;|&(){}<>", prev) >= 0:
			l.lineComment(1, 'h')
		case c == '\'':
			l.code()
			l.adv()
			for !l.eof() && l.s[l.i] != '\'' {
				l.adv()
			}
			l.skip(1)
		case c == '"':
			l.code()
			l.shDouble()
		case c == '\\':
			l.code()
			l.skip(2)
		case c == '$':
			l.code()
			l.shDollar()
		case l.has("<<") && !l.has("<<<") && !isDigit(prev) && prev != ')':
			l.code()
			l.skip(2)
			h := heredoc{}
			if !l.eof() && l.s[l.i] == '-' {
				h.strip = true
				l.adv()
			}
			for !l.eof() && (l.s[l.i] == ' ' || l.s[l.i] == '\t') {
				l.adv()
			}
			j := l.i
			for j < len(l.s) && !isSpace(l.s[j]) && !strings.ContainsRune(";|&()<>", rune(l.s[j])) {
				j++
			}
			h.delim = strings.Trim(l.s[l.i:j], `'"\`)
			if h.delim != "" {
				pending = append(pending, h)
			}
			l.skip(j - l.i)
		case l.has("<<<"):
			l.skip(3)
		case c == '(':
			l.code()
			depth++
			l.adv()
		case c == ')':
			l.adv()
			if depth == 0 && stop {
				return
			}
			if depth > 0 {
				depth--
			}
		default:
			l.code()
			l.adv()
		}
	}
}

func (l *lexer) heredocBody(h heredoc) {
	for !l.eof() {
		j := strings.IndexByte(l.s[l.i:], '\n')
		line := l.s[l.i:]
		if j >= 0 {
			line = l.s[l.i : l.i+j]
		}
		line = strings.TrimSuffix(line, "\r")
		if h.strip {
			line = strings.TrimLeft(line, "\t")
		}
		if j < 0 {
			l.skip(len(l.s) - l.i)
		} else {
			l.skip(j + 1)
		}
		if line == h.delim {
			return
		}
	}
}

func (l *lexer) shDouble() {
	l.adv()
	for !l.eof() {
		c := l.s[l.i]
		switch {
		case c == '\\':
			l.skip(2)
		case c == '"':
			l.adv()
			return
		case c == '$':
			l.shDollar()
		default:
			l.adv()
		}
	}
}

func (l *lexer) shDollar() {
	l.adv()
	if l.eof() {
		return
	}
	switch l.s[l.i] {
	case '(':
		l.adv()
		scanSh(l, true)
	case '{':
		for !l.eof() && l.s[l.i] != '}' {
			l.adv()
		}
		l.skip(1)
	case '\'':
		l.quoted('\'', true)
	default:
		l.adv()
	}
}
