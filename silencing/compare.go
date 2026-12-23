package silencing

import (
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/KogenAI/kogen-coordinator/git"
)

// Options are what a caller gives a comparison besides the two trees.
type Options struct {
	Exclude     []string          // files, or folders with everything below, that are left out
	Content     map[string]string // the new content of paths, in place of the second tree's
	Permissions []Permission
}

// Result is the answer of a comparison, in a fixed order.
type Result struct {
	Rises   []Rise
	Configs []ConfigChange
}

// Rise is a tool, rule and form whose number of markers rose over all changed files.
type Rise struct {
	Tool      string
	Rule      string
	WholeFile bool
	Added     int
	Files     []FileRise
}

// FileRise is a file whose own count rose, with its markers on added lines.
type FileRise struct {
	Path    string
	Markers []Marker
}

// ConfigChange is a lint configuration that was added, changed or deleted.
type ConfigChange struct {
	Path   string
	Change string // added, changed or deleted
}

type entry struct {
	path           string
	old, new       string
	hasOld, hasNew bool
	added          map[int]bool
}

type key struct {
	tool, rule string
	whole      bool
}

// Compare compares two trees. It starts a fixed number of Git commands for the changed files:
// one full-context diff reads the content of all of them.
func Compare(repo *git.Repo, before, after string, options Options) (Result, error) {
	for _, rev := range []string{before, after} {
		if rev == "" || strings.HasPrefix(rev, "-") {
			return Result{}, fmt.Errorf("silencing: bad revision %q", rev)
		}
	}
	out, err := repo.OK("diff", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "--text",
		"--src-prefix=a/", "--dst-prefix=b/", "--unified=1000000000", before, after, "--")
	if err != nil {
		return Result{}, err
	}
	var entries []*entry
	byPath := map[string]*entry{}
	for _, e := range parseDiff(out) {
		if !excluded(e.path, options.Exclude) {
			entries = append(entries, e)
			byPath[e.path] = e
		}
	}
	var listed []git.TreeEntry
	var listErr error
	listedOnce := false
	beforeEntries := func() ([]git.TreeEntry, error) {
		if !listedOnce {
			listed, listErr = repo.TreeEntries(before)
			listedOnce = true
		}
		return listed, listErr
	}
	paths := make([]string, 0, len(options.Content))
	for p := range options.Content {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		if excluded(p, options.Exclude) {
			continue
		}
		e := byPath[p]
		if e == nil {
			all, err := beforeEntries()
			if err != nil {
				return Result{}, err
			}
			e = &entry{path: p, added: map[int]bool{}}
			for _, t := range all {
				if t.Path == p && t.Type == "blob" {
					e.hasOld = true
					if e.old, err = repo.OK("cat-file", "blob", t.Object); err != nil {
						return Result{}, err
					}
				}
			}
			entries = append(entries, e)
		}
		e.new, e.hasNew = options.Content[p], true
		e.added = addedLines(e.old, e.new, e.hasOld)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].path < entries[j].path })

	permitted := map[string]bool{}
	for _, p := range options.Permissions {
		permitted[p.Path+"\x00"+p.Rule] = true
	}
	var res Result
	for _, e := range entries {
		if e.hasOld == e.hasNew && e.old == e.new {
			continue
		}
		lang, ok := configLanguage(e.path)
		if !ok || !inFolderRead(e.path) || permitted[e.path+"\x00"] {
			continue
		}
		change := "changed"
		switch {
		case !e.hasOld:
			change = "added"
			all, err := beforeEntries()
			if err != nil {
				return Result{}, err
			}
			if !hasLanguage(all, lang) {
				continue
			}
		case !e.hasNew:
			change = "deleted"
		}
		res.Configs = append(res.Configs, ConfigChange{Path: e.path, Change: change})
	}

	type fileCount struct {
		before  int
		markers []Marker
	}
	type total struct {
		before, after int
		files         map[string]*fileCount
	}
	totals := map[key]*total{}
	count := func(e *entry, ms []Marker, isAfter bool) {
		for _, m := range ms {
			if permitted[e.path+"\x00"+m.Rule] {
				continue
			}
			k := key{m.Tool, m.Rule, m.WholeFile}
			t := totals[k]
			if t == nil {
				t = &total{files: map[string]*fileCount{}}
				totals[k] = t
			}
			f := t.files[e.path]
			if f == nil {
				f = &fileCount{}
				t.files[e.path] = f
			}
			if isAfter {
				t.after++
				f.markers = append(f.markers, m)
			} else {
				t.before++
				f.before++
			}
		}
	}
	for _, e := range entries {
		if languageOf(e.path) == "" {
			continue
		}
		var was, now []Marker
		if e.hasOld {
			was = Find(e.path, e.old)
		}
		if e.hasNew {
			now = Find(e.path, e.new)
		}
		if e.hasOld && e.hasNew && !hasHeader(e.old) {
			if line, text, ok := headerLine(e.new); ok {
				was = nil
				now = []Marker{{Line: line, Tool: "generated", Rule: "generated-header", WholeFile: true, Text: text}}
			}
		}
		count(e, was, false)
		count(e, now, true)
	}
	for k, t := range totals {
		if t.after <= t.before {
			continue
		}
		r := Rise{Tool: k.tool, Rule: k.rule, WholeFile: k.whole, Added: t.after - t.before}
		for p, f := range t.files {
			if len(f.markers) <= f.before {
				continue
			}
			fr := FileRise{Path: p}
			for _, m := range f.markers {
				if byAdded(entries, p, m.Line) {
					fr.Markers = append(fr.Markers, m)
				}
			}
			r.Files = append(r.Files, fr)
		}
		sort.Slice(r.Files, func(i, j int) bool { return r.Files[i].Path < r.Files[j].Path })
		res.Rises = append(res.Rises, r)
	}
	sort.Slice(res.Rises, func(i, j int) bool {
		a, b := res.Rises[i], res.Rises[j]
		if a.Tool != b.Tool {
			return a.Tool < b.Tool
		}
		if a.Rule != b.Rule {
			return a.Rule < b.Rule
		}
		return !a.WholeFile && b.WholeFile
	})
	sort.Slice(res.Configs, func(i, j int) bool { return res.Configs[i].Path < res.Configs[j].Path })
	return res, nil
}

func byAdded(entries []*entry, p string, line int) bool {
	i := sort.Search(len(entries), func(i int) bool { return entries[i].path >= p })
	return i < len(entries) && entries[i].path == p && entries[i].added[line]
}

func excluded(p string, exclude []string) bool {
	for _, e := range exclude {
		e = strings.TrimSuffix(e, "/")
		if p == e || strings.HasPrefix(p, e+"/") {
			return true
		}
	}
	return false
}

// configLanguage names the language of a lint configuration file.
func configLanguage(p string) (string, bool) {
	base := path.Base(p)
	switch base {
	case ".credo.exs", ".sobelow-conf", ".sobelow-skips", ".dialyzer_ignore.exs":
		return "elixir", true
	case "staticcheck.conf":
		return "go", true
	case ".swiftlint.yml", ".swift-format":
		return "swift", true
	case ".eslintignore", "biome.json", "biome.jsonc":
		return "js", true
	case ".flake8", "ruff.toml", ".ruff.toml", "mypy.ini", ".mypy.ini", ".pylintrc", "pyrightconfig.json":
		return "python", true
	case "clippy.toml", ".clippy.toml":
		return "rust", true
	case ".shellcheckrc":
		return "shell", true
	}
	switch {
	case strings.HasPrefix(base, ".golangci."):
		return "go", true
	case strings.HasPrefix(base, ".eslintrc"), strings.HasPrefix(base, "eslint.config."):
		return "js", true
	}
	return "", false
}

func hasLanguage(entries []git.TreeEntry, lang string) bool {
	for _, t := range entries {
		if t.Type == "blob" && languageOf(t.Path) == lang {
			return true
		}
	}
	return false
}

// addedLines returns the lines of text that a line diff from old shows as added.
func addedLines(old, text string, hasOld bool) map[int]bool {
	a, b := splitLines(old), splitLines(text)
	added := map[int]bool{}
	if !hasOld {
		a = nil
	}
	lo := 0
	for lo < len(a) && lo < len(b) && a[lo] == b[lo] {
		lo++
	}
	ea, eb := len(a), len(b)
	for ea > lo && eb > lo && a[ea-1] == b[eb-1] {
		ea--
		eb--
	}
	a, bm := a[lo:ea], b[lo:eb]
	n, m := len(a), len(bm)
	lcs := make([][]int32, n+1)
	for i := range lcs {
		lcs[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == bm[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	for i, j := 0, 0; j < m; {
		switch {
		case i < n && a[i] == bm[j]:
			i++
			j++
		case i < n && lcs[i+1][j] >= lcs[i][j+1]:
			i++
		default:
			added[lo+j+1] = true
			j++
		}
	}
	return added
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// parseDiff reads a full-context diff into the old and new content of each file.
func parseDiff(out string) []*entry {
	var entries []*entry
	var cur *entry
	var old, now []string
	finish := func() {
		if cur == nil {
			return
		}
		if len(old) > 0 {
			cur.old = strings.Join(old, "\n") + "\n"
		}
		if len(now) > 0 {
			cur.new = strings.Join(now, "\n") + "\n"
		}
	}
	inHunk := false
	for _, ln := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(ln, "diff --git "); ok {
			finish()
			cur = &entry{path: diffPath(rest), hasOld: true, hasNew: true, added: map[int]bool{}}
			entries = append(entries, cur)
			old, now, inHunk = nil, nil, false
			continue
		}
		if cur == nil {
			continue
		}
		if !inHunk {
			switch {
			case strings.HasPrefix(ln, "new file mode"):
				cur.hasOld = false
			case strings.HasPrefix(ln, "deleted file mode"):
				cur.hasNew = false
			case strings.HasPrefix(ln, "@@"):
				inHunk = true
			}
			continue
		}
		if ln == "" || strings.HasPrefix(ln, "@@") {
			continue
		}
		switch ln[0] {
		case ' ':
			old, now = append(old, ln[1:]), append(now, ln[1:])
		case '-':
			old = append(old, ln[1:])
		case '+':
			now = append(now, ln[1:])
			cur.added[len(now)] = true
		}
	}
	finish()
	return entries
}

// diffPath reads the path from "a/P b/P", which is quoted when it holds odd characters.
func diffPath(rest string) string {
	if strings.HasPrefix(rest, `"`) {
		if q, err := strconv.QuotedPrefix(rest); err == nil {
			if p, err := strconv.Unquote(q); err == nil {
				return strings.TrimPrefix(p, "a/")
			}
		}
	}
	half := (len(rest) - 5) / 2
	if half < 0 {
		return rest
	}
	return rest[2 : 2+half]
}
