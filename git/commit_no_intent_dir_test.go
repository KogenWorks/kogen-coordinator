package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommitUsesCallerIntentAndIgnoresIntentFile(t *testing.T) {
	cases := []struct {
		name        string
		fileIntent  string
		specIntent  string
		wantMessage string
	}{
		{
			name:        "emits closes trailer from caller intent",
			fileIntent:  "# T\n\n## Request\n\nCloses: org/disk#9\n\nDisk\n",
			specIntent:  "# T\n\n## Request\n\nCloses: org/caller#42\n\nCaller\n",
			wantMessage: "Add the app\n\nCloses org/caller#42\n\nKogen-Intent: add-app\n\n",
		},
		{
			name:        "ignores closes trailer in intent.md on disk and in tree",
			fileIntent:  "# T\n\n## Request\n\nCloses: org/disk#9\n\nDisk\n",
			specIntent:  "",
			wantMessage: "Add the app\n\nKogen-Intent: add-app\n\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			start := f.Head()
			f.write(t, "app.txt", "verified edit\n")
			f.write(t, ".kogen/intents/add-app/intent.md", tc.fileIntent)
			spec := CommitSpec{
				Tree:        must(f.Tree(start, nil)),
				Start:       start,
				Title:       "Add the app",
				Slug:        "add-app",
				Intent:      tc.specIntent,
				MessageFile: filepath.Join(t.TempDir(), "commit-message.txt"),
			}
			s, _ := f.session()
			if _, err := f.Commit(s, spec); err != nil {
				t.Fatal(err)
			}
			if got := f.log(t, "%B"); got != tc.wantMessage {
				t.Errorf("got %q, want %q", got, tc.wantMessage)
			}
		})
	}
}

func TestCheckCommitMsgIgnoresIntentFileOnDisk(t *testing.T) {
	f := newFixture(t)
	f.write(t, ".kogen/intents/slug/intent.md", "# T\n\n## Request\n\nCloses: org/disk#9\n\nDisk\n")
	seen := filepath.Join(t.TempDir(), "message")
	f.hook(t, "commit-msg", "cp \"$1\" '"+seen+"'\nexit 0\n")
	s, _ := f.session()
	if err := f.CheckCommitMsg(s, "A title", "slug"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := string(must(os.ReadFile(seen)))
	want := "A title\n\nKogen-Intent: slug\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCommitPathsExcludesIntentsDir(t *testing.T) {
	f := newFixture(t)
	f.write(t, ".kogen/project.yaml", "version: 1\n")
	f.write(t, ".kogen/intents/my-slug/intent.md", "# Intent\n")
	f.write(t, ".kogen/intents/my-slug/acceptance.feature", "Feature: Demo\n")
	s, _ := f.session()
	if _, err := f.CommitPaths(s, "Set up Kogen", []string{".kogen"}, true); err != nil {
		t.Fatal(err)
	}
	files := f.git(t, "show", "--name-only", "--format=", "HEAD")
	if got := strings.TrimSpace(files); got != ".kogen/project.yaml" {
		t.Errorf("committed files got %q, want %q", got, ".kogen/project.yaml")
	}
	staged := f.git(t, "diff", "--cached", "--name-only")
	if staged != "" {
		t.Errorf("staged files got %q, want empty", staged)
	}
}
