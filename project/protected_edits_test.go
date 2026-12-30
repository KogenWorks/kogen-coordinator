package project

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/KogenAI/kogen-loop/sys"
)

func declare(path, reason string) string {
	return "This change edits protected file " + path + ": " + reason + "."
}

func TestProtectedEditsParsingAndValidation(t *testing.T) {
	t.Run("parsing", func(t *testing.T) {
		for _, tc := range []struct {
			name, text string
			edits      []ProtectedEdit
			mistakes   []ProtectedEditMistake
		}{
			{name: "declaration with trailing carriage return and spaces", text: declare("go.sum", "refresh: all of v1.2") + "  \r\n",
				edits: []ProtectedEdit{{"go.sum", "refresh: all of v1.2"}}},
			{name: "text order", text: declare("b", "second name") + "\n" + declare("a", "first name"),
				edits: []ProtectedEdit{{"b", "second name"}, {"a", "first name"}}},
			{name: "blank reason", text: "# T\nThis change edits protected file a:   .",
				mistakes: []ProtectedEditMistake{{2, "This change edits protected file a:   ."}}},
			{name: "no period and other forms", text: "This change edits protected file a: x\nThis change edits protected a.\nThis change edits protected file a: x. <!-- n -->",
				mistakes: []ProtectedEditMistake{{1, "This change edits protected file a: x"}, {2, "This change edits protected a."}, {3, "This change edits protected file a: x. <!-- n -->"}}},
			{name: "not in the first column", text: " " + declare("a", "x") + "\n- " + declare("a", "x")},
			{name: "backtick and tilde fences", text: "````\n```\n" + declare("a", "x") + "\n````\n~~~text\n" + declare("b", "x") + "\n~~~\n" + declare("c", "x"),
				edits: []ProtectedEdit{{"c", "x"}}},
			{name: "indented blocks", text: "    " + declare("a", "x") + "\n\t" + declare("b", "x") + "\n    ```\n" + declare("c", "x"),
				edits: []ProtectedEdit{{"c", "x"}}},
			{name: "comments", text: "<!-- " + declare("a", "x") + " -->\ntext <!--\n" + declare("b", "x") + "\n--> <!--\n" + declare("c", "x") + "\n-->\n`<!--` is literal\n" + declare("d", "x"),
				edits: []ProtectedEdit{{"d", "x"}}},
			{name: "ignored sections end at level one or two", text: "## Source comparison\n" + declare("a", "x") + "\n### Sub\n" + declare("b", "x") +
				"\n## Feasibility\n" + declare("c", "x") + "\n## Tests\n" + declare("d", "x") + "\n# Next\n" + declare("e", "x") + "\n## Tests\n## Decisions\n" + declare("f", "x"),
				edits: []ProtectedEdit{{"e", "x"}, {"f", "x"}}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				edits, mistakes := ProtectedEdits(tc.text)
				if !reflect.DeepEqual(edits, tc.edits) || !reflect.DeepEqual(mistakes, tc.mistakes) {
					t.Fatalf("got %+v and %+v, want %+v and %+v", edits, mistakes, tc.edits, tc.mistakes)
				}
			})
		}
	})

	root := gitRepo(t)
	md := func(slug, step, body string) string {
		return "# Guarded\n\nSlug: " + slug + "\nAcceptance:\n- " + FeaturePath(slug) + "\n- " + step + "\n\n" + body + "\n"
	}
	writeFile(t, root, ConfigPath, "version: 1\nprotect: ['guard/**', 'list[1].txt', 'brace{a}.txt']\n")
	writeFile(t, root, IntentMDPath("older"), md("older", "lib/older.js", "Older."))
	writeFile(t, root, IntentDir("older")+"/notes.txt", "notes\n")
	writeFile(t, root, "lib/older.js", "older\n")
	writeFile(t, root, FeaturePath("mine"), "Feature: Mine\n")
	writeFile(t, root, "lib/mine.js", "mine\n")
	writeFile(t, root, "guard/a.txt", "a\n")
	writeFile(t, root, "guard/sub/b.txt", "b\n")
	writeFile(t, root, "src/main.go", "package main\n")
	writeFile(t, root, ".kogen/local/approvals/mine.json", "{}\n")
	for link, target := range map[string]string{"guard/link.txt": "a.txt", "guard/linked": "sub"} {
		if err := os.Symlink(target, filepath.Join(root, link)); err != nil {
			t.Fatal(err)
		}
	}
	validate := func(t *testing.T, body string) ([]ProtectedEdit, []string) {
		t.Helper()
		writeFile(t, root, IntentMDPath("mine"), md("mine", "lib/mine.js", body))
		intent, err := LoadIntent(root, "mine")
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := LoadConfig(root)
		if err != nil {
			t.Fatal(err)
		}
		edits, err := ValidateProtectedEdits(root, "mine", cfg, intent)
		if err == nil {
			return edits, nil
		}
		var failure *sys.Error
		if !errors.As(err, &failure) || edits != nil {
			t.Fatalf("got %v with edits %+v, want only a *sys.Error", err, edits)
		}
		return nil, failure.Lines
	}

	t.Run("every source of protection, sorted", func(t *testing.T) {
		want := []string{
			IntentDir("older") + "/notes.txt", ModelsPath, ConfigPath, "brace{a}.txt",
			"guard/a.txt", "guard/new.txt", "lib/older.js", "list[1].txt",
		}
		var body []string
		for _, p := range slices.Backward(want) {
			body = append(body, declare(p, "update it"))
		}
		edits, problems := validate(t, strings.Join(body, "\n"))
		var got []string
		for _, e := range edits {
			got = append(got, e.Path)
		}
		if problems != nil || !slices.Equal(got, want) {
			t.Fatalf("got %q and problems %q, want %q", got, problems, want)
		}
	})

	for _, tc := range []struct{ name, path, extra, want string }{
		{"star", "guard/*.txt", "", "wildcard"},
		{"question mark", "guard/?.txt", "", "wildcard"},
		{"absolute", "/etc/hosts", "", "not a normal"},
		{"empty", "", "", "not a normal"},
		{"dot", "guard/./a.txt", "", "not a normal"},
		{"dot dot", "guard/../guard/a.txt", "", "not a normal"},
		{"backslash", `guard\a.txt`, "", "not a normal"},
		{"NUL", "guard/a\x00.txt", "", "not a normal"},
		{"git", "guard/.GIT/config", "", ".git component"},
		{"local lineup", LocalModelsPath, "", "local custody"},
		{"local approval", ".kogen/local/approvals/mine.json", "", "local custody"},
		{"own directory", IntentMDPath("mine"), "", "belongs to this Intent"},
		{"own acceptance", "lib/mine.js", "", "belongs to this Intent"},
		{"retired", "guard/a.txt", "This change retires guard/a.txt.", "also retired"},
		{"symlink", "guard/link.txt", "", "symlink"},
		{"under a symlink", "guard/linked/b.txt", "", "symlink"},
		{"directory", "guard/sub", "", "not a regular file"},
		{"unprotected", "src/main.go", "", "not a protected path"},
		{"missing earlier Intent file", "lib/absent.js", "", "not a protected path"},
		{"twice", "guard/a.txt", declare("guard/a.txt", "again"), "declared twice"},
		{"malformed", "guard/a.txt", "This change edits protected guard/a.txt", "intent.md line"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, problems := validate(t, declare(tc.path, "update it")+"\n"+tc.extra)
			if !slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, tc.want) }) {
				t.Fatalf("got %q, want a problem with %q", problems, tc.want)
			}
		})
	}

	t.Run("one error names every problem", func(t *testing.T) {
		_, problems := validate(t, declare("src/main.go", "x")+"\n"+declare("guard/*", "x")+"\nThis change edits protected y")
		if len(problems) != 3 {
			t.Fatalf("got %q, want 3 problems", problems)
		}
	})

	t.Run("config declaration naming a check without a verb is accepted", func(t *testing.T) {
		edits, problems := validate(t, declare(ConfigPath, "update go-test to add a time guard"))
		if problems != nil || len(edits) != 1 || edits[0].Path != ConfigPath {
			t.Fatalf("got %+v and problems %q, want single accepted edit for %s", edits, problems, ConfigPath)
		}
	})
}

type protectedCase struct {
	name, path, before, after, reason string
	startMode, mode                   fs.FileMode
	noStart, noCandidate              bool
	siblings                          map[string]string
	prepare                           func(t *testing.T, full string)
	want                              []string
}

func (tc protectedCase) run(t *testing.T, startCfg *Config) {
	t.Helper()
	root := t.TempDir()
	for rel, data := range tc.siblings {
		writeFile(t, root, rel, data)
	}
	startMode, mode := tc.startMode, tc.mode
	if startMode == 0 {
		startMode = 0o644
	}
	if mode == 0 {
		mode = startMode
	}
	full := filepath.Join(root, tc.path)
	if !tc.noCandidate {
		writeFile(t, root, tc.path, tc.after)
		if err := os.Chmod(full, mode); err != nil {
			t.Fatal(err)
		}
	}
	if tc.prepare != nil {
		tc.prepare(t, full)
	}
	read := func(rel string) ([]byte, fs.FileMode, bool, error) {
		if rel != tc.path || tc.noStart {
			return nil, 0, false, nil
		}
		return []byte(tc.before), startMode, true, nil
	}
	problems := CheckProtectedEdits(startCfg, read, root, []ProtectedEdit{{Path: tc.path, Reason: tc.reason}})
	if len(problems) != len(tc.want) {
		t.Fatalf("got %q, want %d problems with %q", problems, len(tc.want), tc.want)
	}
	for i, want := range tc.want {
		if !strings.HasPrefix(problems[i], tc.path+": ") || !strings.Contains(problems[i], want) {
			t.Fatalf("got %q, want problem %d to name %s and %q", problems, i, tc.path, want)
		}
	}
}

const guardedConfig = `version: 1
commands:
  setup:
    - 'npm ci --frozen-lockfile'
  fix:
    - 'gofmt -w .'
  checks:
    - name: lint
      run: 'lint --strict --warnings-as-errors --max-warnings=0 -Werror -D warnings --check --check-formatted --frozen --locked'
    - name: script
      run: './tools/verify'
  acceptance:
    run: 'run $KOGEN_ACCEPTANCE_FEATURES ${KOGEN_ACCEPTANCE_REPORT}'
protect:
  - 'guard/**'
`

func TestCheckProtectedEditsIntegrity(t *testing.T) {
	startCfg, err := ParseConfig(guardedConfig, ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	changed := func(old, new string) string {
		if !strings.Contains(guardedConfig, old) {
			t.Fatalf("fixture lacks %q", old)
		}
		return strings.Replace(guardedConfig, old, new, 1)
	}
	config := func(name, after, reason string, want ...string) protectedCase {
		return protectedCase{name: name, path: ConfigPath, before: guardedConfig, after: after, reason: reason, want: want}
	}
	file := func(name, path, before, after, reason string, want ...string) protectedCase {
		return protectedCase{name: name, path: path, before: before, after: after, reason: reason, want: want}
	}
	link := func(target string, make func(string, string) error) func(*testing.T, string) {
		return func(t *testing.T, full string) {
			t.Helper()
			other := filepath.Join(filepath.Dir(full), target)
			if err := errors.Join(os.Rename(full, other), make(other, full)); err != nil {
				t.Fatal(err)
			}
		}
	}

	cases := []protectedCase{
		file("edited", "guard/a", "a", "b", "x"),
		{name: "created", path: "guard/a", after: "b", noStart: true},
		{name: "absent on both sides", path: "guard/a", noStart: true, noCandidate: true},
		{name: "symlink with equal bytes", path: "guard/a", before: "a", after: "a", prepare: link("b", os.Symlink), want: []string{"symlink"}},
		{name: "hard link", path: "guard/a", before: "a", after: "a", prepare: link("b", func(other, full string) error { return os.Link(other, full) }), want: []string{"hard link"}},
		{name: "below a symlink", path: "guard/sub/a", before: "a", after: "a", prepare: func(t *testing.T, full string) {
			dir := filepath.Dir(full)
			if err := errors.Join(os.Rename(dir, dir+"2"), os.Symlink(dir+"2", dir)); err != nil {
				t.Fatal(err)
			}
		}, want: []string{"symlink"}},
		{name: "directory", path: "guard/a", before: "a", noCandidate: true, prepare: func(t *testing.T, full string) {
			if err := os.MkdirAll(full, 0o755); err != nil {
				t.Fatal(err)
			}
		}, want: []string{"not a regular file"}},
		{name: "deleted", path: "guard/a", before: "a", reason: "delete it", noCandidate: true, want: []string{"deleted"}},
		{name: "configuration deleted", path: ConfigPath, before: guardedConfig, reason: "remove it", noCandidate: true, want: []string{"deleted"}},
		{name: "lineup removed", path: ModelsPath, before: "x", reason: "Remove the lineup", noCandidate: true},
		{name: "lineup deleted", path: ModelsPath, before: "x", reason: "Delete it", noCandidate: true},
		{name: "lineup retired", path: ModelsPath, before: "x", reason: "retire it", noCandidate: true},
		{name: "lineup dropped", path: ModelsPath, before: "x", reason: "drop it", noCandidate: true},
		{name: "lineup deleted without a whole verb", path: ModelsPath, before: "x", reason: "a removed drop-in", noCandidate: true, want: []string{"deleted"}},
		file("unnormal path", "guard/../a", "a", "a", "x", "not a normal"),
		file("valid lineup", ModelsPath, "x", ModelsTemplate(), "x"),
		file("invalid lineup", ModelsPath, "x", "other: 1\n", "x", "unknown key other", "models is required"),

		config("comment added", guardedConfig+"# note\n", "x"),
		config("entries added", changed("  fix:\n", "    - 'go mod download'\n  fix:\n"), "x"),
		config("unparseable", "version: 2\n", "x", "version must be 1"),
		config("no checks", changed(guardedConfig[strings.Index(guardedConfig, "  checks:"):strings.Index(guardedConfig, "  acceptance:")], "  checks: []\n"), "remove lint and script", "must not be empty"),
		config("features variable", changed("$KOGEN_ACCEPTANCE_FEATURES", "all"), "x", "KOGEN_ACCEPTANCE_FEATURES"),
		config("report variable", changed("${KOGEN_ACCEPTANCE_REPORT}", "none"), "x", "KOGEN_ACCEPTANCE_REPORT"),
		config("check renamed unnamed", changed("name: script", "name: verify"), "replace it", "check script must keep its name and command (to allow this, the reason must name script and include remove, delete, retire, drop or replace)"),
		config("check renamed by name", changed("name: script", "name: verify"), "Replace script"),
		config("name inside a longer word", changed("name: script", "name: verify"), "remove script-runner", "check script must keep its name and command (to allow this, the reason must name script and include remove, delete, retire, drop or replace)"),
		config("check changed by name without a verb", changed("'./tools/verify'", "'./tools/verify all'"), "script", "check script must keep its name and command (to allow this, the reason must name script and include remove, delete, retire, drop or replace)"),
		config("check replaced with valid command", changed("'./tools/verify'", "'timeout 600 ./tools/verify'"), "replace script"),
		config("check replaced with noop", changed("'./tools/verify'", "'true'"), "replace script", "does nothing"),
		config("check replaced with swallow", changed("'./tools/verify'", "'./tools/verify || true'"), "replace script", "swallows errors"),
		config("check replaced with skip", changed("'./tools/verify'", "'./tools/verify -skip TestSlow'"), "replace script", "skips work"),
		config("every guarded flag dropped", changed("lint --strict --warnings-as-errors --max-warnings=0 -Werror -D warnings --check --check-formatted --frozen --locked", "lint --strict-markers -Werror=unused --frozen-lockfile"), "replace lint",
			"--strict", "--warnings-as-errors", "--max-warnings", "-Werror", "-D warnings", "--check", "--check-formatted", "flag --frozen", "--locked"),
		config("guarded flags kept", changed("lint --strict", "lint -v --strict"), "replace lint"),
		config("setup flag dropped", changed("npm ci --frozen-lockfile", "npm install"), "change setup", "--frozen-lockfile"),
		config("setup replaced by another tool", changed("npm ci --frozen-lockfile", "pnpm install"), "change setup"),
		config("setup removed", changed("\n    - 'npm ci --frozen-lockfile'", " []"), "remove setup"),
		config("setup unnamed", changed("\n    - 'npm ci --frozen-lockfile'", " []"), "x", `commands.setup must keep "npm ci --frozen-lockfile" (to allow this, the reason must name setup)`),
		config("fix unnamed", changed("gofmt -w .", "goimports -w ."), "x", `commands.fix must keep "gofmt -w ." (to allow this, the reason must name fix)`),
		config("protect unnamed", changed("guard/**", "other/**"), "x", `protect must keep "guard/**" (to allow this, the reason must name protect)`),
		config("protect named", changed("guard/**", "other/**"), "narrow protect"),
		config("affected added", changed("      run: './tools/verify'\n", "      run: './tools/verify'\n      affected: './tools/verify changed'\n"), "x"),
		config("affected does nothing", changed("      run: './tools/verify'\n", "      run: './tools/verify'\n      affected: 'true'\n"), "script", "does nothing"),
		config("redirected swallow", changed("'./tools/verify'", "'./tools/verify || true>log'"), "replace script", "swallows"),
	}
	for run, problem := range map[string]string{
		"true": "does nothing", ":": "does nothing", "exit 0": "does nothing",
		"a || true": "swallows", "a || :": "swallows", "a || exit 0": "swallows",
		"go test -skip X": "skips", "cargo test -- --skip=x": "skips",
	} {
		cases = append(cases,
			config("added check "+run, changed("  acceptance:", "    - name: more\n      run: '"+run+"'\n  acceptance:"), "x", problem),
			config("added setup "+run, changed("  fix:\n", "    - '"+run+"'\n  fix:\n"), "setup", problem),
			config("added fix "+run, changed("  checks:\n", "    - '"+run+"'\n  checks:\n"), "fix", problem))
	}

	manifest := `{"scripts":{"test":"jest"},"eslintConfig":{"a":1},"prettier":{},"jest":{},"vitest":{},"biome":{},"version":"1"}`
	swap := func(old, new string) string { return strings.Replace(manifest, old, new, 1) }
	cases = append(cases,
		file("manifest version", "package.json", manifest, swap(`"version":"1"`, `"version":"2"`), "x"),
		file("manifest reordered", "package.json", `{"jest":{"a":1,"b":2}}`, `{"jest":{"b":2,"a":1}}`, "x"),
		file("script added", "web/package.json", manifest, swap(`"test":"jest"`, `"test":"jest","e2e":"playwright"`), "x"),
		file("noop script added", "package.json", manifest, swap(`"test":"jest"`, `"test":"jest","e2e":":"`), "x", "does nothing"),
		file("swallowing script named", "package.json", manifest, swap(`"test":"jest"`, `"test":"jest || true"`), "scripts", "swallows"),
		file("skipping script named", "package.json", manifest, swap(`"test":"jest"`, `"test":"jest --skipX"`), "scripts", "skips"),
		file("script removed", "package.json", manifest, swap(`"test":"jest"`, ``), "x", "scripts.test must keep"),
		file("array manifest", "package.json", manifest, `[]`, "x", "JSON object"),
	)
	for _, key := range []string{"eslintConfig", "prettier", "jest", "vitest", "biome"} {
		after := swap(`"`+key+`":`, `"`+key+`2":`)
		cases = append(cases,
			file(key+" unnamed", "package.json", manifest, after, "x", key+" must stay"),
			file(key+" named", "package.json", manifest, after, "change "+key))
	}

	goMod := "module a\n\ngo 1.25\n\nrequire b v1.0.0\n\nreplace (\n\tc => ../c\n\td => ../d\n)\n\nexclude b v0.1.0\n"
	cases = append(cases,
		file("replace reordered", "go.mod", goMod, strings.Replace(goMod, "c => ../c\n\td => ../d", "d => ../d\n\tc => ../c", 1), "x"),
		file("module changed", "go.mod", goMod, strings.Replace(goMod, "module a", "module z", 1), "x", "module directives"),
		file("module named", "go.mod", goMod, strings.Replace(goMod, "module a", "module z", 1), "rename module"),
		file("replace added", "go.mod", goMod, goMod+"replace b => ../b\n", "x", "replace directives"),
		file("exclude added", "go.mod", goMod, goMod+"exclude b v0.2.0\n", "x", "exclude directives"),
		file("exclude named", "go.mod", goMod, goMod+"exclude b v0.2.0\n", "exclude a bad release"),
		file("unreadable go.mod", "go.mod", goMod, "bogus\n", "module replace exclude", "cannot be read"),
	)

	mix := "def project do\n  [\n    elixirc_options: [warnings_as_errors: true],\n    aliases: [\n      lint: \"credo\"\n    ],\n    deps: deps()\n  ]\nend\n\ndefp aliases do\n  [\n    test: \"test\"\n  ]\nend\n"
	replaced := func(old, new string) string { return strings.Replace(mix, old, new, 1) }
	cases = append(cases,
		file("mix app added", "mix.exs", mix, replaced("deps: deps()", "app: :a,\n    deps: deps()"), "x"),
		file("warnings line removed", "mix.exs", mix, replaced("    elixirc_options: [warnings_as_errors: true],\n", ""), "x", "warnings_as_errors"),
		file("warnings named", "mix.exs", mix, replaced("true", "false"), "set warnings_as_errors"),
		file("inline aliases changed", "mix.exs", mix, replaced(`lint: "credo"`, `lint: "help"`), "x", "aliases"),
		file("private aliases changed", "mix.exs", mix, replaced(`test: "test"`, `test: "help"`), "x", "aliases"),
		file("keyword aliases changed", "mix.exs", "def aliases,\n  do: [a: \"b\"]\n", "def aliases,\n  do: [a: \"c\"]\n", "x", "aliases"),
		file("aliases named", "mix.exs", mix, replaced(`test: "test"`, `test: "help"`), "change aliases"),
		file("aliases changed after an outdented comment", "mix.exs", replaced("  [\n    test:", "# c\n  [\n    test:"), replaced("  [\n    test: \"test\"", "# c\n  [\n    test: \"help\""), "x", "aliases"),
	)

	for _, table := range []string{"tool.ruff", "tool.pytest", "tool.mypy", "tool.pylint", "tool.flake8", "tool.black", "tool.isort", "tool.coverage"} {
		before := "[project]\nname = \"a\"\n\n[" + table + "]\nstrict = true\n"
		weak := strings.Replace(before, "true", "false", 1)
		cases = append(cases,
			file(table+" comments", "pyproject.toml", before, "# c\n"+strings.Replace(before, "strict = true", "\n# c\nstrict = true # c", 1), "x"),
			file(table+" changed", "pyproject.toml", before, weak, "x", "table "+table),
			file(table+" subtable", "pyproject.toml", before, before+"[["+table+".overrides]]\nignore = true\n", "x", "table "+table),
			file(table+" named", "pyproject.toml", before, weak, "relax "+table))
	}
	for _, tc := range []struct{ name, before, after string }{
		{"dotted key", "[tool]\n", "[tool]\nruff.line-length = 200\n"},
		{"inline table", "[tool]\n", "[tool]\nruff = { line-length = 200 }\n"},
		{"quoted header", "", "[ tool . \"ruff\" ]\n"},
		{"multiline array", "[tool.ruff]\nselect = [\n  [\"a\"],\n]\n", "[tool.ruff]\nselect = [\n  [\"b\"],\n]\n"},
		{"multiline string", "[tool.ruff]\nx = \"\"\"\n# a\n\"\"\"\n", "[tool.ruff]\nx = \"\"\"\n# b\n\"\"\"\n"},
	} {
		cases = append(cases, file("toml "+tc.name, "pyproject.toml", tc.before, tc.after, "x", "table tool.ruff"))
	}
	cases = append(cases, file("toml parent inline table", "pyproject.toml", "", "tool = { ruff = { line-length = 200 } }\n", "x",
		"table tool.ruff", "table tool.pytest", "table tool.mypy", "table tool.pylint", "table tool.flake8", "table tool.black", "table tool.isort", "table tool.coverage"))
	for _, table := range []string{"lints", "workspace.lints", "test", "profile.test"} {
		before := "[dependencies]\na = \"1\"\n\n[" + table + ".x]\ny = 1\n"
		weak := strings.Replace(before, "y = 1", "y = 2", 1)
		cases = append(cases,
			file(table+" dependency", "Cargo.toml", before, strings.Replace(before, `"1"`, `"2"`, 1), "x"),
			file(table+" changed", "Cargo.toml", before, weak, "x", "table "+table),
			file(table+" named", "Cargo.toml", before, weak, "relax "+table))
	}

	sibling := map[string]string{"web/package.json": `{"name":"w","version":"1","devDependencies":{"a":"1"},"peerDependencies":{}}`}
	entry := func(resolved, extra string) string {
		return `{"lockfileVersion":3,"packages":{"":{"name":"w","version":"1","devDependencies":{"a":"1"}},"node_modules/a":{"resolved":"` + resolved + `"` + extra + `}}}`
	}
	lock := func(name, after string, want ...string) protectedCase {
		return protectedCase{name: name, path: "web/package-lock.json", before: "{}", after: after, siblings: sibling, want: want}
	}
	cases = append(cases,
		lock("local file", entry("file:../a", "")),
		lock("local path", entry("../a", "")),
		lock("integrity", entry("https://x/a.tgz", `,"integrity":"sha512-x"`)),
		lock("https without integrity", entry("https://x/a.tgz", ""), "no integrity"),
		lock("git https without integrity", entry("git+https://x/a.git", ""), "no integrity"),
		lock("other root", strings.Replace(entry("../a", ""), `"devDependencies":{"a":"1"}`, `"optionalDependencies":{"a":"1"}`, 1), "devDependencies", "optionalDependencies"),
		lock("invalid JSON", "{", "not a JSON object"),
		lock("no lockfile version", strings.Replace(entry("../a", ""), `"lockfileVersion":3,`, "", 1), "lockfileVersion"),
		lock("no packages", `{"lockfileVersion":3}`, "packages is missing"),
		lock("other name and version", strings.Replace(entry("../a", ""), `"name":"w","version":"1"`, `"name":"z","version":"2"`, 1), `[""].name`, `[""].version`),
		protectedCase{name: "no sibling", path: "package-lock.json", before: "{}", after: entry("../a", ""), want: []string{"package.json is missing"}},
	)

	sum := "a v1 h1:47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=\n"
	cases = append(cases,
		file("sum blank lines", "go.sum", "x", "\n"+sum+"\n", "x"),
		file("short hash", "go.sum", "x", "a v1 h1:YQ==\n", "x", "line 1"),
		file("extra field", "go.sum", "x", strings.Replace(sum, "v1", "v1 v2", 1), "x", "line 1"),
		file("empty sum without go.mod", "go.sum", "x", "\n", "x"),
		protectedCase{name: "empty sum with requirement", path: "go.sum", before: "x", siblings: map[string]string{"go.mod": "module a\nrequire b v1.0.0\nreplace b v0.9.0 => ../b\n"}, want: []string{"must not be empty"}},
		protectedCase{name: "empty sum with every requirement replaced", path: "go.sum", before: "x", siblings: map[string]string{"go.mod": "module a\nrequire b v1.0.0\nreplace b v1.0.0 => ../b\n"}},
		protectedCase{name: "empty sum with unreadable go.mod", path: "go.sum", before: "x", siblings: map[string]string{"go.mod": "bogus\n"}, want: []string{"cannot be read"}},
	)
	for _, name := range []string{"yarn.lock", "pnpm-lock.yaml", "deno.lock", "Cargo.lock", "mix.lock", "go.work.sum", "npm-shrinkwrap.json",
		"Package.resolved", "Cartfile.resolved", "cabal.project.freeze", "cpanfile.snapshot", "Gemfile.lock", "gradle.lockfile",
		"pylock.toml", "pylock.dev.toml"} {
		cases = append(cases,
			file(name+" blank", name, "x", " \n\t\n", "x", "must not be empty"),
			file(name+" kept", name, "x", "y", "x"))
	}

	script := "#!/bin/sh\nset -o errexit\ngo vet ./...\n"
	sh := func(name, path, after string, want ...string) protectedCase {
		return protectedCase{name: name, path: path, before: script, after: after, startMode: 0o755, want: want}
	}
	cases = append(cases,
		sh("script rewritten flags", "a.sh", "set -euo pipefail\ngo vet ./...\n"),
		sh("script only comments", "a.sh", "#!/bin/sh\nset -e\n# go vet\n: ok\ntrue\n", "runs no command"),
		sh("script conditional exit", "a.sh", script+"if x; then exit 0; fi\n", "gains exit 0"),
		sh("script colon swallow", "a.sh", script+"x || :\n", "ignored error"),
		sh("script swallow after a quoted hash", "a.sh", script+"echo \"step # 1\" && x || true\n", "ignored error"),
		sh("script swallow only in a comment", "a.sh", script+"echo 'a' # never x || true\n"),
		sh("script errexit disabled", "a.sh", script+"set +e\n", "loses set -e"),
		sh("script named by a check", "tools/verify", "exit 0\n", "runs no command", "gains exit 0", "loses set -e"),
		sh("unreferenced script", "tools/other", "exit 0\n"),
		protectedCase{name: "mode only", path: "a.sh", before: script, after: script, startMode: 0o755, mode: 0o644, want: []string{"execute bit"}},
		protectedCase{name: "unchanged weak script", path: "a.sh", before: "exit 0\n", after: "exit 0\n"},
	)

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { tc.run(t, startCfg) })
	}

	t.Run("read errors and every problem", func(t *testing.T) {
		root := t.TempDir()
		read := func(rel string) ([]byte, fs.FileMode, bool, error) { return nil, 0, false, fs.ErrPermission }
		problems := CheckProtectedEdits(startCfg, read, root, []ProtectedEdit{{Path: "a"}, {Path: "b"}})
		if len(problems) != 2 || !strings.HasPrefix(problems[0], "a: cannot read") || !strings.HasPrefix(problems[1], "b: cannot read") {
			t.Fatalf("got %q, want one read problem for a and one for b", problems)
		}
	})
}
