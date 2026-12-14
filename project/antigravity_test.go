package project

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAntigravityLineup(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".kogen"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"shape", "build", "review"} {
		for _, c := range []struct {
			options string
			valid   bool
		}{{"effort: high", true}, {"effort: ultra", false}, {"effort: high, provider: chatgpt", false}, {"effort: high, base_url: example", false}} {
			data := "models:\n  " + role + ": {executor: antigravity, model: gemini-4-neon, " + c.options + "}\n"
			if err := os.WriteFile(filepath.Join(root, ".kogen", "models.yaml"), []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, ".kogen", "project.yaml"), []byte("version: 1\ncommands:\n  checks: []\n"), 0600); err != nil {
				t.Fatal(err)
			}
			cfg, err := LoadConfig(root)
			if (err == nil) != c.valid {
				t.Fatalf("%s: %v", data, err)
			}
			if err == nil && cfg.Models[role].Executor != ExecutorAntigravity {
				t.Fatal(cfg.Models)
			}
		}
	}
}
