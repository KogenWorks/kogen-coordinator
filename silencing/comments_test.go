package silencing

import (
	"fmt"
	"reflect"
	"testing"
)

func TestAddedComments(t *testing.T) {
	const doc = "package a\n\n// one is one.\nfunc one() {}\n"
	tests := []struct {
		name          string
		before, after map[string]string
		options       Options
		want          []string
	}{
		{"added above and after code", map[string]string{"a.go": "package a\n"},
			map[string]string{"a.go": "package a\n\n// two is two.\nvar two = 2 // inline\n"}, Options{},
			[]string{"a.go:3", "a.go:4"}},
		{"added in a test file and in each language", map[string]string{"x": "x\n"},
			map[string]string{"a_test.go": "// top\npackage a\n// t\n", "lib/a.ex": "# e\n", "a.swift": "/// s\n", "a.ts": "/**\n * j\n */\n", "run": "#!/bin/sh\n# h\n", "x": "x\n"},
			Options{}, []string{"a.swift:1", "a.ts:1", "a.ts:2", "a.ts:3", "a_test.go:1", "a_test.go:3", "lib/a.ex:1", "run:2"}},
		{"elixir doc comments flagged while moduledoc and doc false pass", map[string]string{"lib/a.ex": "defmodule A do\nend\n"},
			map[string]string{"lib/a.ex": "defmodule A do\n  @moduledoc \"\"\"\n  Module doc.\n  \"\"\"\n  @doc false\n  def hidden, do: 0\n  @doc \"Returns one.\"\n  def one, do: 1\n  @typedoc \"The id.\"\n  @type id :: integer()\nend\n"},
			Options{}, []string{"lib/a.ex:7", "lib/a.ex:9"}},
		{"new comment hidden next to deleted one in same hunk", map[string]string{"a.go": "package a\n\n// alpha tracks retries.\nvar n = 2\n", "b.go": "package a\n\n// old note\nvar x = 1\n", "c.go": "package a\n\n// old note\nfunc one() {}\n"},
			map[string]string{"a.go": "package a\n\n// zebra formats output.\nvar n = 1\n", "b.go": "package a\n\nvar x = 2 // old note extended\n", "c.go": "package a\n\nfunc one(x int) {}\n// brand new explanation\nfunc two() {}\n"}, Options{},
			[]string{"a.go:3", "b.go:3", "c.go:4"}},
		{"comment added in a moved block", map[string]string{"a.go": "package a\n\n// existing\nfunc one() {\n\tx()\n}\n", "b.go": "package a\n"},
			map[string]string{"a.go": "package a\n", "b.go": "package a\n\n// existing\nfunc one() {\n\t// added inside moved block\n\tx()\n}\n"}, Options{},
			[]string{"b.go:5"}},
		{"trailing comment on changed code line", map[string]string{"a.go": "package a\nvar x = 1\n"},
			map[string]string{"a.go": "package a\nvar x = 2 // why two\n"}, Options{}, []string{"a.go:2"}},
		{"moved to another file", map[string]string{"a.go": doc, "b.go": "package a\n"},
			map[string]string{"a.go": "package a\n", "b.go": "package a\n\n\t// one is one.\nfunc one() {}\n"}, Options{}, nil},
		{"renamed file", map[string]string{"a.go": doc}, map[string]string{"sub/b.go": doc + "\nvar x = 1\n"}, Options{}, nil},
		{"re-indented block", map[string]string{"a.go": "package a\nfunc f(ok bool) {\n\t// keep\n\tx()\n}\n"},
			map[string]string{"a.go": "package a\nfunc f(ok bool) {\n\tif ok {\n\t\t// keep\n\t\tx()\n\t}\n}\n"}, Options{}, nil},
		{"rewritten in place", map[string]string{"a.go": doc},
			map[string]string{"a.go": "package a\n\n// one returns nothing.\nfunc one() {}\n"}, Options{}, nil},
		{"reworded with no word kept and no code changed", map[string]string{"a.go": doc},
			map[string]string{"a.go": "package a\n\n// Prazno.\nfunc one() {}\n"}, Options{}, nil},
		{"reason required above a serial test case", map[string]string{"x": "x\n"},
			map[string]string{
				"test/a_test.exs": "defmodule ATest do\n  # extra\n\n  # Changes application env,\n  # so it runs alone.\n  use A.DataCase, async: false\nend\n",
				"test/b_test.exs": "defmodule BTest do\n  use ExUnit.Case, async: false # Owns a port.\nend\n",
				"test/c_test.exs": "defmodule CTest do\n  # why\n  use ExUnit.Case, async: true\nend\n",
				"x":               "x\n",
			}, Options{}, []string{"test/a_test.exs:2", "test/c_test.exs:2"}},
		{"grown by a line", map[string]string{"a.go": doc},
			map[string]string{"a.go": "package a\n\n// one returns nothing\n// at all.\nfunc one() {}\n"}, Options{}, []string{"a.go:4"}},
		{"code beside an old trailing comment", map[string]string{"a.go": "package a\nvar a = 1 // a\n"},
			map[string]string{"a.go": "package a\nvar a    = 2 // a\n"}, Options{}, nil},
		{"marks in strings and heredocs", map[string]string{"a.go": "package a\n", "a.ex": "x\n", "a.sh": "#!/bin/sh\n"},
			map[string]string{
				"a.go": "package a\nvar u = \"https://x\"\nvar r = `\n// no`\n",
				"a.ex": "@moduledoc \"\"\"\n# no\n\"\"\"\ns = \"\"\"\n# no\n\"\"\"\ny = \"#{1}\"\n",
				"a.sh": "#!/bin/sh\ncat <<'EOF'\n# no\nEOF\n",
			}, Options{}, nil},
		{"directives, silences and example output", map[string]string{"x": "x\n"},
			map[string]string{
				"a.go":      "//go:build linux\n\npackage a\n\nvar x = f() //nolint:errcheck\n",
				"a.swift":   "// swift-tools-version: 6.0\n",
				"a.ts":      "/// <reference types=\"node\" />\n// @ts-check\nexport const x = 1\n",
				"a.sh":      "#!/bin/sh\n# shellcheck shell=sh\n# shellcheck disable=SC2034\n",
				"a_test.go": "package a\nfunc Example() {\n\t// Output:\n\t// 1\n}\n",
				"x":         "x\n",
			}, Options{}, nil},
		{"generated, vendored and acceptance files", map[string]string{"x": "x\n"},
			map[string]string{"a.go": "// Code generated by x. DO NOT EDIT.\npackage a\n// generated\n", "vendor/a.go": "// v\n", "features/steps/a.js": "// f\n", "lib/testdata/a.go": "// d\n", "x": "x\n"},
			Options{}, nil},
		{"permitted file only", map[string]string{"x": "x\n"}, map[string]string{"a.go": "// a\n", "b.go": "// b\n", "x": "x\n"},
			Options{Permissions: []Permission{{Rule: commentsRule, Path: "a.go", Reason: "r"}}}, []string{"b.go:1"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			before := f.tree(tc.before)
			after := f.tree(tc.after)
			added, err := AddedComments(f.repo, before, after, tc.options)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, c := range added {
				got = append(got, fmt.Sprintf("%s:%d", c.Path, c.Line))
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCommentPermission(t *testing.T) {
	perms, mistakes := Permissions("This change adds comments in lib/a.ex: the license asks for it.\nThis change adds comments in lib/*.ex: all.\n")
	want := []Permission{{Line: 1, Rule: commentsRule, Path: "lib/a.ex", Reason: "the license asks for it"}}
	if !reflect.DeepEqual(perms, want) || len(mistakes) != 1 {
		t.Errorf("got %+v and %+v", perms, mistakes)
	}
}
