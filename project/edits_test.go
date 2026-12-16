package project

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	kgit "github.com/KogenAI/kogen-coordinator/git"
)

// The interrupted Build of 4 Nov: model files remain in the tree after other edits are discarded.
func TestInterruptedBuildKeepsThePromotedModel(t *testing.T) {
	const slug = "complete-task"
	root := gitRepo(t)
	writeFile(t, root, "README.md", "readme\n")
	writeFile(t, root, "lib/task.js", "old\n")
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "baseline")
	writeFile(t, root, IntentMDPath(slug), "intent\n")
	writeFile(t, root, ModelPath(slug), "module m {}\n")

	repo := kgit.New(root, os.Environ())
	start, err := repo.Tree(repo.Head(), nil)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, ".kogen/models/"+slug+"/model.qnt", "module m {}\n")
	writeFile(t, root, ".kogen/models/"+slug+"/model.json", `{"path":".kogen/models/complete-task/model.qnt"}`)
	writeFile(t, root, "README.md", "edited\n")
	writeFile(t, root, "lib/task.js", "new\n")
	writeFile(t, root, "test/task.test.js", "test\n")
	tree, err := repo.Tree(start, nil)
	if err != nil {
		t.Fatal(err)
	}
	changed, err := repo.Changed(start, tree)
	if err != nil {
		t.Fatal(err)
	}
	wantChanged := []string{".kogen/models/complete-task/model.json", ".kogen/models/complete-task/model.qnt", "README.md", "lib/task.js", "test/task.test.js"}
	if !slices.Equal(changed, wantChanged) {
		t.Fatalf("Changed = %v, want %v", changed, wantChanged)
	}
	writeFile(t, root, "README.md", "readme\n")
	writeFile(t, root, "lib/task.js", "old\n")
	if err := os.Remove(filepath.Join(root, "test/task.test.js")); err != nil {
		t.Fatal(err)
	}
	second, err := repo.Tree(repo.Head(), nil)
	if err != nil {
		t.Fatal(err)
	}
	rest, err := repo.Changed(start, second)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{".kogen/models/complete-task/model.json", ".kogen/models/complete-task/model.qnt"}; !slices.Equal(rest, want) {
		t.Fatalf("model files missing from the second tree: %v", rest)
	}
	if _, err := os.ReadFile(filepath.Join(root, ".kogen/models", slug, "model.json")); err != nil {
		t.Fatal(err)
	}
}
