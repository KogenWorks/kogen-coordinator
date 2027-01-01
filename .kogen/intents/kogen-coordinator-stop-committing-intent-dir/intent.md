# Stop reading and committing .kogen/intents/<slug>/

Slug: kogen-coordinator-stop-committing-intent-dir
Model: not applicable — the request is the whole contract
Acceptance:

## Feasibility

- none

## Source comparison

- addressed: the request below is the whole contract, quoted unchanged.

## Request

### Stop reading and committing .kogen/intents/<slug>/

### Problem
`git/commit.go` in `KogenWorks/kogen-coordinator` (current `main` at `2bd04234218f`) still defines `intentPath(slug string)` returning `.kogen/intents/<slug>/intent.md` (line 21) and reads `Closes:` from that committed path.

### Need
Remove `.kogen/intents/<slug>/` reads and commits from `git/commit.go` and any callers in `kogen-coordinator`. Read `Closes:` metadata from the Intent content supplied by the caller or run context rather than from `.kogen/intents/<slug>/intent.md` on disk.

### Acceptance
1. `git/commit.go` no longer constructs or reads `.kogen/intents/<slug>/intent.md`.
2. Coordinator commits do not stage or commit files under `.kogen/intents/<slug>/`.
3. `Closes:` trailers are still emitted when supplied through the caller input.
4. `go test ./...` passes.
