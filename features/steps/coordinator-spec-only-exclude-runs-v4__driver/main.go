package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/KogenAI/kogen-coordinator/git"
	"github.com/KogenAI/kogen-coordinator/project"
	"github.com/KogenAI/kogen-loop/sys"
)

type fixture struct {
	root, scratch string
	env           []string
	repo          *git.Repo
}

func main() {
	out, err := observe(os.Args[1], len(os.Args) > 2 && os.Args[2] == "ignored")
	if err != nil {
		out = map[string]any{"error": err.Error()}
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func observe(name string, ignored bool) (map[string]any, error) {
	scratch, err := os.MkdirTemp("", "exclude-runs-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(scratch)
	f := &fixture{root: filepath.Join(scratch, "repo"), scratch: scratch}
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") {
			f.env = append(f.env, kv)
		}
	}
	f.env = append(f.env, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0")
	f.repo = git.New(f.root, f.env)
	hooks := filepath.Join(scratch, "hooks")
	for _, dir := range []string{f.root, hooks} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			return nil, err
		}
	}
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.name", "Fixture"},
		{"config", "user.email", "fixture@example.invalid"},
		{"config", "core.hooksPath", hooks},
		{"config", "commit.gpgsign", "false"},
	} {
		if _, err := f.git(args...); err != nil {
			return nil, err
		}
	}
	files := map[string]string{"app.txt": "before\n"}
	if name == "tracked" || name == "paths" || name == "mutations" || name == "baseline" {
		files[".kogen/runs/old/log.txt"] = "before\n"
	}
	if err := f.write(files); err != nil {
		return nil, err
	}
	if _, err := f.git("add", "-f", "-A"); err != nil {
		return nil, err
	}
	if _, err := f.git("commit", "-qm", "start"); err != nil {
		return nil, err
	}
	if ignored {
		if err := f.write(map[string]string{".git/info/exclude": ".kogen/runs/\n"}); err != nil {
			return nil, err
		}
	}
	switch name {
	case "candidate":
		return f.candidate()
	case "tracked":
		return f.tracked()
	case "paths":
		return f.paths()
	case "baseline":
		return f.baseline()
	case "mutations":
		return f.mutations()
	}
	return nil, fmt.Errorf("unknown observation %q", name)
}

func (f *fixture) git(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = f.root, f.env
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, stderr.String())
	}
	return string(out), nil
}

func (f *fixture) lines(args ...string) ([]string, error) {
	out, err := f.git(args...)
	return strings.FieldsFunc(out, func(r rune) bool { return r == '\n' }), err
}

func (f *fixture) write(files map[string]string) error {
	return writeFiles(f.root, files)
}

func writeFiles(root string, files map[string]string) error {
	for rel, content := range files {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func (f *fixture) session() *sys.Session {
	s := sys.NewWith(f.env, f.root)
	s.Stderr = io.Discard
	return s
}

func (f *fixture) candidate() (map[string]any, error) {
	start := f.repo.Head()
	if err := f.write(map[string]string{
		"app.txt":                "after\n",
		".kogen/runs/one/log":    "run\n",
		".kogen/runs-notes.txt":  "kept\n",
		"nested/.kogen/runs/log": "kept\n",
	}); err != nil {
		return nil, err
	}
	tree, err := f.repo.Tree(start, nil)
	if err != nil {
		return nil, err
	}
	changed, err := f.repo.Changed(start, tree)
	if err != nil {
		return nil, err
	}
	head, err := f.repo.Commit(f.session(), git.CommitSpec{Tree: tree, Start: start, Title: "Change the app", Slug: "demo",
		MessageFile: filepath.Join(f.scratch, "message.txt")})
	if err != nil {
		return nil, err
	}
	committed, err := f.lines("show", "--name-only", "--format=", head)
	if err != nil {
		return nil, err
	}
	return map[string]any{"changed": changed, "committed": committed}, nil
}

func (f *fixture) tracked() (map[string]any, error) {
	start := f.repo.Head()
	if err := f.write(map[string]string{
		"app.txt":                 "after\n",
		".kogen/runs/old/log.txt": "after\n",
		".kogen/runs/new/log.txt": "new\n",
	}); err != nil {
		return nil, err
	}
	tree, err := f.repo.Tree(start, nil)
	if err != nil {
		return nil, err
	}
	changed, err := f.repo.Changed(start, tree)
	if err != nil {
		return nil, err
	}
	old, err := f.git("show", tree+":.kogen/runs/old/log.txt")
	if err != nil {
		return nil, err
	}
	return map[string]any{"changed": changed, "old": old}, nil
}

func (f *fixture) paths() (map[string]any, error) {
	if err := f.write(map[string]string{
		".kogen/project.yaml":     "version: 1\n",
		".kogen/runs/one/log":     "run\n",
		".kogen/runs/old/log.txt": "after\n",
	}); err != nil {
		return nil, err
	}
	if _, err := f.repo.CommitPaths(f.session(), "Set up Kogen", []string{".kogen"}, true); err != nil {
		return nil, err
	}
	committed, err := f.lines("show", "--name-only", "--format=", "HEAD")
	if err != nil {
		return nil, err
	}
	return map[string]any{"committed": committed}, nil
}

func (f *fixture) baseline() (map[string]any, error) {
	if err := f.write(map[string]string{
		".kogen/intents/demo/intent.md": "# Demo\n",
		".kogen/project.yaml":           "version: 1\n",
		".kogen/runs/new/log.txt":       "new\n",
		".kogen/runs-notes.txt":         "kept\n",
	}); err != nil {
		return nil, err
	}
	cfg := &project.Config{Protect: []string{".kogen/"}}
	protected, err := project.Protected(f.root, cfg)
	if err != nil {
		return nil, err
	}
	baseline, err := project.Baseline(f.root, "demo", cfg)
	if err != nil {
		return nil, err
	}
	return map[string]any{"protected": protected, "baseline": baseline}, nil
}

func (f *fixture) mutations() (map[string]any, error) {
	tree, err := f.repo.Resolve("HEAD^{tree}")
	if err != nil {
		return nil, err
	}
	copied, err := f.repo.Materialize(tree, filepath.Join(f.scratch, "verify"))
	if err != nil {
		return nil, err
	}
	if err := writeFiles(copied.Dir, map[string]string{
		".kogen/runs/old/log.txt": "after\n",
		".kogen/runs/new/log.txt": "new\n",
		".kogen/runs-notes.txt":   "added\n",
		"app.txt":                 "after\n",
	}); err != nil {
		return nil, err
	}
	mutations, err := copied.Mutations()
	if err != nil {
		return nil, err
	}
	slices.Sort(mutations)
	return map[string]any{"mutations": mutations}, nil
}
