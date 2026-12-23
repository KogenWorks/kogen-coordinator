package silencing

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/KogenAI/kogen-coordinator/git"
)

func rules(ms []Marker) []string {
	var out []string
	for _, m := range ms {
		form := "line"
		if m.WholeFile {
			form = "file"
		}
		out = append(out, fmt.Sprintf("%d %s %s", m.Line, m.Rule, form))
	}
	return out
}

func TestFind(t *testing.T) {
	tests := []struct {
		name, file, text string
		want             []string
	}{
		{"credo next line", "a.ex", "x = 1\n# credo:disable-for-next-line Sample.Check.Nesting\n", []string{"2 Nesting line"}},
		{"credo this file", "a.exs", "# credo:disable-for-this-file Sample.One\n", []string{"1 One file"}},
		{"credo second hash", "a.ex", "## credo:disable-for-previous-line\n", []string{"1 * line"}},
		{"credo after hash", "a.ex", "# reason # credo:disable-for-next-line Sample.Check.One\nx = 1\n", []string{"1 One line"}},
		{"credo comma list", "a.ex", "# credo:disable-for-next-line Sample.One, Sample.Two\nx = 1\n", []string{"1 One line", "1 Two line"}},
		{"sobelow list", "a.ex", "# sobelow_skip [\"Traversal.FileModule\", \"XSS.Raw\"]\n", []string{"1 FileModule line", "1 Raw line"}},
		{"sobelow after hash", "a.ex", "# reason # sobelow_skip [\"XSS.Raw\"]\n", []string{"1 Raw line"}},
		{"elixir interpolation is code", "a.ex", "x = \"#{\n# credo:disable-for-this-file\n1}\"\n", []string{"2 * file"}},
		{"elixir heredoc", "a.ex", "@doc \"\"\"\n# credo:disable-for-this-file\n\"\"\"\n", nil},
		{"elixir sigil", "a.ex", "x = ~S(\n# sobelow_skip\n)\n", nil},
		{"go nolint list", "a.go", "package a\n\nvar x = f() //nolint:errcheck,gosec // r\n", []string{"3 errcheck line", "3 gosec line"}},
		{"go nolint above package", "a.go", "//nolint:gosec\npackage a\n", []string{"1 gosec file"}},
		{"go nolint all", "a.go", "package a\n\nvar x = f() //nolint:all\n", []string{"3 * line"}},
		{"go file ignore", "a.go", "//lint:file-ignore U1000 r\npackage a\n", []string{"1 U1000 file"}},
		{"go nosec", "a.go", "package a\n\nvar x = f() // #nosec G104 G304 -- r\n", []string{"3 G104 line", "3 G304 line"}},
		{"go multiline block nolint", "a.go", "package a\n/*\n * nolint:errcheck\n */\nvar x = f()\n", []string{"2 errcheck line"}},
		{"go raw string", "a.go", "package a\n\nvar x = `\n//nolint\n`\n", nil},
		{"go prose", "a.go", "package a\n\n// We do not use nolint here.\n", nil},
		{"swift modifiers", "a.swift", "// swiftlint:disable:next force_cast force_try - r\n// swiftlint:disable line_length\n", []string{"1 force_cast line", "1 force_try line", "2 line_length file"}},
		{"swift mid sentence", "a.swift", "// trusted, swiftlint:disable:next force_try\n", []string{"1 force_try line"}},
		{"swift raw string", "a.swift", "let y = #\"// swiftlint:disable todo\"#\n", nil},
		{"swift format", "a.swift", "// swift-format-ignore: A, B\n// swift-format-ignore-file\n", []string{"1 A line", "1 B line", "2 * file"}},
		{"js block", "a.js", "/* eslint-disable no-alert, x/no-console -- r */\n", []string{"1 no-alert file", "1 no-console file"}},
		{"js multiline block", "a.js", "/*\n * eslint-disable\n * no-alert,\n * x/no-console\n */\nf()\n", []string{"1 no-alert file", "1 no-console file"}},
		{"js line forms", "a.jsx", "// eslint-disable-next-line no-alert\nf() // eslint-disable-line\n", []string{"1 no-alert line", "2 * line"}},
		{"js biome", "a.mjs", "// biome-ignore lint/suspicious/noExplicitAny: r\n// biome-ignore lint: r\n// biome-ignore-all lint/style: r\n", []string{"1 noExplicitAny line", "2 * line", "3 style file"}},
		{"ts directives", "a.ts", "// @ts-ignore\n// @ts-expect-error r\n// @ts-nocheck\n", []string{"1 ts-ignore line", "2 ts-expect-error line", "3 ts-nocheck file"}},
		{"js template", "a.ts", "const x = `\n// @ts-ignore\n${y}`\n", nil},
		{"js regex with quote", "a.js", "const r = /'/;\n// @ts-ignore\n", []string{"2 ts-ignore line"}},
		{"jsx text", "a.jsx", "const x = <p>don't // @ts-ignore</p>;\n// @ts-ignore\n", []string{"2 ts-ignore line"}},
		{"py noqa", "a.py", "import x  # noqa: E402,F401\nimport y  # noqa\n", []string{"1 E402 line", "1 F401 line", "2 * line"}},
		{"py after hash", "a.py", "x = 1  # reason # noqa: F401\ny = 2  # reason # type: ignore[arg-type]\n", []string{"1 F401 line", "2 arg-type line"}},
		{"py file noqa", "a.py", "# flake8: noqa\n# ruff: noqa: E501\n", []string{"1 * file", "2 E501 file"}},
		{"py type ignore", "a.pyi", "x = 1  # type: ignore[attr-defined, arg-type]\n", []string{"1 attr-defined line", "1 arg-type line"}},
		{"py type ignore before code", "a.py", "# type: ignore\nx = 1\n", []string{"1 * file"}},
		{"py pylint", "a.py", "# pylint: disable=invalid-name\ndef f():\n    x = 1  # pylint: disable=invalid-name\n", []string{"1 invalid-name file", "3 invalid-name line"}},
		{"py pylint semicolon and second", "a.py", "x = 1  # pylint: disable=invalid-name; reason\ny = 2  # pylint: disable=foo # pylint: disable=bar\n", []string{"1 invalid-name line", "2 foo line", "2 bar line"}},
		{"py string", "a.py", "x = \"\"\"\n# noqa\n\"\"\"\ny = '# pylint: disable=todo'\n", nil},
		{"rust attributes", "a.rs", "#![allow(dead_code)]\n#[allow(dead_code, clippy::unwrap_used)]\nfn f() {}\n", []string{"1 dead_code file", "2 dead_code line", "2 unwrap_used line"}},
		{"rust expect reason", "a.rs", "#[expect(unused_variables, reason = \"later\")]\nfn f() {}\n", []string{"1 unused_variables line"}},
		{"rust cfg_attr", "a.rs", "#[cfg_attr(test, allow(dead_code))]\nfn f() {}\n", []string{"1 dead_code line"}},
		{"rust inner in block", "a.rs", "mod m {\n#![allow(dead_code)]\n}\n", []string{"2 dead_code line"}},
		{"rust comment inside allow", "a.rs", "#[allow(\n  dead_code, // reason\n)]\nfn f() {}\n", []string{"1 dead_code line"}},
		{"rust raw string", "a.rs", "let x = r#\"\n#[allow(dead_code)]\n\"#;\n", nil},
		{"shell", "a.sh", "#!/bin/sh\necho a\n# shellcheck disable=SC2034,SC2086\n", []string{"3 SC2034 line", "3 SC2086 line"}},
		{"shell before code", "a.bash", "#!/bin/bash\n# shellcheck disable=SC2034\nx=1\n", []string{"2 SC2034 file"}},
		{"shell heredoc", "a.sh", "cat <<EOF\n# shellcheck disable=SC2034\nEOF\n", nil},
		{"shell dollar hash", "a.sh", "echo $#\n# shellcheck disable=all\n", []string{"2 * line"}},
		{"shell after hash", "a.sh", "#!/bin/sh\necho a\n# reason # shellcheck disable=SC2034\n", []string{"3 SC2034 line"}},
		{"not read extension", "a.md", "// @ts-ignore\n", nil},
		{"not read folder", "third_party/a.go", "package a\n\nvar x = f() //nolint\n", nil},
		{"not read testdata", "lib/testdata/a.go", "package a\n\nvar x = f() //nolint\n", nil},
		{"generated header", "a.go", "// Code generated by x. DO NOT EDIT.\npackage a\n\nvar x = f() //nolint\n", nil},
		{"generated tag", "a.ts", "// @generated\n// @ts-ignore\n", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := rules(Find(tc.file, tc.text))
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFindFillsMarker(t *testing.T) {
	got := Find("a.ex", "x = 1\n# credo:disable-for-next-line Sample.Check.SampleOne\n")
	want := []Marker{{Line: 2, Tool: "credo", Rule: "SampleOne", Text: "# credo:disable-for-next-line Sample.Check.SampleOne"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestPatterns(t *testing.T) {
	tests := []struct {
		name, text string
		want       []string
	}{
		{"alternatives", "# credo:disable-for-next-line /Warning\\.One|Readability\\.Two/\n", []string{"1 One line", "1 Two line"}},
		{"anything", "# credo:disable-for-next-line /.*/\n", []string{"1 * line"}},
		{"one name", "# credo:disable-for-next-line /Refactor\\.Nesting/\n", []string{"1 Nesting line"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := rules(Find("a.ex", tc.text)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPermissions(t *testing.T) {
	text := strings.Join([]string{
		"# Title",
		"This change silences Sample.Check.SampleOne in lib/a.ex: the macro needs it.",
		"This change edits the lint configuration .credo.exs: the check was renamed.",
		"```",
		"This change silences SampleTwo in lib/a.ex: an example.",
		"```",
		"<!--",
		"This change edits the lint configuration .sobelow-conf: a draft.",
		"-->",
		"This change silences SampleTwo in lib/a.ex.",
		"This change silences * in lib/a.ex: everything.",
		"This change edits the lint configuration .credo.exs: .",
		"This change silences SampleTwo in lib/*.ex: many files.",
		"This change silences SampleTwo in lib/: a folder.",
		"This change silences SampleTwo in ../a.ex: outside.",
		"This change edits the README to explain the flag.",
		"````",
		"This change silences Inside in lib/a.ex: four ticks.",
		"```",
		"This change silences StillInside in lib/a.ex: three ticks do not close four.",
		"````",
	}, "\n")
	perms, mistakes := Permissions(text)
	wantPerms := []Permission{
		{Line: 2, Rule: "SampleOne", Path: "lib/a.ex", Reason: "the macro needs it"},
		{Line: 3, Path: ".credo.exs", Reason: "the check was renamed"},
	}
	if !reflect.DeepEqual(perms, wantPerms) {
		t.Errorf("permissions: got %+v, want %+v", perms, wantPerms)
	}
	var lines []int
	for _, m := range mistakes {
		lines = append(lines, m.Line)
	}
	if want := []int{10, 11, 12, 13, 14, 15}; !reflect.DeepEqual(lines, want) {
		t.Errorf("mistakes: got %v, want %v", lines, want)
	}
}

// ---- two trees ----

type fixture struct {
	t    *testing.T
	dir  string
	repo *git.Repo
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	f := &fixture{t: t, dir: t.TempDir()}
	f.run("init", "-q")
	f.repo = git.New(f.dir, nil)
	return f
}

func (f *fixture) run(args ...string) string {
	f.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = f.dir
	out, err := cmd.Output()
	if err != nil {
		f.t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

// tree makes files the only content of the repository and returns its tree.
func (f *fixture) tree(files map[string]string) string {
	f.t.Helper()
	entries, _ := os.ReadDir(f.dir)
	for _, e := range entries {
		if e.Name() != ".git" {
			os.RemoveAll(filepath.Join(f.dir, e.Name()))
		}
	}
	for p, text := range files {
		full := filepath.Join(f.dir, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			f.t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			f.t.Fatal(err)
		}
	}
	f.run("add", "-A", "-f", ".")
	return f.run("write-tree")
}

const sample = "# credo:disable-for-next-line Sample.Check.SampleOne\nx = 1\n"

func riseSummary(r Result) []string {
	var out []string
	for _, x := range r.Rises {
		form := "line"
		if x.WholeFile {
			form = "file"
		}
		out = append(out, fmt.Sprintf("%s %s %s %d", x.Tool, x.Rule, form, x.Added))
	}
	return out
}

func TestCompareRises(t *testing.T) {
	tests := []struct {
		name          string
		before, after map[string]string
		options       Options
		want          []string
		wantFiles     []string // path:line of markers on added lines
	}{
		{"added", map[string]string{"lib/a.ex": "x = 1\n"}, map[string]string{"lib/a.ex": sample}, Options{},
			[]string{"credo SampleOne line 1"}, []string{"lib/a.ex:1"}},
		{"moved to another file adds nothing", map[string]string{"lib/a.ex": sample, "lib/b.ex": "z = 1\n"},
			map[string]string{"lib/a.ex": "x = 1\n", "lib/b.ex": sample}, Options{}, nil, nil},
		{"renamed with a new reason adds nothing", map[string]string{"a.go": "package a\n\nvar x = f() //nolint:errcheck // old\n"},
			map[string]string{"b.go": "package a\n\nvar x = f() //nolint:errcheck // new\n"}, Options{}, nil, nil},
		{"turned form adds nothing", map[string]string{"lib/a.ex": sample},
			map[string]string{"lib/a.ex": "x = 1\n# credo:disable-for-previous-line Sample.Check.SampleOne\n"}, Options{}, nil, nil},
		{"removal is no finding", map[string]string{"lib/a.ex": sample}, map[string]string{"lib/a.ex": "x = 1\n"}, Options{}, nil, nil},
		{"second silence while the first moves", map[string]string{"lib/a.ex": sample, "lib/b.ex": "z = 3\n"},
			map[string]string{"lib/a.ex": "x = 1\n", "lib/b.ex": sample + sample}, Options{},
			[]string{"credo SampleOne line 1"}, []string{"lib/b.ex:1", "lib/b.ex:3"}},
		{"whole file for a line one", map[string]string{"lib/a.ex": sample},
			map[string]string{"lib/a.ex": "# credo:disable-for-this-file Sample.Check.SampleOne\nx = 1\n"}, Options{},
			[]string{"credo SampleOne file 1"}, []string{"lib/a.ex:1"}},
		{"excluded", map[string]string{"lib/a.ex": "x = 1\n"}, map[string]string{"lib/a.ex": sample},
			Options{Exclude: []string{"lib"}}, nil, nil},
		{"new content", map[string]string{"lib/a.ex": "x = 1\n"}, map[string]string{"lib/a.ex": "x = 1\n"},
			Options{Content: map[string]string{"lib/a.ex": "x = 1\n" + sample}},
			[]string{"credo SampleOne line 1"}, []string{"lib/a.ex:2"}},
		{"permitted rule in its file", map[string]string{"lib/a.ex": "x = 1\n", "lib/b.ex": "x = 1\n"},
			map[string]string{"lib/a.ex": sample, "lib/b.ex": sample},
			Options{Permissions: []Permission{{Rule: "SampleOne", Path: "lib/a.ex", Reason: "r"}}},
			[]string{"credo SampleOne line 1"}, []string{"lib/b.ex:1"}},
		{"gained header", map[string]string{"a.go": "package a\n"},
			map[string]string{"a.go": "// Code generated by x. DO NOT EDIT.\npackage a\n\nvar x = f() //nolint\n", "b.go": "// @generated\npackage b\n//nolint\n"},
			Options{}, []string{"generated generated-header file 1"}, []string{"a.go:1"}},
		{"gained header on line 2", map[string]string{"a.go": "package a\n"},
			map[string]string{"a.go": "package a\n// @generated\n"},
			Options{}, []string{"generated generated-header file 1"}, []string{"a.go:2"}},
		{"not read", map[string]string{"a.go": "package a\n"},
			map[string]string{"README.md": "// @ts-ignore\n", "vendor/a.go": "package a\n//nolint\n", ".kogen/a.go": "package a\n//nolint\n"}, Options{}, nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			before := f.tree(tc.before)
			after := f.tree(tc.after)
			res, err := Compare(f.repo, before, after, tc.options)
			if err != nil {
				t.Fatal(err)
			}
			if got := riseSummary(res); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("rises: got %q, want %q", got, tc.want)
			}
			var files []string
			for _, r := range res.Rises {
				for _, fr := range r.Files {
					for _, m := range fr.Markers {
						files = append(files, fmt.Sprintf("%s:%d", fr.Path, m.Line))
					}
				}
			}
			if !reflect.DeepEqual(files, tc.wantFiles) {
				t.Errorf("markers on added lines: got %q, want %q", files, tc.wantFiles)
			}
		})
	}
}

func TestCompareConfigs(t *testing.T) {
	tests := []struct {
		name          string
		before, after map[string]string
		perms         []Permission
		want          []string
	}{
		{"changed, deleted and added beside the language",
			map[string]string{"lib/a.ex": "x = 1\n", ".credo.exs": "%{}\n", ".sobelow-conf": "[]\n", "deps/x/.credo.exs": "%{}\n"},
			map[string]string{"lib/a.ex": "x = 1\n", ".credo.exs": "%{a: 1}\n", "apps/api/.credo.exs": "%{}\n", "deps/x/.credo.exs": "%{a: 1}\n", ".golangci.yml": "x\n"},
			nil, []string{"apps/api/.credo.exs added", ".credo.exs changed", ".sobelow-conf deleted"}},
		{"added without its language", map[string]string{"main.go": "package a\n"},
			map[string]string{"main.go": "package a\n", ".credo.exs": "%{}\n"}, nil, nil},
		{"permitted", map[string]string{"lib/a.ex": "x = 1\n", ".credo.exs": "%{}\n"},
			map[string]string{"lib/a.ex": "x = 1\n", ".credo.exs": "%{a: 1}\n"},
			[]Permission{{Path: ".credo.exs", Reason: "r"}}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			before := f.tree(tc.before)
			after := f.tree(tc.after)
			res, err := Compare(f.repo, before, after, Options{Permissions: tc.perms})
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, c := range res.Configs {
				got = append(got, c.Path+" "+c.Change)
			}
			// sort-insensitive: the order is by path, which the want list follows.
			if len(got) != len(tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
			seen := map[string]bool{}
			for _, g := range got {
				seen[g] = true
			}
			for _, w := range tc.want {
				if !seen[w] {
					t.Errorf("got %q, want %q", got, tc.want)
				}
			}
		})
	}
}
