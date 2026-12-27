package silencing

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/KogenAI/kogen-coordinator/git"
)

type Comment struct {
	Path string
	Line int
	Text string
}

var (
	commentDirective = regexp.MustCompile(`^(#!|//go:|//\s*\+build |//line |/\*line |//export |//\s*swift-tools-version:|///\s*<reference |(//|#|/\*)\s*SPDX-License-Identifier:|#.*coding[:=]\s*[-\w.]+|#\s*shellcheck (shell|source|external-sources)=|(//|/\*)\s*(eslint[ -]|global |@ts-check|@vite-ignore))`)
	exampleOutput    = regexp.MustCompile(`^//\s*(Unordered )?[Oo]utput:`)
	cImport          = regexp.MustCompile(`(?m)^import "C"`)
	serialCase       = regexp.MustCompile(`^\s*use\s+[\w.]*Case\b.*\basync:\s*false\b`)
)

var otherFolders = []string{"spec", "features", "fixtures", "__fixtures__"}

type commentLine struct {
	line, end int
	own, doc  bool
	required  bool
	text, key string
}

type side struct {
	entry, hunk, line int
	own, doc          bool
	text, key         string
}

type change struct {
	oldPath, path string
	old, new      []string
	removed       map[int]int
	added         map[int]int
}

func AddedComments(repo *git.Repo, before, after string, options Options) ([]Comment, error) {
	for _, rev := range []string{before, after} {
		if rev == "" || strings.HasPrefix(rev, "-") {
			return nil, fmt.Errorf("silencing: bad revision %q", rev)
		}
	}
	out, err := repo.OK("diff", "--no-color", "--no-ext-diff", "--no-textconv", "--find-renames", "--text",
		"--src-prefix=a/", "--dst-prefix=b/", "--unified=1000000000", before, after, "--")
	if err != nil {
		return nil, err
	}
	permitted := map[string]bool{}
	for _, p := range options.Permissions {
		if p.Rule == commentsRule {
			permitted[p.Path] = true
		}
	}
	changes := parseChanges(out)
	var removed, added []side
	code := map[[2]int]bool{}
	for i, c := range changes {
		if excluded(c.path, options.Exclude) {
			continue
		}
		old := commentLines(c.oldPath, c.old)
		markCode(code, i, c.removed, c.old, old)
		for _, l := range old {
			if h, ok := spanHunk(c.removed, l.line, l.end); ok {
				removed = append(removed, side{i, h, l.line, l.own, l.doc, l.text, l.key})
			}
		}
		if permitted[c.path] {
			continue
		}
		current := commentLines(c.path, c.new)
		markCode(code, i, c.added, c.new, current)
		for _, l := range current {
			if h, ok := spanHunk(c.added, l.line, l.end); ok && !l.required {
				added = append(added, side{i, h, l.line, l.own, l.doc, l.text, l.key})
			}
		}
	}

	used := make([]bool, len(removed))
	byKey := map[string][]int{}
	for i, r := range removed {
		byKey[r.key] = append(byKey[r.key], i)
	}
	var unmatched []side
	for _, a := range added {
		found := -1
		for _, i := range byKey[a.key] {
			if !used[i] && removed[i].doc == a.doc && (found < 0 || removed[i].entry == a.entry) {
				found = i
				if removed[i].entry == a.entry {
					break
				}
			}
		}
		if found < 0 {
			unmatched = append(unmatched, a)
			continue
		}
		used[found] = true
	}

	byHunk := map[[2]int][]int{}
	for i, r := range removed {
		if !used[i] {
			k := [2]int{r.entry, r.hunk}
			byHunk[k] = append(byHunk[k], i)
		}
	}
	var res []Comment
	for _, a := range unmatched {
		k := [2]int{a.entry, a.hunk}
		found := -1
		for _, i := range byHunk[k] {
			if used[i] {
				continue
			}
			r := removed[i]
			if r.own == a.own && r.doc == a.doc && (!code[k] || sharesWord(r.key, a.key)) {
				found = i
				break
			}
		}
		if found >= 0 {
			used[found] = true
			continue
		}
		res = append(res, Comment{Path: changes[a.entry].path, Line: a.line, Text: a.text})
	}
	sort.Slice(res, func(i, j int) bool {
		if res[i].Path != res[j].Path {
			return res[i].Path < res[j].Path
		}
		return res[i].Line < res[j].Line
	})
	return res, nil
}

func spanHunk(hunks map[int]int, start, end int) (int, bool) {
	for ln := start; ln <= end; ln++ {
		if h, ok := hunks[ln]; ok {
			return h, true
		}
	}
	return 0, false
}

func markCode(code map[[2]int]bool, entry int, hunks map[int]int, content []string, comments []commentLine) {
	own := map[int]bool{}
	for _, l := range comments {
		if l.own {
			for n := l.line; n <= l.end; n++ {
				own[n] = true
			}
		}
	}
	for n, h := range hunks {
		if !own[n] && strings.TrimSpace(content[n-1]) != "" {
			code[[2]int{entry, h}] = true
		}
	}
}

func sharesWord(a, b string) bool {
	words := func(s string) map[string]bool {
		m := map[string]bool{}
		for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r)
		}) {
			if len(w) >= 3 {
				m[w] = true
			}
		}
		return m
	}
	wa := words(a)
	if len(wa) == 0 {
		return false
	}
	for w := range words(b) {
		if wa[w] {
			return true
		}
	}
	return false
}

func parseChanges(out string) []*change {
	var changes []*change
	var cur *change
	inHunk, run := false, false
	hunk := 0
	for _, ln := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(ln, "diff --git "); ok {
			p := diffPath(rest)
			cur = &change{oldPath: p, path: p, removed: map[int]int{}, added: map[int]int{}}
			changes = append(changes, cur)
			inHunk, run = false, false
			continue
		}
		if cur == nil {
			continue
		}
		if !inHunk {
			if p, ok := strings.CutPrefix(ln, "rename from "); ok {
				cur.oldPath = unquoted(p)
			} else if p, ok := strings.CutPrefix(ln, "rename to "); ok {
				cur.path = unquoted(p)
			}
			inHunk = strings.HasPrefix(ln, "@@")
			continue
		}
		if ln == "" || strings.HasPrefix(ln, "@@") || ln[0] == '\\' {
			continue
		}
		if ln[0] == ' ' {
			cur.old, cur.new, run = append(cur.old, ln[1:]), append(cur.new, ln[1:]), false
			continue
		}
		if !run {
			hunk, run = hunk+1, true
		}
		switch ln[0] {
		case '-':
			cur.old = append(cur.old, ln[1:])
			cur.removed[len(cur.old)] = hunk
		case '+':
			cur.new = append(cur.new, ln[1:])
			cur.added[len(cur.new)] = hunk
		}
	}
	return changes
}

func commentLines(file string, content []string) []commentLine {
	if len(content) == 0 || !inFolderRead(file) {
		return nil
	}
	for _, part := range strings.Split(path.Dir(file), "/") {
		if slices.Contains(otherFolders, part) {
			return nil
		}
	}
	text := strings.Join(content, "\n") + "\n"
	lang := languageOf(file)
	if lang == "" && path.Ext(file) == "" && strings.HasPrefix(content[0], "#!") && strings.Contains(content[0], "sh") {
		lang = "shell"
	}
	if lang == "" || hasHeader(text) {
		return nil
	}
	l := newLexer(text)
	lex(l, lang, strings.ToLower(path.Ext(file)))
	cgoLine := 0
	if lang == "go" {
		if loc := cImport.FindStringIndex(text); loc != nil {
			cgoLine = 1 + strings.Count(text[:loc[0]], "\n")
		}
	}
	var out []commentLine
	output := 0
	for _, c := range l.comments {
		first := strings.TrimSpace(c.raw)
		if lang == "go" && strings.HasSuffix(file, "_test.go") && (exampleOutput.MatchString(first) || output > 0 && c.own && c.line == output+1) {
			output = c.line
			continue
		}
		if commentDirective.MatchString(first) || cgoLine > 0 && c.line < cgoLine || len(commentMarkers(lang, c, l.first)) > 0 {
			continue
		}
		use := c.line - 1
		if c.own {
			for use = c.line; use < len(content) && strings.HasPrefix(strings.TrimSpace(content[use]), "#"); use++ {
			}
		}
		required := strings.HasSuffix(file, "_test.exs") && use < len(content) && serialCase.MatchString(content[use])
		for i, raw := range strings.Split(c.raw, "\n") {
			key := strings.TrimSpace(raw)
			key = strings.TrimLeft(key, "/*#")
			key = strings.TrimSuffix(key, "*/")
			out = append(out, commentLine{line: c.line + i, end: c.line + i, own: c.own, required: required, text: strings.TrimSpace(raw), key: strings.Join(strings.Fields(key), " ")})
		}
	}
	for _, c := range l.docs {
		lines := strings.Split(c.raw, "\n")
		out = append(out, commentLine{
			line: c.line, end: c.line + len(lines) - 1, own: c.own, doc: true,
			text: strings.TrimSpace(lines[0]), key: strings.Join(strings.Fields(c.body), " "),
		})
	}
	return out
}

func unquoted(p string) string {
	if q, err := strconv.Unquote(p); err == nil {
		return q
	}
	return p
}
