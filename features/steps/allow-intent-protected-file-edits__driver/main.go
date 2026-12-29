//go:build ignore

package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	p "github.com/KogenAI/kogen-coordinator/project"
)

func check(e error) {
	if e != nil {
		panic(e)
	}
}

func must[T any](v T, e error) T {
	check(e)
	return v
}

func write(root, rel, data string, mode fs.FileMode) {
	full := filepath.Join(root, rel)
	check(os.MkdirAll(filepath.Dir(full), 0o755))
	check(os.WriteFile(full, []byte(data), mode))
	check(os.Chmod(full, mode))
}

func swap(text, old, new string) string {
	if !strings.Contains(text, old) {
		panic("fixture text missing: " + old)
	}
	return strings.Replace(text, old, new, 1)
}

type edit struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

type mistake struct {
	Line int    `json:"line"`
	Text string `json:"text"`
}

func parse(text string) any {
	edits, mistakes := p.ProtectedEdits(text)
	out := struct {
		Edits    []edit    `json:"edits"`
		Mistakes []mistake `json:"mistakes"`
	}{[]edit{}, []mistake{}}
	for _, e := range edits {
		out.Edits = append(out.Edits, edit{e.Path, e.Reason})
	}
	for _, m := range mistakes {
		out.Mistakes = append(out.Mistakes, mistake{m.Line, m.Text})
	}
	return out
}

type declaration struct {
	Path  string `json:"path"`
	Extra string `json:"extra"`
}

type validation struct {
	Accepted bool     `json:"accepted"`
	Paths    []string `json:"paths"`
}

const validateConfig = `version: 1
commands:
  checks:
    - name: test
      run: 'go test ./...'
  acceptance:
    run: 'run $KOGEN_ACCEPTANCE_FEATURES $KOGEN_ACCEPTANCE_REPORT'
    steps_dir: features/steps
protect:
  - 'guard/**'
`

func intentText(slug, step, body string) string {
	return "# Change guarded files\n\nSlug: " + slug + "\nModel: not applicable - static\nAcceptance:\n- .kogen/intents/" + slug + "/acceptance.feature\n- " + step + "\n\n" + body + "\n"
}

func validate(text string) any {
	var cases [][]declaration
	check(json.Unmarshal([]byte(text), &cases))
	root := must(os.MkdirTemp("", "protected-validate"))
	defer os.RemoveAll(root)
	write(root, p.ConfigPath, validateConfig, 0o644)
	write(root, p.IntentMDPath("older"), intentText("older", "features/steps/older.js", "Older work."), 0o644)
	write(root, p.FeaturePath("older"), "Feature: Older\n", 0o644)
	write(root, p.FeaturePath("mine"), "Feature: Mine\n", 0o644)
	write(root, "features/steps/older.js", "// older\n", 0o644)
	write(root, "features/steps/mine.js", "// mine\n", 0o644)
	write(root, "guard/a.txt", "a\n", 0o644)
	write(root, "guard/sub/b.txt", "b\n", 0o644)
	write(root, "src/main.go", "package main\n", 0o644)
	write(root, p.LocalModelsPath, p.ModelsTemplate(), 0o644)
	write(root, ".kogen/local/approvals/mine.json", "{}\n", 0o644)
	check(os.Symlink("a.txt", filepath.Join(root, "guard/link.txt")))
	git := exec.Command("git", "init", "-q")
	git.Dir = root
	check(git.Run())
	cfg := must(p.ParseConfig(validateConfig, p.ConfigPath))
	out := []validation{}
	for _, c := range cases {
		var body strings.Builder
		for _, d := range c {
			if d.Path != "" {
				body.WriteString("This change edits protected file " + d.Path + ": update it.\n")
			}
			if d.Extra != "" {
				body.WriteString(d.Extra + "\n")
			}
		}
		write(root, p.IntentMDPath("mine"), intentText("mine", "features/steps/mine.js", body.String()), 0o644)
		intent := must(p.LoadIntent(root, "mine"))
		edits, err := p.ValidateProtectedEdits(root, "mine", cfg, intent)
		result := validation{Accepted: err == nil, Paths: []string{}}
		for _, e := range edits {
			result.Paths = append(result.Paths, e.Path)
		}
		out = append(out, result)
	}
	return out
}

type file struct {
	data string
	mode fs.FileMode
}

type scene struct {
	start, candidate             map[string]file
	reason                       map[string]string
	symlink, hardlink, directory string
}

func newScene() *scene {
	return &scene{start: map[string]file{}, candidate: map[string]file{}, reason: map[string]string{}}
}

func (s *scene) change(path, before, after, reason string) *scene {
	s.start[path] = file{before, 0o644}
	s.candidate[path] = file{after, 0o644}
	s.reason[path] = reason
	return s
}

func (s *scene) sibling(path, data string) *scene {
	s.start[path] = file{data, 0o644}
	s.candidate[path] = file{data, 0o644}
	return s
}

const config = `version: 1
commands:
  setup:
    - 'yarn install --frozen-lockfile'
  fix:
    - 'gofmt -w .'
  checks:
    - name: lint
      run: 'mix credo --strict'
    - name: test
      run: 'go test ./...'
    - name: script
      run: 'sh scripts/check'
  acceptance:
    run: 'run $KOGEN_ACCEPTANCE_FEATURES $KOGEN_ACCEPTANCE_REPORT'
    steps_dir: features/steps
protect:
  - 'guard/**'
`

const lintCheck = "    - name: lint\n      run: 'mix credo --strict'\n"
const testRun = "'go test ./...'"
const setupList = "  setup:\n    - 'yarn install --frozen-lockfile'\n"
const fixList = "  fix:\n    - 'gofmt -w .'\n"
const acceptanceKey = "  acceptance:\n"

const packageJSON = `{"name":"app","version":"1.0.0","scripts":{"test":"jest","lint":"eslint ."},"jest":{"bail":true},"dependencies":{"left-pad":"1.3.0"}}
`

const goMod = `module example.com/app

go 1.25

require example.com/dep v1.0.0

exclude example.com/dep v0.9.0

replace example.com/other => ../other
`

const requireOnly = "module example.com/app\n\ngo 1.25\n\nrequire example.com/dep v1.1.0\n"

const mixExs = `defmodule App.MixProject do
  use Mix.Project

  def project do
    [
      app: :app,
      elixirc_options: [warnings_as_errors: true],
      aliases: aliases(),
      deps: deps()
    ]
  end

  defp aliases do
    [
      lint: [
        "format --check-formatted",
        "credo --strict"
      ]
    ]
  end

  defp deps do
    [
      {:jason, "~> 1.4"}
    ]
  end
end
`

const pyproject = `[project]
name = "app"
dependencies = ["requests>=2.0"]

[tool.ruff]
line-length = 88

[tool.pytest.ini_options]
addopts = "--strict-markers"
`

const cargo = `[package]
name = "app"
version = "0.1.0"

[dependencies]
serde = "1.0"

[lints.rust]
unsafe_code = "forbid"
`

const lockBefore = `{"name":"app","version":"1.0.0","lockfileVersion":3,"requires":true,"packages":{"":{"name":"app","version":"1.0.0","dependencies":{"left-pad":"1.2.0"}},"node_modules/left-pad":{"version":"1.2.0","resolved":"https://registry.npmjs.org/left-pad/-/left-pad-1.2.0.tgz","integrity":"sha512-AAAA"}}}
`

const lockAfter = `{"name":"app","version":"1.0.0","lockfileVersion":3,"requires":true,"packages":{"":{"name":"app","version":"1.0.0","dependencies":{"left-pad":"1.3.0"}},"node_modules/left-pad":{"version":"1.3.0","resolved":"https://registry.npmjs.org/left-pad/-/left-pad-1.3.0.tgz","integrity":"sha512-BBBB"},"node_modules/local":{"resolved":"packages/local","link":true}}}
`

const oldSum = "example.com/dep v1.0.0 h1:47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=\n"
const newSum = "example.com/dep v1.1.0 h1:47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=\nexample.com/dep v1.1.0/go.mod h1:47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=\n"

const script = "#!/bin/sh\nset -eu\ngo vet ./...\n"

func scenes() map[string]*scene {
	all := map[string]*scene{}
	add := func(name string, s *scene) {
		if _, ok := all[name]; ok {
			panic("duplicate case " + name)
		}
		all[name] = s
	}
	cfg := func(name, after, reason string) {
		add(name, newScene().change(p.ConfigPath, config, after, reason))
	}
	addCheck := func(name, run string) string {
		return swap(config, acceptanceKey, "    - name: "+name+"\n      run: '"+run+"'\n"+acceptanceKey)
	}
	cfg("unchanged configuration", config, "look at it")
	cfg("check added", addCheck("vet", "go vet ./..."), "add the vet check")
	cfg("check removed by name", swap(config, lintCheck, ""), "remove lint")
	cfg("check removed without a verb", swap(config, lintCheck, ""), "update lint")
	cfg("check removed without its name", swap(config, lintCheck, ""), "remove the old one")
	cfg("check replaced by name", swap(config, testRun, "'go test -race ./...'"), "replace test to detect races")
	cfg("check replaced without its name", swap(config, testRun, "'go test -race ./...'"), "detect races")
	cfg("check replaced by true", swap(config, testRun, "'true'"), "replace test")
	cfg("check swallows errors", swap(config, testRun, "'go test ./... || true'"), "replace test")
	cfg("check skips tests", swap(config, testRun, "'go test -skip Slow ./...'"), "replace test")
	cfg("check drops strict", swap(config, "'mix credo --strict'", "'mix credo'"), "replace lint")
	cfg("added check is a colon", addCheck("docs", ":"), "add the docs check")
	cfg("added check exits zero", addCheck("docs", "exit 0"), "add the docs check")
	before := strings.Index(config, "  checks:\n")
	after := strings.Index(config, acceptanceKey)
	cfg("no check left", config[:before]+"  checks: []\n"+config[after:], "remove lint, test and script")
	cfg("unparseable configuration", swap(config, "version: 1", "version: 2"), "change the version")
	cfg("report variable lost", swap(config, " $KOGEN_ACCEPTANCE_REPORT", ""), "replace the acceptance command")
	cfg("features variable lost", swap(config, " $KOGEN_ACCEPTANCE_FEATURES", ""), "replace the acceptance command")
	cfg("setup entry added", swap(config, setupList, setupList+"    - 'go mod download'\n"), "add a download")
	cfg("setup entry dropped unnamed", swap(config, setupList, "  setup: []\n"), "drop the install")
	cfg("setup entry removed by name", swap(config, setupList, "  setup: []\n"), "remove the setup step")
	cfg("setup drops frozen lockfile", swap(config, "'yarn install --frozen-lockfile'", "'yarn install'"), "update setup")
	cfg("setup becomes a no-op", swap(config, "'yarn install --frozen-lockfile'", "':'"), "update setup")
	cfg("fix entry dropped unnamed", swap(config, fixList, "  fix: []\n"), "stop formatting")
	cfg("fix entry removed by name", swap(config, fixList, "  fix: []\n"), "remove the fix step")
	cfg("fix swallows errors", swap(config, "'gofmt -w .'", "'gofmt -w . || true'"), "update fix")
	cfg("protect entry dropped unnamed", swap(config, "protect:\n  - 'guard/**'\n", "protect: []\n"), "tidy the file")
	cfg("protect entry removed by name", swap(config, "protect:\n  - 'guard/**'\n", "protect: []\n"), "drop the old protect entry")
	gone := newScene().change(p.ConfigPath, config, "", "delete the configuration")
	delete(gone.candidate, p.ConfigPath)
	add("configuration deleted", gone)

	const target = "guard/a.txt"
	edited := func() *scene {
		return newScene().change(target, "a\n", "b\n", "update it").sibling("guard/other.txt", "b\n")
	}
	add("regular file edited", edited())
	s := edited()
	s.symlink = target
	add("file becomes a symlink", s)
	s = edited()
	s.hardlink = target
	add("file becomes a hardlink", s)
	s = edited()
	s.directory = target
	add("file becomes a directory", s)
	s = newScene().change(target, "a\n", "", "delete it")
	delete(s.candidate, target)
	add("file deleted", s)
	s = newScene().change(target, "", "new\n", "create it")
	delete(s.start, target)
	add("file created", s)

	team := p.ModelsTemplate()
	add("team models edited", newScene().change(p.ModelsPath, team, swap(team, "effort: high", "effort: medium"), "lower the effort"))
	add("team models invalid", newScene().change(p.ModelsPath, team, "models:\n  plan: {}\n", "rework it"))
	for name, reason := range map[string]string{"team models deleted by reason": "remove the team lineup", "team models deleted without reason": "update the lineup"} {
		s = newScene().change(p.ModelsPath, team, "", reason)
		delete(s.candidate, p.ModelsPath)
		add(name, s)
	}

	pkg := func(name, after, reason string) {
		add(name, newScene().change("package.json", packageJSON, after, reason))
	}
	pkg("package dependency bumped", swap(packageJSON, `"left-pad":"1.3.0"`, `"left-pad":"1.4.0"`), "bump left-pad")
	pkg("package script changed unnamed", swap(packageJSON, `"test":"jest"`, `"test":"jest --passWithNoTests"`), "new runner")
	pkg("package script changed by name", swap(packageJSON, `"test":"jest"`, `"test":"vitest run"`), "update scripts for the new runner")
	pkg("package script becomes a no-op", swap(packageJSON, `"test":"jest"`, `"test":"true"`), "update scripts")
	pkg("package check key changed unnamed", swap(packageJSON, `"bail":true`, `"bail":false`), "relax it")
	pkg("package check key changed by name", swap(packageJSON, `"bail":true`, `"bail":false`), "relax jest bail")
	pkg("package manifest invalid", "{\n", "break it")

	mod := func(name, after, reason string) {
		add(name, newScene().change("go.mod", goMod, after, reason))
	}
	mod("go requirement bumped", swap(goMod, "require example.com/dep v1.0.0", "require example.com/dep v1.1.0"), "bump dep")
	mod("go module renamed unnamed", swap(goMod, "module example.com/app", "module example.com/renamed"), "rename it")
	mod("go replace dropped unnamed", swap(goMod, "replace example.com/other => ../other\n", ""), "tidy it")
	mod("go exclude dropped unnamed", swap(goMod, "exclude example.com/dep v0.9.0\n", ""), "tidy it")
	mod("go replace dropped by name", swap(goMod, "replace example.com/other => ../other\n", ""), "drop the replace line")

	mix := func(name, after, reason string) {
		add(name, newScene().change("mix.exs", mixExs, after, reason))
	}
	mix("mix dependency bumped", swap(mixExs, `"~> 1.4"`, `"~> 1.5"`), "bump jason")
	mix("mix warnings allowed unnamed", swap(mixExs, "warnings_as_errors: true", "warnings_as_errors: false"), "quiet it")
	mix("mix alias weakened unnamed", swap(mixExs, "        \"credo --strict\"\n", "        \"help\"\n"), "quiet it")
	mix("mix alias changed by name", swap(mixExs, "        \"credo --strict\"\n", "        \"credo --strict --all\"\n"), "update aliases")

	py := func(name, after, reason string) {
		add(name, newScene().change("pyproject.toml", pyproject, after, reason))
	}
	py("python dependency bumped", swap(pyproject, "requests>=2.0", "requests>=2.1"), "bump requests")
	py("python lint section changed unnamed", swap(pyproject, "line-length = 88", "line-length = 200"), "relax it")
	py("python test section removed unnamed", swap(pyproject, "\n[tool.pytest.ini_options]\naddopts = \"--strict-markers\"\n", ""), "tidy it")
	py("python lint section changed by name", swap(pyproject, "line-length = 88", "line-length = 100"), "widen tool.ruff")

	rs := func(name, after, reason string) {
		add(name, newScene().change("Cargo.toml", cargo, after, reason))
	}
	rs("cargo dependency bumped", swap(cargo, `serde = "1.0"`, `serde = "1.1"`), "bump serde")
	rs("cargo lint section weakened unnamed", swap(cargo, `"forbid"`, `"allow"`), "relax it")

	lock := func(name, after string) {
		add(name, newScene().change("package-lock.json", lockBefore, after, "bump left-pad").sibling("package.json", packageJSON))
	}
	lock("package lock regenerated", lockAfter)
	lock("package lock without integrity", swap(lockAfter, `,"integrity":"sha512-BBBB"`, ""))
	lock("package lock without version", swap(lockAfter, `"lockfileVersion":3,`, ""))
	lock("package lock without packages", `{"name":"app","version":"1.0.0","lockfileVersion":3}`+"\n")
	lock("package lock root differs from manifest", swap(lockAfter, `"dependencies":{"left-pad":"1.3.0"}`, `"dependencies":{"left-pad":"9.0.0"}`))
	lock("package lock invalid", "{\n")
	lock("package lock git entry without integrity", swap(lockAfter, `"node_modules/local":`, `"node_modules/tool":{"version":"1.0.0","resolved":"git+ssh://git@example.invalid/org/tool.git#0a1b2c"},"node_modules/local":`))
	s = newScene().change("package.json", swap(packageJSON, `"left-pad":"1.3.0"`, `"left-pad":"1.2.0"`), packageJSON, "bump left-pad")
	s.change("package-lock.json", lockBefore, lockAfter, "bump left-pad")
	s.change(target, "expects 1.2.0\n", "expects 1.3.0\n", "follow the bump")
	add("dependency bumped with its lock and test", s)

	gosum := func(name, mod, after string) {
		add(name, newScene().change("go.sum", oldSum, after, "bump dep").sibling("go.mod", mod))
	}
	gosum("go sums regenerated", requireOnly, newSum)
	gosum("go sum with two fields", requireOnly, "example.com/dep v1.1.0\n")
	gosum("go sum with another hash kind", requireOnly, swap(newSum, "h1:", "h9:"))
	gosum("go sum with bad base64", requireOnly, "example.com/dep v1.1.0 h1:!!!!\n")
	gosum("go sum emptied despite requirements", requireOnly, "")
	gosum("go sum emptied with every requirement replaced", requireOnly+"\nreplace example.com/dep => ../dep\n", "")

	add("yarn lock regenerated", newScene().change("yarn.lock", "left-pad@1.2.0\n", "left-pad@1.3.0\n", "bump left-pad"))
	add("yarn lock emptied", newScene().change("yarn.lock", "left-pad@1.2.0\n", "", "bump left-pad"))
	add("deno lock emptied", newScene().change("deno.lock", "{\"version\":\"4\"}\n", "", "bump left-pad"))

	sh := func(name, path, after string, mode fs.FileMode) {
		s := newScene().change(path, script, after, "update it")
		s.start[path] = file{script, 0o755}
		s.candidate[path] = file{after, mode}
		add(name, s)
	}
	sh("shell script extended", "scripts/ci.sh", script+"go test ./...\n", 0o755)
	sh("shell script loses its execute bit", "scripts/ci.sh", script+"go test ./...\n", 0o644)
	sh("shell script emptied to a no-op", "scripts/ci.sh", "#!/bin/sh\nset -eu\ntrue\n", 0o755)
	sh("shell script exits zero early", "scripts/ci.sh", swap(script, "set -eu\n", "set -eu\nexit 0\n"), 0o755)
	sh("shell script drops set -e", "scripts/ci.sh", swap(script, "set -eu\n", "set -u\n"), 0o755)
	sh("shell script swallows errors", "scripts/ci.sh", swap(script, "go vet ./...", "go vet ./... || true"), 0o755)
	sh("check-referenced script emptied to a no-op", "scripts/check", "#!/bin/sh\nexit 0\n", 0o755)
	weak := "#!/bin/sh\ngo vet ./... || true\nexit 0\n"
	add("untouched weak script", newScene().change("scripts/ci.sh", weak, weak, "leave it"))
	return all
}

func run(s *scene) string {
	root := must(os.MkdirTemp("", "protected-candidate"))
	defer os.RemoveAll(root)
	for path, f := range s.candidate {
		write(root, path, f.data, f.mode)
	}
	if s.symlink != "" {
		check(os.Remove(filepath.Join(root, s.symlink)))
		check(os.Symlink("other.txt", filepath.Join(root, s.symlink)))
	}
	if s.hardlink != "" {
		check(os.Remove(filepath.Join(root, s.hardlink)))
		check(os.Link(filepath.Join(root, "guard/other.txt"), filepath.Join(root, s.hardlink)))
	}
	if s.directory != "" {
		check(os.Remove(filepath.Join(root, s.directory)))
		check(os.Mkdir(filepath.Join(root, s.directory), 0o755))
	}
	var allowed []p.ProtectedEdit
	for path, reason := range s.reason {
		allowed = append(allowed, p.ProtectedEdit{Path: path, Reason: reason})
	}
	var read p.StartFileReader = func(rel string) ([]byte, fs.FileMode, bool, error) {
		f, ok := s.start[rel]
		if !ok {
			return nil, 0, false, nil
		}
		return []byte(f.data), f.mode, true, nil
	}
	startCfg := must(p.ParseConfig(config, p.ConfigPath))
	if problems := p.CheckProtectedEdits(startCfg, read, root, allowed); len(problems) > 0 {
		return "refuses"
	}
	return "accepts"
}

func integrity(text string) any {
	var names []string
	check(json.Unmarshal([]byte(text), &names))
	all := scenes()
	out := map[string]string{}
	for _, name := range names {
		s, ok := all[name]
		if !ok {
			panic("unknown case " + name)
		}
		out[name] = run(s)
	}
	return out
}

func approval() any {
	root := must(os.MkdirTemp("", "protected-approval"))
	defer os.RemoveAll(root)
	plain := p.Approval{Slug: "plain", SHA256: "abc", Approver: "A", ApprovedAt: "2026-01-02T03:04:05Z"}
	bound := plain
	bound.Slug = "bound"
	bound.AllowedProtected = []p.ProtectedEdit{{Path: "go.sum", Reason: "refresh the sums"}}
	out := struct {
		Plain string `json:"plain"`
		Bound string `json:"bound"`
		Read  []edit `json:"read"`
	}{Read: []edit{}}
	out.Plain = string(must(p.EncodeApproval(plain)))
	out.Bound = string(must(p.EncodeApproval(bound)))
	check(p.WriteApproval(root, bound))
	for _, e := range must(p.ReadApproval(root, "bound")).AllowedProtected {
		out.Read = append(out.Read, edit{e.Path, e.Reason})
	}
	return out
}

func main() {
	mode := os.Args[1]
	input := func() string { return string(must(os.ReadFile(os.Args[2]))) }
	var out any
	switch mode {
	case "parse":
		out = parse(input())
	case "validate":
		out = validate(input())
	case "integrity":
		out = integrity(input())
	case "approval":
		out = approval()
	default:
		panic("unknown mode " + mode)
	}
	check(json.NewEncoder(os.Stdout).Encode(out))
}
