# Close the issue a build fixes

Slug: close-the-issue-a-build-fixes
Model: not applicable — the request is the whole contract
Acceptance:

## Feasibility

- none

## Source comparison

- addressed: the request below is the whole contract, quoted unchanged.

## Request

### close-the-issue-a-build-fixes

### Problem
A Build's commit names only its Intent. Work that Kogen Studio queues from a GitHub issue lands and leaves the issue open, because GitHub closes an issue from a commit only when the message names it. Studio writes `Closes: owner/repo#N` as line 1 of such a request, and the request is quoted under `## Request` in the Intent.

### Need
- When the first non-empty line under the Intent's `## Request` heading is exactly `Closes: ` followed by owner/repo#N (N a positive integer), `(*git.Repo).Commit` and `(*git.Repo).CheckCommitMsg` use the message: title, empty line, `Closes owner/repo#N`, empty line, the `Kogen-Intent` trailer.
- `Commit` reads the Intent from the tree it commits; `CheckCommitMsg` reads it from the repository's working folder.
- Any other Intent, a `Closes:` line anywhere else, a bare #N, or no Intent file gives the message of today, byte for byte.
- The exported signatures stay, so kogen-build needs no change.
- The `Kogen-Intent` line stays the only trailer.
- Unchanged: signing, hooks and the checks of the landed commit. The unit tests and `sh spec/check.sh` stay green.

### Acceptance
Fails on main (the message has no `Closes` line) and passes after, run from the repository root.

```sh
d=$(mktemp -d ./acc.XXXXXX) && cat > "$d/main.go" <<'GO'
package main

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/KogenAI/kogen-coordinator/git"
	"github.com/KogenAI/kogen-loop/sys"
)

func main() {
	os.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	dir := os.Args[1]
	run := func(a ...string) string {
		out, err := exec.Command("git", append([]string{"-C", dir}, a...)...).Output()
		if err != nil {
			panic(a)
		}
		return string(out)
	}
	run("init", "-q")
	run("config", "user.name", "t")
	run("config", "user.email", "t@example.invalid")
	run("config", "commit.gpgsign", "false")
	run("commit", "-q", "--allow-empty", "-m", "start")
	r, err := git.Open(dir, os.Environ())
	if err != nil {
		panic(err)
	}
	folder := dir + "/.kog" + "en/intents/s"
	os.MkdirAll(folder, 0o755)
	for _, request := range []string{"Closes: o/r#5\n\nFix it", "Fix it\n\nCloses: o/r#5"} {
		os.WriteFile(folder+"/intent.md", []byte("# T\n\nSlug: s\n\n## Request\n\n"+request+"\n"), 0o644)
		run("add", "-A")
		tree := run("write-tree")
		spec := git.CommitSpec{Tree: tree[:len(tree)-1], Start: r.Head(), Title: "T", Slug: "s", MessageFile: dir + ".msg"}
		if _, err := r.Commit(sys.NewWith(os.Environ(), dir), spec); err != nil {
			panic(err)
		}
		fmt.Printf("%q", run("log", "-1", "--format=%B"))
	}
}
GO
mkdir "$d/r" && out=$(go run "$d/main.go" "$PWD/$d/r"); rm -rf "$d"; [ "$out" = '"T\n\nCloses o/r#5\n\nKogen-Intent: s\n\n""T\n\nKogen-Intent: s\n\n"' ]
```
