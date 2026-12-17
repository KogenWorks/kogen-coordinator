# Allow exact historical replacements

Slug: exact-historical-replacement-eligibility
Model: not applicable — static membership predicate on stable files; no change to approval transitions
Acceptance:
- .kogen/intents/exact-historical-replacement-eligibility/acceptance.feature
- features/steps/exact-historical-replacement-eligibility__check.js
- features/steps/exact-historical-replacement-eligibility__driver/main.go

Remove the requirement that a historical original already belong to the requesting Intent's ordinary baseline. Extend Coordinator's exact protected replacement contract in project and document and pin it in contract. Do not edit historical coverage in this delivery.

Use the existing .kogen/intents/<slug>/protected-changes.json alone for naming replacements: nonempty JSON array of unique exact path, before and after rows with canonical padded standard base64 whole bytes. No new field or Acceptance entry. CheckIntent(root,slug,overlay) must still return the new Intent and scenarios without ownership changes. Its ProtectedDiff() returns exact proposal bytes in card order, nil error, or nil bytes and an error on refusal; absent remains nil,nil. Support the actual Shape input boundary before the new package exists on disk as well as LoadIntent after publication. Only proposal bytes can come from the overlay for replacement purposes. Derive eligibility and before bytes from the original checkout, never overlay declarations, candidate config or a proposal-enlarged path list.

Ordinary eligibility wins unchanged. Otherwise require a canonical existing regular original in another Intent's automatic coverage: inside its Intent directory or an exact Acceptance-listed original regardless of its directory. Identify the owner by its existing regular intent.md with matching Slug, not filename resemblance. No requirement to relint historical scenarios. Reject arbitrary files, missing or overlay-only originals and stale bytes. Keep all existing malformed input, traversal, Git metadata, symlink component, identity/alias, duplicate, self-target and no-op refusals. No additions, deletions, renames, patterns or mode changes. No partial grants or writes.

Baseline(root,slug,cfg) retains ordinary path order and includes once the additional original automatic coverage of owners reached through the historical extension, including their other listed steps and Intent files. Bind siblings against unapproved edits, not as additional permissions. Don't recurse through historical proposals. Fail closed on invalid historical expansion. Keep ordinary paths, hashes and acceptance unaffected without this extension. Carry this membership through Hash, receipt capture, refresh and correction, WritePackageFacts (sorted paths and sha256), ResolveReplay (Paths and Hash, retaining versioned additions and ordering), approval and validation. Preserve existing wire and digest framing, no second approval. (evidence: project/baseline.go; project/facts.go; project/provenance.go; project/replay.go)

WriteApproval and ReadApproval retain the whole original SHA256, slug, Base, SourceProvenance and ProtectedDiffSHA256 (lowercase hex SHA-256 of exact card bytes). ValidateProtectedCandidate(root,slug,candidate) remains read-only, nil on match and error otherwise. Require matching original HEAD and nonempty base for opt-in, intact proposal, receipt binding where present and matching original full hash. Require every named target regular, same mode and exact after bytes; every other original baseline fact including proposal unchanged. No marker grants no replacement. Keep ordinary legacy handling. Preserve all remaining checks in contract/README.md. (evidence: contract/README.md; project/protected_changes.go)

## Decisions
- Support exact before/after protected replacements of expressly named existing historical files, without moving or listing those files as acceptance owned by the new Intent. (decision: D1, round 1) (evidence: project/intent.go; project/protected_changes.go) (source: request)
- Preserve original coverage across all baseline consumers by including the historical owner's automatic baseline without authorizing edits to unnamed siblings. (decision: D2, round 1) (evidence: project/baseline.go; project/provenance.go; project/replay.go; project/facts.go) (source: request)
- Keep Shape ownership enforcement intact; coordinate any separate Shape change through its existing queue, not in this repository. (decision: D3, round 1) (evidence: contract/README.md) (source: request)

## Source comparison
- Addressed Canon 0f7f1e4b “target is not an eligible original baseline path” and EU2 Build 006c15c3 / Coordinator b9bb37f5 versus Shape a5b6e7a step_ownership in D1 and mixed acceptance scenario. Superseded only ordinary-membership exclusivity, not ownership. New submissions contain only new owned acceptance and the existing sidecar format, not historical files.
- Addressed Context 9ffe7851, Doctor 26381d98 and Setup 01a2c03e mixed historical coverage via D2 and the mixed feature, driver, sibling and ordinary guard fixture, not private copies. Approval and candidate paragraphs and scenario retain exactness, drift and refusal controls. No conflicting or omitted Coordinator behavior.
- D3: external Shape validation and adoption belong to its existing queue via an authorized host. Its integration case should submit the same new-only acceptance and sidecar, keep rejecting foreign Acceptance with step_ownership and consume Coordinator's validated card. No external execution, routing or publication claimed here.

## Tests
- Historical owner eligibility and overlay isolation: extend TestIntentProtectedDiff for historical directory and listed helper inside or outside current steps directory, impostor and overlay-only paths, malformed and stale rows, aliases and ancestor links (regression)
- Original coverage and mixed exact approval: add TestHistoricalProtectedReplacement through overlay, disk, receipt, approval round trip and materialized candidate including sibling drift, wrong modes, symlinks, missing marker and changed base (integration)
- Baseline consumers: add TestHistoricalBaselineConsumers for coverage union, overlap, facts, receipt transitions and replay with and without registered inputs (integration)
- Ordinary cards and approval refusals: retain TestIntentProtectedDiff and TestApprovalOfExactProtectedReplacement (existing)
- none: no remote or database record collection; exact local files necessarily require individual byte checks

## Feasibility
- Go 1.27.2 and Git 2.53.0 available. Tool versions confirmed (exit 0, 0.0 s). Initial fixture lint failed (exit 1, 6.9 s; diagnostic exit 1, 6.7 s) for missing Feasibility; corrected. Local go run ./features/steps/exact-historical-replacement-eligibility__driver reached the row 1 eligibility refusal and reported missing baseline propagation (exit 0, 6.8 s; step judges output). Observer controls use ordinary explicit protection to reach deep checks, then restore one wrong candidate to before bytes. Node invokes the same Go helper in disposable Git fixtures.
- evidence: {"id":"history","kind":"observer","inputs":["features/steps/exact-historical-replacement-eligibility__driver/main.go","features/steps/exact-historical-replacement-eligibility__check.js"],"observers":["features/steps/exact-historical-replacement-eligibility__driver/main.go","features/steps/exact-historical-replacement-eligibility__check.js"],"checks":[{"name":"good","command":"node features/steps/exact-historical-replacement-eligibility__check.js good","exit":0,"output":"exact mixed replacement and all refusals verified\n"},{"name":"bad","command":"node features/steps/exact-historical-replacement-eligibility__check.js bad","exit":1,"output":"restored\n"}]}
