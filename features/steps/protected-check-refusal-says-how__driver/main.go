package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/KogenAI/kogen-coordinator/project"
)

type request struct {
	Mode   string `json:"mode"`
	Before string `json:"before"`
	After  string `json:"after"`
	Reason string `json:"reason"`
}

type validateResponse struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

type checkResponse struct {
	Problems []string `json:"problems"`
}

func main() {
	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		fatalf("read stdin: %v", err)
	}
	var req request
	if err := json.Unmarshal(raw, &req); err != nil {
		fatalf("decode request: %v", err)
	}
	switch req.Mode {
	case "validate":
		runValidate(req)
	case "check":
		runCheck(req)
	default:
		fatalf("unknown mode %q", req.Mode)
	}
}

func runValidate(req request) {
	root, err := os.MkdirTemp("", "kogen-refusal-validate-")
	if err != nil {
		fatalf("mkdtemp: %v", err)
	}
	defer os.RemoveAll(root)

	writeRel(root, project.ConfigPath, req.Before)
	writeRel(root, project.FeaturePath("sample"), "Feature: Sample\n")
	writeRel(root, "features/steps/sample.js", "// sample\n")
	intentText := fmt.Sprintf("# Sample\n\nSlug: sample\nAcceptance:\n- %s\n- features/steps/sample.js\n\nThis change edits protected file %s: %s.\n",
		project.FeaturePath("sample"), project.ConfigPath, req.Reason)
	writeRel(root, project.IntentMDPath("sample"), intentText)

	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "Test"},
		{"add", "."},
		{"commit", "-q", "-m", "init"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			fatalf("git %v: %v: %s", args, err, out)
		}
	}

	cfg, err := project.LoadConfig(root)
	if err != nil {
		fatalf("LoadConfig: %v", err)
	}
	intent, err := project.LoadIntent(root, "sample")
	if err != nil {
		fatalf("LoadIntent: %v", err)
	}
	_, err = project.ValidateProtectedEdits(root, "sample", cfg, intent)
	resp := validateResponse{OK: err == nil}
	if err != nil {
		resp.Error = err.Error()
	}
	writeJSON(resp)
}

func runCheck(req request) {
	startCfg, err := project.ParseConfig(req.Before, project.ConfigPath)
	if err != nil {
		fatalf("ParseConfig before: %v", err)
	}
	root, err := os.MkdirTemp("", "kogen-refusal-check-")
	if err != nil {
		fatalf("mkdtemp: %v", err)
	}
	defer os.RemoveAll(root)

	writeRel(root, project.ConfigPath, req.After)
	readStart := func(rel string) ([]byte, fs.FileMode, bool, error) {
		if rel != project.ConfigPath {
			return nil, 0, false, nil
		}
		return []byte(req.Before), 0o644, true, nil
	}
	problems := project.CheckProtectedEdits(startCfg, readStart, root, []project.ProtectedEdit{
		{Path: project.ConfigPath, Reason: req.Reason},
	})
	if problems == nil {
		problems = []string{}
	}
	writeJSON(checkResponse{Problems: problems})
}

func writeRel(root, rel, content string) {
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		fatalf("write %s: %v", rel, err)
	}
}

func writeJSON(v any) {
	if err := json.NewEncoder(os.Stdout).Encode(v); err != nil {
		fatalf("encode json: %v", err)
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
