//go:build spec

package spec_test

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/KogenAI/kogen-loop/sys"
)

type world struct {
	t    *testing.T
	root string
	err  error
	data map[string]any
}

type binding struct {
	pattern *regexp.Regexp
	run     func(*world, []string)
	used    bool
}

var bindings []*binding

func bind(pattern string, run func(*world, []string)) {
	bindings = append(bindings, &binding{pattern: regexp.MustCompile("^" + pattern + "$"), run: run})
}

type scenario struct {
	id, name string
	steps    []string
}

var tagLine = regexp.MustCompile(`^@([A-Z]+-\d+)$`)
var stepLine = regexp.MustCompile(`^(Given|When|Then|And) (.+)$`)

func parse(t *testing.T, text string) []scenario {
	var out []scenario
	var id, name string
	var steps, header []string
	outline, hasThen, rows := false, false, 0
	finish := func() {
		if name == "" {
			return
		}
		if !hasThen {
			t.Fatalf("%s: no Then step", id)
		}
		if !outline {
			out = append(out, scenario{id, name, steps})
		} else if rows == 0 {
			t.Fatalf("%s: outline without examples", id)
		}
		name, header, rows = "", nil, 0
	}
	for n, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case line == "" || strings.HasPrefix(line, "Feature:") || line == "Examples:":
		case tagLine.MatchString(line):
			finish()
			id = tagLine.FindStringSubmatch(line)[1]
		case strings.HasPrefix(line, "Scenario:") || strings.HasPrefix(line, "Scenario Outline:"):
			outline = strings.HasPrefix(line, "Scenario Outline:")
			_, name, _ = strings.Cut(line, ":")
			steps, hasThen = nil, false
		case stepLine.MatchString(line):
			m := stepLine.FindStringSubmatch(line)
			hasThen = hasThen || m[1] == "Then"
			steps = append(steps, m[2])
		case outline && strings.HasPrefix(line, "|"):
			cells := strings.Split(strings.Trim(line, "|"), "|")
			for i := range cells {
				cells[i] = strings.TrimSpace(cells[i])
			}
			if header == nil {
				header = cells
				continue
			}
			rows++
			row := scenario{id: id, name: name + " " + strings.Join(cells, " ")}
			for _, step := range steps {
				for i, key := range header {
					step = strings.ReplaceAll(step, "<"+key+">", cells[i])
				}
				row.steps = append(row.steps, step)
			}
			out = append(out, row)
		default:
			t.Fatalf("feature line %d not understood: %s", n+1, line)
		}
	}
	finish()
	return out
}

func glob(t *testing.T, pattern string) string {
	files, err := filepath.Glob(pattern)
	if err != nil || len(files) == 0 {
		t.Fatalf("no files for %s", pattern)
	}
	var all strings.Builder
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(b)
		all.WriteString("\n")
	}
	return all.String()
}

func TestSpec(t *testing.T) {
	scenarios := parse(t, glob(t, "features/*.feature"))
	var promised, proven []string
	for _, m := range regexp.MustCompile("(?m)^- `?([A-Z]+-\\d+)`?").FindAllStringSubmatch(glob(t, "prose/*.md"), -1) {
		promised = append(promised, m[1])
	}
	for _, s := range scenarios {
		proven = append(proven, s.id)
	}
	slices.Sort(promised)
	slices.Sort(proven)
	if proven = slices.Compact(proven); !slices.Equal(promised, proven) {
		t.Fatalf("promises %v differ from scenarios %v", promised, proven)
	}
	for _, s := range scenarios {
		t.Run(s.id+" "+s.name, func(t *testing.T) {
			w := &world{t: t, root: t.TempDir(), data: map[string]any{}}
			for _, step := range s.steps {
				var found *binding
				var args []string
				for _, b := range bindings {
					if m := b.pattern.FindStringSubmatch(step); m != nil {
						found, args = b, m[1:]
						break
					}
				}
				if found == nil {
					t.Fatalf("no binding for step: %s", step)
				}
				found.used = true
				found.run(w, args)
			}
		})
	}
	if !t.Failed() {
		for _, b := range bindings {
			if !b.used {
				t.Errorf("unused binding: %s", b.pattern)
			}
		}
	}
}

func (w *world) ok(err error) {
	w.t.Helper()
	if err != nil {
		var e *sys.Error
		if errors.As(err, &e) {
			w.t.Fatal(err, e.Lines)
		}
		w.t.Fatal(err)
	}
}

func (w *world) equal(what string, got, want any) {
	w.t.Helper()
	if got != want {
		w.t.Fatalf("%s: got %v, want %v", what, got, want)
	}
}

func (w *world) write(path, content string) {
	full := filepath.Join(w.root, path)
	w.ok(os.MkdirAll(filepath.Dir(full), 0o755))
	w.ok(os.WriteFile(full, []byte(content), 0o644))
}

func (w *world) errorIs(want string) {
	w.t.Helper()
	var e *sys.Error
	if !errors.As(w.err, &e) {
		w.t.Fatalf("got error %v, want %s", w.err, want)
	}
	w.equal("error", e.Class+"/"+e.Reason, want)
}
