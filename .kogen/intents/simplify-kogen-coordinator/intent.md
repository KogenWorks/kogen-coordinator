# Remove unused coordinator APIs

Slug: simplify-kogen-coordinator
Model: not applicable — static API subtraction without new state transitions
Acceptance:
- .kogen/intents/simplify-kogen-coordinator/acceptance.feature
- features/steps/simplify-kogen-coordinator__inventory.js

Remove only the seven groups below, their exclusive helpers, tests, contract pins and current documentation. No aliases, replacement APIs, flags, dependency changes or consumer edits. Preserve historical evidence. Maintain the scheduling hold until large-file editing is installed for git/snapshot.go, git/git.go and project/replay.go (over 16 KB); this specification does not lift it.

## Decisions
- The listed code is gone, the repository's own checks pass, no behaviour a test of real use covers changes. (source: request)
- Delete durable/run_store.go including RunStore and every method, OpenRunStore, OverrideRunLockWait, RunLockWait, RunRecord and RunEvent. Keep durable/durable.go including Sync, SkipSyncInTests and ObserveSyncInTests. Remove README.md Run records guidance. (source: request)
- Remove Owner and OwnerFacts from project/facts.go, ProcessBirth and formatBirth from git/birth.go and osStartTime from git/birth_darwin.go, git/birth_linux.go and git/birth_other.go. Preserve osProcess, observeProcess, runPS and psFailure for legacy locks. Keep WriteJSONAtomic. (evidence: git/birth.go; project/facts.go; project/replay.go) (source: request)
- Remove AcquireBuildStrict, ErrBuildLockExists, strict and its branch in git/lock.go. Use only sameFile for release identity; drop strict-only sameEntry. Keep ordinary acquisition, replacement protection and legacy owner judgments. (evidence: git/lock.go) (source: request)
- Remove Repo.DiffAll in git/snapshot.go including whole-diff-only logic, Repo.Unignored in git/git.go and Repo.IndexBytes in git/index.go. Preserve Diff revision checks for nonempty literal paths and empty result for no paths. SaveIndex must still read IndexPath bytes and propagate path, read and backup write errors. (evidence: git/snapshot.go; git/index.go) (source: request)
- Remove RunCheckBaseline and its comment in project/baseline.go, not other exported baseline types. Delete project/edits.go including OwnedByIntent and BuildEdits. Remove LoadReplayEvidence from project/replay.go without changing evidence serialization, validation or resume. Update contract/README.md to match surviving pins. (source: request)

## Source comparison
- Addressed as supplied evidence only: `grep -rwE --include=*.go '[a-z]+\.<Symbol>'`, `grep -rl 'kogen-coordinator/project"'` and `.../git"`, `grep -rw RunStore`. The broader `deadcode` results do not authorize any additional cuts.
- Addressed Need 1–7 in Decisions and the two inventory scenarios covering package files, declarations, tests and contract references. Approximate 490 lines and offsets identify targets, not quotas. Tests below govern mixed coverage and the three contract files.
- Conflicting: the request's internal caller summary misses SaveIndex in git/index.go. The explicit removal and preservation requirements win: keep the read in SaveIndex without the exported wrapper. Likewise retain the shared diff operation rather than deleting the cited range wholesale. WriteJSONAtomic appears in search evidence only and serves package facts.
- Addressed scope: supplied name searches of 23 KogenWorks main clones excluding this module and kogen-loop/third_party support removal for kogen, kogen-build, kogen-executor, kogen-shaping and kogen-verification; not independent proof across versions or the KogenAI original. No external checkout required. Omitted from removal as requested: unproven exports including git/pin.go, other snapshot helpers, knowledge/ and project/provenance.go. No other superseded behavior.

## Tests
- Run records: delete durable/run_store_test.go and durable/run_store_lock_test.go; keep durable/durable_test.go (existing)
- Process identity and locks: remove TestOwnerNamesThisProcessAndLockToken in project/facts_test.go, git/lock_strict_test.go and birth-only cases in git/lock_test.go; adapt TestLegacyOwnerFromTheOperatingSystemWithoutPS and TestPSFallbackIsBounded to retain live, stale and bounded fallback coverage via remaining process observation (integration)
- Index custody: replace IndexBytes observations with direct file reads via IndexPath in git/commit_test.go, git/git_test.go, git/index_test.go, git/snapshot_test.go and contract/git_tree_test.go; keep byte comparisons, restoration, staging equivalence and failure assertions (integration)
- Scoped diffs and listing: drop only DiffAll and Unignored assertions in git/git_test.go, git/snapshot_test.go and contract/git_tree_test.go; retain bad revision coverage via Diff and TestTreeEntriesChangedAndDiff (integration)
- Baseline and edits: delete RunCheckBaseline tests in project/baseline_test.go and filtering tests in project/edits_test.go and contract/intent_test.go including TestBuildEditsLeaveOutTheApprovedIntent; retain independent tree assertions in TestInterruptedBuildKeepsThePromotedModel (existing)
- Replay: adapt contract/replay_test.go TestReplayEvidenceValidation to decode the written manifest directly and retain valid, tampered, missing and malformed evidence checks (integration)
- Source removal and retained contracts: run both inventory scenarios against checkout contents including platform files, then require configured format, compile, vet and go-test checks without exclusions (scenario)

## Feasibility
- Initial caller inventory found live index reads and mixed tests; shell brace expansion failed for size and test listing. (probe 1: exit 2, 0.1 s)
- Explicit paths confirmed both large Git files and surviving lock and replay interfaces. (probe 2: exit 0, 0.0 s)
- Go 1.27.2 listed Repo methods and identified strict-only references. (probe 3: exit 0, 0.5 s)
- Offline go doc printed signatures but reported unavailable kogen-loop lookup; no build success inferred. Inventory uses local files only; normal checks still require module dependencies. (probe 4: exit 0, 0.2 s)
