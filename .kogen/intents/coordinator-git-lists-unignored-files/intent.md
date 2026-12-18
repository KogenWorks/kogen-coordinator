# Restore git.Repo.Unignored

Slug: coordinator-git-lists-unignored-files
Model: not applicable — stateless single Git ls-files query with no workflow state
Acceptance:
- .kogen/intents/coordinator-git-lists-unignored-files/acceptance.feature
- features/steps/coordinator-git-lists-unignored-files__unignored.js
- features/steps/coordinator-git-lists-unignored-files__driver/main.go

Restore `Unignored` on `git.Repo` in `git/git.go`:

```go
func (r *Repo) Unignored() ([]string, error) {
	out, err := r.ok(nil, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	return splitNUL(out), err
}
```

It returns the paths of the repository that Git does not ignore, tracked and untracked, relative to the repository root, fixing the setup component caller (`setup/init_checkout.go:95`, `unignored, err := repo.Unignored()`), which fails with `setup/init_checkout.go:95:25: repo.Unignored undefined (type *git.Repo has no field or method Unignored)` after commit `b9bb37f` removed the method.

Do not restore any other API removed in commit `b9bb37f`, do not add options or settings, and do not add comments to `Unignored`. Add integration test coverage for `Unignored` in `git/git_test.go` and keep all configured repository checks passing.

## Decisions
- Restore (*Repo).Unignored() ([]string, error) in git/git.go using git ls-files -z --cached --others --exclude-standard and splitNUL, returning tracked and non-ignored untracked paths relative to the repository root. (decision: D1, round 1) (constraint: No new options or settings) (constraint: No comments on Unignored) (constraint: Restore no other removed API) (evidence: git/git.go) (source: request)
- Preserve exact path bytes including spaces and newlines via NUL-delimited output, return no paths and no error in an empty repository, and return the Git error when Git fails. (decision: D2, round 1) (evidence: git/git.go) (source: request)
- Keep existing git package behavior and configured repository checks passing, adding integration coverage for Unignored in git/git_test.go. (decision: D3, round 1) (evidence: git/git.go; git/git_test.go; contract/git_repo_test.go) (source: request)

## Source comparison
- Addressed: Request Problem and Need (`git.Repo.Unignored() ([]string, error)` via `r.ok(nil, "ls-files", "-z", "--cached", "--others", "--exclude-standard")` and `splitNUL(out)` in `git/git.go`, matching what commit `b9bb37f` removed and unblocking `setup/init_checkout.go:95`) map to D1 and `acceptance.feature`.
- Addressed: Request exclusions (no other removed API restored, no new options or settings, no comments) map to D1 constraints and scope prose.
- Addressed: Request Acceptance 1-4 (tracked and untracked vs `.gitignore`, space and newline path preservation, empty repository, Git failure error) map to D2 and the four scenarios in `acceptance.feature`.
- Addressed: Request Acceptance 5 (repository's configured checks pass) maps to D3 and the configured `format`, `compile`, `vet` and `go-test` checks.
- Omitted: none. Conflicting: none. Superseded: none.

## Tests
- Tracked and non-ignored untracked files are returned while ignored files are excluded: add Unignored integration test in git/git_test.go covering tracked, untracked and ignored files (integration)
- Paths containing spaces or newlines are preserved as single unchanged entries: cover space- and newline-containing paths in the git/git_test.go Unignored integration test (integration)
- An empty repository yields no paths and no error: test Unignored on an empty initialized repository in git/git_test.go (integration)
- A failing Git invocation returns the error: test Unignored outside a Git repository in git/git_test.go (integration)
- Existing git package behavior and configured checks remain green: existing git and contract test suites and configured checks (existing)

## Proof size
`git.Repo.Unignored` is an exported Go method in a library package with no CLI entry point or existing step that calls it, so acceptance uses a minimal Go driver (`features/steps/coordinator-git-lists-unignored-files__driver/main.go`) invoked by a single Cucumber step file across four focused scenarios.

## Feasibility
- none
