package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/KogenAI/kogen-coordinator/git"
	"github.com/KogenAI/kogen-loop/sys"
)

type output struct {
	Message   string `json:"message,omitempty"`
	Committed string `json:"committed,omitempty"`
	Staged    string `json:"staged"`
}

func testEnv() []string {
	return []string{
		"PATH=/usr/local/bin:/usr/bin:/bin",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=Fixture",
		"GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture",
		"GIT_COMMITTER_EMAIL=fixture@example.invalid",
	}
}

func runGit(dir string, args ...string) string {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = testEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		panic(fmt.Sprintf("git %v: %v\n%s", args, err, out))
	}
	return string(out)
}

func writeFile(dir, rel, content string) {
	full := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		panic(err)
	}
}

func newRepo(dir string) *git.Repo {
	runGit(dir, "init", "-q")
	writeFile(dir, "README.md", "readme\n")
	runGit(dir, "add", "README.md")
	runGit(dir, "commit", "-qm", "baseline")
	return git.New(dir, testEnv())
}

func main() {
	mode := os.Args[1]
	dir, err := os.MkdirTemp("", "kogen-stop-intent-dir-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)

	repo := newRepo(dir)
	session := sys.NewWith(testEnv(), dir)

	var out output
	switch mode {
	case "commit-disk-only":
		start := repo.Head()
		writeFile(dir, "app.txt", "edit\n")
		writeFile(dir, ".kogen/intents/add-app/intent.md", "# T\n\n## Request\n\nCloses: org/disk#9\n\nDisk\n")
		tree, err := repo.Tree(start, nil)
		if err != nil {
			panic(err)
		}
		if _, err := repo.Commit(session, git.CommitSpec{
			Tree:        tree,
			Start:       start,
			Title:       "Add the app",
			Slug:        "add-app",
			MessageFile: filepath.Join(dir, "commit-message.txt"),
		}); err != nil {
			panic(err)
		}
		out.Message = runGit(dir, "log", "-1", "--format=%B")
	case "check-msg-disk-only":
		writeFile(dir, ".kogen/intents/add-app/intent.md", "# T\n\n## Request\n\nCloses: org/disk#9\n\nDisk\n")
		seen := filepath.Join(dir, "seen-message.txt")
		hookPath := filepath.Join(dir, ".git", "hooks", "commit-msg")
		if err := os.WriteFile(hookPath, []byte("#!/bin/sh\ncp \"$1\" '"+seen+"'\nexit 0\n"), 0o755); err != nil {
			panic(err)
		}
		if err := repo.CheckCommitMsg(session, "Add the app", "add-app"); err != nil {
			panic(err)
		}
		data, err := os.ReadFile(seen)
		if err != nil {
			panic(err)
		}
		out.Message = string(data)
	case "commit-caller-intent":
		caller := os.Args[2]
		disk := os.Args[3]
		start := repo.Head()
		writeFile(dir, "app.txt", "edit\n")
		writeFile(dir, ".kogen/intents/add-app/intent.md", "# T\n\n## Request\n\nCloses: "+disk+"\n\nDisk\n")
		tree, err := repo.Tree(start, nil)
		if err != nil {
			panic(err)
		}
		if _, err := repo.Commit(session, git.CommitSpec{
			Tree:        tree,
			Start:       start,
			Title:       "Add the app",
			Slug:        "add-app",
			Intent:      "# T\n\n## Request\n\nCloses: " + caller + "\n\nCaller\n",
			MessageFile: filepath.Join(dir, "commit-message.txt"),
		}); err != nil {
			panic(err)
		}
		out.Message = runGit(dir, "log", "-1", "--format=%B")
	case "commit-paths":
		writeFile(dir, ".kogen/project.yaml", "version: 1\n")
		writeFile(dir, ".kogen/intents/add-app/intent.md", "# Intent\n")
		if _, err := repo.CommitPaths(session, "Set up Kogen", []string{".kogen"}, true); err != nil {
			panic(err)
		}
		out.Committed = strings.TrimSpace(runGit(dir, "show", "--name-only", "--format=", "HEAD"))
		out.Staged = strings.TrimSpace(runGit(dir, "diff", "--cached", "--name-only"))
	default:
		panic("unknown mode: " + mode)
	}

	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		panic(err)
	}
}
