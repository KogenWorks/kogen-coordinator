//go:build ignore

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/KogenAI/kogen-coordinator/git"
	"github.com/KogenAI/kogen-coordinator/silencing"
)

type request struct {
	Mode           string            `json:"mode"`
	Before         map[string]string `json:"before"`
	After          map[string]string `json:"after"`
	Exclude        []string          `json:"exclude"`
	PermissionText string            `json:"permission_text"`
}

type response struct {
	Comments    []silencing.Comment    `json:"comments"`
	Permissions []silencing.Permission `json:"permissions"`
	Mistakes    []silencing.Mistake    `json:"mistakes"`
}

func runGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %v: %v: %s", args, err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

func writeTree(dir string, files map[string]string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if e.Name() != ".git" {
			if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
				return "", err
			}
		}
	}
	for p, text := range files {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			return "", err
		}
	}
	if _, err := runGit(dir, "add", "-A", "-f", "."); err != nil {
		return "", err
	}
	return runGit(dir, "write-tree")
}

func main() {
	var req request
	if err := json.NewDecoder(os.Stdin).Decode(&req); err != nil {
		fmt.Fprintf(os.Stderr, "decode request: %v\n", err)
		os.Exit(1)
	}
	var resp response
	switch req.Mode {
	case "permissions":
		resp.Permissions, resp.Mistakes = silencing.Permissions(req.PermissionText)
	case "added-comments":
		dir, err := os.MkdirTemp("", "added-comments-*")
		if err != nil {
			fmt.Fprintf(os.Stderr, "mktemp: %v\n", err)
			os.Exit(1)
		}
		defer os.RemoveAll(dir)
		if _, err := runGit(dir, "init", "-q"); err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			os.Exit(1)
		}
		before, err := writeTree(dir, req.Before)
		if err != nil {
			fmt.Fprintf(os.Stderr, "write before tree: %v\n", err)
			os.Exit(1)
		}
		after, err := writeTree(dir, req.After)
		if err != nil {
			fmt.Fprintf(os.Stderr, "write after tree: %v\n", err)
			os.Exit(1)
		}
		var perms []silencing.Permission
		if req.PermissionText != "" {
			perms, _ = silencing.Permissions(req.PermissionText)
		}
		comments, err := silencing.AddedComments(git.New(dir, nil), before, after, silencing.Options{
			Exclude:     req.Exclude,
			Permissions: perms,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "AddedComments: %v\n", err)
			os.Exit(1)
		}
		resp.Comments = comments
	default:
		fmt.Fprintf(os.Stderr, "unknown mode %q\n", req.Mode)
		os.Exit(1)
	}
	if err := json.NewEncoder(os.Stdout).Encode(resp); err != nil {
		fmt.Fprintf(os.Stderr, "encode response: %v\n", err)
		os.Exit(1)
	}
}
