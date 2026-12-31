# Exclude kogen runs from commits and snapshots

Slug: coordinator-spec-only-exclude-runs-v4
Model: not applicable — a fixed path exclusion with no state transitions
Acceptance:
- .kogen/intents/coordinator-spec-only-exclude-runs-v4/acceptance.feature
- features/steps/coordinator-spec-only-exclude-runs-v4__runs.js
- features/steps/coordinator-spec-only-exclude-runs-v4__driver/main.go

Exclude `.kogen/runs/` from commits and baseline/snapshot walks in `kogen-coordinator`, so run artifacts are never committed or treated as tracked baseline/history files. The conflicting legacy files of earlier Intents under `.kogen/intents/` are deleted and replaced with fresh tests and acceptance scenarios that do not rely on `.kogen/runs/`.

The places that walk or commit files are these:

- the candidate snapshot `(*git.Repo).Tree`, which `Commit` commits
- `(*git.Repo).CommitPaths`, also when a folder such as `.kogen` is passed
- `(*git.Materialized).Mutations`
- `project.Protected`, and so `project.Baseline`

Only the repository-root folder `.kogen/runs/` is excluded. `.kogen/runs-notes.txt` and `nested/.kogen/runs/log` are kept. Each behaviour holds whether or not Git ignores `.kogen/runs/`.

## Retirement declarations

The installed `kogen-build` (`a526f391`) does not support `This change edits protected file ...` and rejects edits to historical files with `candidate/history_changed`, so these 13 files are deleted through standalone sentences of the form `This change retires <path>.`. Their owners are `allow-intent-protected-file-edits`, `coord-baseline-intent-walk-errors-visible`, `coord-baseline-optional-files-when-present`, `coord-intent-wrapped-bullets`, `coord-text-files-utf8-bom`, `k-coord-intent-not-found-names-next-command`, `k-coord-lint-all-problems`, `kogen-coordinator-show-all-problems` and `quint-spec-replay-coordinator`.

This change retires .kogen/intents/allow-intent-protected-file-edits/acceptance.feature.
This change retires .kogen/intents/coord-baseline-intent-walk-errors-visible/acceptance.feature.
This change retires .kogen/intents/coord-baseline-optional-files-when-present/acceptance.feature.
This change retires .kogen/intents/coord-intent-wrapped-bullets/acceptance.feature.
This change retires .kogen/intents/coord-text-files-utf8-bom/acceptance.feature.
This change retires .kogen/intents/k-coord-intent-not-found-names-next-command/acceptance.feature.
This change retires .kogen/intents/k-coord-lint-all-problems/acceptance.feature.
This change retires .kogen/intents/kogen-coordinator-show-all-problems/acceptance.feature.
This change retires .kogen/intents/kogen-coordinator-show-all-problems/intent.md.
This change retires .kogen/intents/kogen-coordinator-show-all-problems/controls.json.
This change retires .kogen/intents/quint-spec-replay-coordinator/acceptance.feature.
This change retires .kogen/intents/quint-spec-replay-coordinator/intent.md.
This change retires .kogen/intents/quint-spec-replay-coordinator/model.qnt.

## Decisions
- Exclude `.kogen/runs/` from commits and baseline/snapshot walks so run artifacts are never committed or treated as tracked baseline/history files (evidence: git/snapshot.go; git/commit.go; project/baseline.go) (source: request)
- A run file that history already tracks is left as it is: a snapshot keeps the starting commit's copy, and Kogen neither commits a change to it nor deletes it (assumption: confirm that already tracked run files are not to be removed from history) (source: request)
- A user's own Git commands are outside this change; a commit hook that changes the reviewed tree is still undone as today (evidence: git/commit.go) (source: request)
- The exclusion is fixed, with no setting (source: request)
- Retire and delete the conflicting legacy historical files, replacing them with fresh tests and acceptance scenarios that do not rely on `.kogen/runs/`: the feature holds one fresh scenario row for each of the 9 owners, which runs named Go tests of that owner's behaviour, and further scenarios and new Go tests cover the run-artifact exclusion (evidence: project/intent_test.go; contract/intent_test.go) (source: request)
- Only the 13 listed files are deleted and all step files stay; the standalone observer mode of the step code of `k-coord-lint-all-problems` reads its retired feature, and no configured command runs that mode (evidence: .kogen/project.yaml) (source: request)

## Proof size
No existing step observes these four operations on a repository holding run files, so one small Go driver builds the fixture repositories and calls the public functions.

## Source comparison
- Addressed: exclusion from commits and baseline/snapshot walks maps to the five run-artifact scenarios.
- Addressed: retirement of the 13 files of the 9 owners maps to the retirement sentences and the one-time proof.
- Addressed: fresh tests and scenarios replacing the retired files map to the nine rows of the scenario outline, the Acceptance list and Tests.
- Preserved literals: `.kogen/runs/`, `kogen-coordinator`, `.kogen/intents/`, `kogen-build`, `a526f391`, `candidate/history_changed`, and the two sentence forms quoted above.

## One-time proofs
- the 13 legacy historical files are deleted: `for f in allow-intent-protected-file-edits/acceptance.feature coord-baseline-intent-walk-errors-visible/acceptance.feature coord-baseline-optional-files-when-present/acceptance.feature coord-intent-wrapped-bullets/acceptance.feature coord-text-files-utf8-bom/acceptance.feature k-coord-intent-not-found-names-next-command/acceptance.feature k-coord-lint-all-problems/acceptance.feature kogen-coordinator-show-all-problems/acceptance.feature kogen-coordinator-show-all-problems/intent.md kogen-coordinator-show-all-problems/controls.json quint-spec-replay-coordinator/acceptance.feature quint-spec-replay-coordinator/intent.md quint-spec-replay-coordinator/model.qnt; do test ! -e ".kogen/intents/$f" || exit 1; done`

## Tests
- The candidate snapshot and its commit leave out run files, ignored or not: add a test in git/snapshot_test.go (integration)
- A tracked run file keeps its starting copy in the snapshot: add a test in git/snapshot_test.go (integration)
- CommitPaths leaves out run files inside a passed folder: add a test in git/commit_test.go (integration)
- Mutations does not report run files: add a test in git/snapshot_test.go (integration)
- Protected and Baseline do not list run files: add a test in project/baseline_test.go (integration)
- The behaviour of the retired scenario files is unchanged: the named tests in the scenario outline (existing)
- none: a collection-growth scenario is not needed, because the change adds a fixed path exclusion to walks whose number of Git commands does not depend on the number of files

## Feasibility
- With Git 2.54.0 and `.kogen/runs/` ignored, `git add -A -- . ':(exclude,literal).kogen/runs'` exits 1, so the exclusion cannot be only that pathspec on `git add`. Resetting `.kogen/runs` in the index after the add passes every run-artifact scenario, ignored or not.
