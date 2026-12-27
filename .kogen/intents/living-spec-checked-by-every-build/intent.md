# Add living behavioral spec and check

Slug: living-spec-checked-by-every-build
Model: not applicable — adds static specification files, a Go spec runner and a project check without new coordinator runtime state
Acceptance:
- .kogen/intents/living-spec-checked-by-every-build/acceptance.feature
- features/steps/living-spec-checked-by-every-build__spec.js

Add the living behavioral specification under `spec/` and wire the `spec` check into `.kogen/project.yaml` through Kogen's protected replacement file `.kogen/intents/living-spec-checked-by-every-build/protected-changes.json`.

Fetch branch `lab/living-spec` of this repository (whose single commit is recorded with tree `aca3a7e9ef01c56149c8d249050ec69fc4a3518f`) and apply that commit's files under `spec/` to the working tree uncommitted (`.kogen/project.yaml` changes only through the protected replacement). Whether or not `lab/living-spec` is reachable, the delivered `spec/` folder must satisfy all of the following, with no new Go module dependencies, no changes outside `spec/` and `.kogen/project.yaml`, and no comments, docstrings, or TODOs in Go code beyond the `//go:build spec` line:

- `spec/README.md` mapping the layout and `sh spec/check.sh`, naming the covered areas.
- Four prose files under `spec/prose/`, where each promise line starts with its ID and every ID names a scenario.
- 63 Gherkin scenarios and scenario outlines in `spec/features/`, covering routing, the Build lock and commit, configuration, protected paths, approvals, Intent stages, Studio rule snapshots and the run record.
- A Quint model `spec/model/route.qnt` of Build routing and its finished runs in `spec/model/traces/route.json`, replayed through `route.Cycle` and `route.Resume`.
- A Go runner tagged `//go:build spec` and executable `spec/check.sh` (mode 0755) that vets `./spec` and runs all scenarios offline with `-count=1`, failing on a promise without a scenario, a scenario without `Then`, an unbound step, an unused binding or a broken assertion, and writing only under its own temporary folder when `HOME` is empty.

Wire the check in `.kogen/project.yaml` via `.kogen/intents/living-spec-checked-by-every-build/protected-changes.json` (a nonempty JSON array of `path`, `before`, `after` padded base64 entries), keeping every existing line byte for byte and inserting only `- name: spec` and `run: 'sh spec/check.sh'` directly after the line `run: 'GOFLAGS=-trimpath go test ./...'` of the `go-test` check.

Unchanged: coordinator behavior, existing unit and contract tests, existing files under `features/steps`, and every existing configured check.

## Decisions
- Register the spec check in .kogen/project.yaml via .kogen/intents/living-spec-checked-by-every-build/protected-changes.json with path, before, and after padded base64 fields, inserting - name: spec and run: 'sh spec/check.sh' directly after run: 'GOFLAGS=-trimpath go test ./...' of go-test (decision: D1, round 1) (constraint: Keep every existing line of .kogen/project.yaml byte for byte) (constraint: Do not edit .kogen/project.yaml directly during Shape or submit a blocked report) (evidence: .kogen/project.yaml; project/protected_changes.go) (source: request)
- Deliver the living behavioral specification under spec/ from lab/living-spec tree aca3a7e9ef01c56149c8d249050ec69fc4a3518f (or satisfying the same contract offline) with no changes outside spec/ and .kogen/project.yaml (decision: D2, round 1) (constraint: No new dependencies in go.mod) (constraint: No comments, docstrings, or TODOs in Go code beyond //go:build spec) (constraint: Do not change product behavior, existing tests, or existing files under features/steps) (evidence: go.mod) (source: request)
- Defer controls in controls.json because the 20 files under spec/ from lab/living-spec total 98,552 bytes, exceeding the 8-file and 65,536-byte limit for a correct implementation (decision: D3, round 1) (constraint: Omit correct from controls.json and list every acceptance scenario under unproven with needs .kogen/project.yaml) (evidence: .kogen/project.yaml) (source: request)

## Source comparison
- Addressed: `spec/` layout (`spec/README.md`, four files under `spec/prose/`, 63 scenarios and outlines under `spec/features/`, `spec/model/route.qnt`, `spec/model/traces/route.json` replayed through `route.Cycle` and `route.Resume`, Go runner with `//go:build spec`, executable `spec/check.sh` vetting `./spec` and running offline with `-count=1` and empty `HOME`), `.kogen/project.yaml` `spec` check registered via `.kogen/intents/living-spec-checked-by-every-build/protected-changes.json`, deferred `controls.json` citing `lab/living-spec` (`aca3a7e9ef01c56149c8d249050ec69fc4a3518f`), and all five acceptance checks (`test -x spec/check.sh && sh spec/check.sh`, `test -f spec/model/route.qnt && test -f spec/model/traces/route.json`, `test "$(cat spec/features/*.feature | grep -c '^  Scenario')" -eq 63`, `test "$(ls spec/prose/*.md | wc -l)" -eq 4`, `grep -A1 'name: spec' .kogen/project.yaml | grep -q "run: 'sh spec/check.sh'"`).
- Preserved unchanged: coordinator behavior, existing unit and contract tests, existing files under `features/steps`, and every existing configured check (`format`, `compile`, `vet`, `go-test`).
- Omitted or conflicting: none.

## Tests
- Executable spec script vets ./spec and runs all behavioral scenarios offline with -count=1: Acceptance scenario executing spec/check.sh (scenario)
- Routing Quint model and replay traces exist under spec/model/: Acceptance scenario verifying spec/model/route.qnt and spec/model/traces/route.json (scenario)
- All 63 behavioral scenarios and outlines exist under spec/features/: Acceptance scenario counting Scenario entries under spec/features/ (scenario)
- Four prose files and README exist under spec/: Acceptance scenario verifying spec/prose/ file count and spec/README.md (scenario)
- Project configuration registers the spec check after go-test via protected replacement: Acceptance scenario verifying the spec check entry in .kogen/project.yaml (scenario)
- Go spec runner fails on a promise without a scenario, a scenario without Then, an unbound step, an unused binding or a broken assertion: Acceptance scenario mutating a temporary copy of spec/ for each fault and asserting nonzero exit (scenario)
- Spec runner writes only under its own temporary folder when HOME is empty: Acceptance scenario running spec/check.sh with empty HOME and verifying no repository checkout files are added, changed or removed (scenario)
- Existing coordinator behavior, unit tests, contract tests and configured checks remain unchanged: Existing configured checks pass unchanged (existing)

## Feasibility
- none
