package project

import (
	"slices"
	"testing"
)

func TestProtectedAndBaselineDoNotListRunFiles(t *testing.T) {
	for _, tc := range []struct {
		name    string
		ignored bool
	}{{"visible", false}, {"ignored", true}} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			git(t, root, "init", "-q")
			writeFile(t, root, ".kogen/runs/old/log", "old\n")
			git(t, root, "add", ".")
			if tc.ignored {
				writeFile(t, root, ".git/info/exclude", ".kogen/runs/\n")
			}
			writeFile(t, root, ".kogen/runs/new/log", "new\n")
			writeFile(t, root, ".kogen/runs-notes.txt", "kept\n")
			writeFile(t, root, "nested/.kogen/runs/log", "kept\n")
			cfg := &Config{Protect: []string{".kogen/", "nested/"}}
			protected, err := Protected(root, cfg)
			if err != nil {
				t.Fatal(err)
			}
			if want := []string{".kogen/runs-notes.txt", "nested/.kogen/runs/log"}; !slices.Equal(protected, want) {
				t.Errorf("Protected: got %v, want %v", protected, want)
			}
			baseline, err := Baseline(root, "demo", cfg)
			if err != nil {
				t.Fatal(err)
			}
			if want := []string{ConfigPath, ".kogen/runs-notes.txt", "nested/.kogen/runs/log"}; !slices.Equal(baseline, want) {
				t.Errorf("Baseline: got %v, want %v", baseline, want)
			}
		})
	}
}
