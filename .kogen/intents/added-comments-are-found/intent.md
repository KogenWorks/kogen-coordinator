# Find comment lines added between Git trees

Slug: added-comments-are-found
Model: not applicable — pure tree comparison and permission parsing with no state transitions
Acceptance:
- .kogen/intents/added-comments-are-found/acceptance.feature
- features/steps/added-comments-are-found__comments.js
- features/steps/added-comments-are-found__driver/main.go

Apply commit `c806df8c8e5412270af5bfba693c812f2e96a65f` from branch `lab/no-comments` into `silencing`: run `git fetch origin lab/no-comments` and apply `git diff --binary c806df8c8e5412270af5bfba693c812f2e96a65f^ c806df8c8e5412270af5bfba693c812f2e96a65f` without rewriting it. If the diff does not apply cleanly, apply the same diff with `git apply --3way`, resolve only the conflicting lines so that both main's change and this one are kept, and change nothing else.

The change adds comment-line comparison between two Git trees across every language `silencing` already lexes plus extensionless shell scripts. In Elixir, `@doc` and `@typedoc` strings count as comments while `@moduledoc` and `@doc false` do not. Moved, re-indented, and renamed comments are not counted as added. In a run of changed lines, a removed comment covers one added comment when both stand alone or both trail code and both are doc strings or both are not, requiring a shared word of at least three letters or digits when the run also changes code. Tool and compiler directives, lint silences, Go example output comments, cgo comments above `import "C"`, generated files, vendored folders, testdata, fixtures, spec and features folders, excluded paths, and Credo serial-test reasons in `_test.exs` files (a comment block directly above or trailing a `use` of a `...Case` module with `async: false`) are left out. A standalone Intent line `This change adds comments in <path>: <reason>.` permits comments in that exact file; a pattern is a mistake.

Existing `Find` and `Compare` behavior and `spec/` remain unchanged. The Build verifies `go test -count=1 -v ./silencing -run '^TestAddedComments$'`, `go test -count=1 -v ./silencing -run '^TestCommentPermission$'`, existing tests, and `sh spec/check.sh`.

## Decisions
- Apply proven commit c806df8c8e5412270af5bfba693c812f2e96a65f from branch lab/no-comments via git fetch origin lab/no-comments and git diff --binary c806df8c8e5412270af5bfba693c812f2e96a65f^ c806df8c8e5412270af5bfba693c812f2e96a65f, falling back to git apply --3way only on conflict to keep both main and this change, and write nothing else (decision: D1, round 1) (constraint: Do not rewrite the implementation or add unrequested files or behavior) (evidence: silencing/silencing.go; silencing/lex.go; silencing/permissions.go) (source: request)
- Extend package silencing to list added comment lines between two Git trees across all languages silencing lexes plus extensionless shell scripts, treating Elixir @doc and @typedoc strings as comments while leaving out @moduledoc, @doc false, moved/re-indented/renamed comments, in-hunk edits matching standalone/trailing and doc/non-doc (plus a shared 3+-character letter/digit word when code also changed), directives, lint silences, Go example output comments, cgo comments above import C, generated files, vendored/testdata/fixtures/spec/features folders, excluded paths, and Credo serial-test reasons in _test.exs files above or trailing use ...Case with async: false (decision: D2, round 1) (constraint: Keep Find and Compare behavior unchanged) (evidence: silencing/silencing.go; silencing/lex.go; silencing/compare.go) (source: request)
- Accept standalone Intent permission lines of the form "This change adds comments in <path>: <reason>." for an exact repository file path and reject patterns as mistakes, consistent with existing silencing.Permissions rules (decision: D3, round 1) (evidence: silencing/permissions.go; silencing/silencing_test.go) (source: request)
- Keep spec/ unchanged and keep existing tests, contract/silencing_test.go, and sh spec/check.sh passing (decision: D4, round 1) (constraint: Do not modify any file under spec/) (evidence: contract/silencing_test.go; spec/README.md; spec/check.sh) (source: request)

## Proof size
`features/steps/added-comments-are-found__driver/main.go` is required because `kogen-coordinator` is a Go library with no CLI entry point for `silencing.AddedComments` or `silencing.Permissions`; the small driver invokes those exported Go functions on temporary Git trees so Cucumber scenarios can observe their behavior directly.

## Source comparison
- Addressed: applying commit `c806df8c8e5412270af5bfba693c812f2e96a65f` from `lab/no-comments` via `git fetch origin lab/no-comments` and `git diff --binary c806df8c8e5412270af5bfba693c812f2e96a65f^ c806df8c8e5412270af5bfba693c812f2e96a65f` (or `git apply --3way` on conflict); added-comment detection across lexed languages and extensionless shell scripts; Elixir `@doc`/`@typedoc` vs `@moduledoc`/`@doc false`; moved, re-indented, renamed, and hunk-edit matching; excluded directives, silences, Go example output, cgo comments, folders, excluded paths, and `_test.exs` `use` `...Case` `async: false` reasons; standalone comment-permission lines and pattern-mistake rejection; unchanged `Find`, `Compare`, and `spec/`; and verification commands `go test -count=1 -v ./silencing -run '^TestAddedComments$'`, `go test -count=1 -v ./silencing -run '^TestCommentPermission$'`, existing tests, and `sh spec/check.sh`.
- Omitted: none; documented unproven boundaries (reworded comments beside changed code without a shared 3-character word, Python docstrings, HTML/HEEx/Astro/CSS comments, and non-`async: false` lint-required comments) remain outside scope as stated in the request.
- Conflicting or superseded: none.

## Tests
- Added comment detection across languages, moved/edited/hunk rules, exclusions, Elixir doc attributes, serial `_test.exs` reasons, and file permissions: `TestAddedComments` in `silencing/comments_test.go` (integration)
- Comment permission line parsing and pattern-mistake rejection: `TestCommentPermission` in `silencing/comments_test.go` (unit)
- Existing `Find`, `Compare`, `Permissions`, and exported `silencing` contract behavior remain unchanged: `TestFind`, `TestCompareRises`, `TestCompareConfigs`, `TestPermissions` in `silencing/silencing_test.go` and `TestSilencingAPI` in `contract/silencing_test.go` (existing)
- Living spec stays unchanged and passes: `sh spec/check.sh` (existing)

## Feasibility
- none
