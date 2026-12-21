# Add acceptance timeout setting to project config

Slug: acceptance-run-limit-setting
Model: not applicable — parsing and validating configuration text is stateless with no workflow transitions
Acceptance:
- .kogen/intents/acceptance-run-limit-setting/acceptance.feature
- features/steps/acceptance-run-limit-setting__timeout.js
- features/steps/acceptance-run-limit-setting__driver/main.go

Add one optional key `timeout` under `commands.acceptance` in `.kogen/project.yaml` so repositories can declare or disable the wall-time limit for running the acceptance command, and carry the parsed value on `project.Acceptance` (`project/config.go`).

- Carry the parsed limit on `project.Acceptance` as a duration plus whether it was set explicitly so consumers read it without parsing text.
- When `commands.acceptance` sets `run` or `steps_dir` and omits `timeout`, `project.Acceptance` carries a limit of 30 minutes and is not marked explicit. When `commands.acceptance` has only null `run` and `steps_dir` and no `timeout`, `Config.Acceptance` stays `nil`.
- When `commands.acceptance.timeout` is a positive integer immediately followed by `s`, `m`, or `h`, `project.Acceptance` carries that duration and is marked explicit.
- When `commands.acceptance.timeout` is `none`, `project.Acceptance` carries no limit (zero duration) and is marked explicit, distinct from the absent 30-minute default.
- Any other value (zero, negative, missing unit, unknown unit, empty or null value, overflow, or non-string) is refused by both `ParseConfig` and `LoadConfig` with `environment/project_config_invalid` (exit 3), the file path as detail, and a `line <n>:` diagnostic naming `acceptance.timeout` and the accepted forms.
- Keep `run`, `steps_dir`, all other configuration keys, `Template()`, `RenderConfig()`, `ConfigDigest()`, and golden files unchanged; a configuration whose `acceptance` has only `run` and `steps_dir` parses to a value equal to the earlier one in every field except the new limit. Update the existing `Acceptance` equality and unkeyed-literal assertions in `project/config_test.go`, `project/golden_test.go`, and `contract/config_test.go` without altering `contract/README.md` or any earlier Intent.

## Decisions
- Add DefaultAcceptanceTimeout (30 minutes), Timeout (time.Duration), and TimeoutExplicit (bool) to project.Acceptance in project/config.go so consumers read the parsed limit and whether it was set explicitly without parsing text. (decision: D1, round 1) (constraint: When commands.acceptance has run or steps_dir and omits timeout, Timeout is 30 minutes (DefaultAcceptanceTimeout) and TimeoutExplicit is false) (constraint: When commands.acceptance has timeout: none, Timeout is 0 and TimeoutExplicit is true, distinct from the default) (constraint: When commands.acceptance has only null run and steps_dir and no timeout, Config.Acceptance remains nil) (evidence: project/config.go; project/config_test.go; contract/config_test.go) (source: request)
- Accept commands.acceptance.timeout as either none or a positive integer followed by s, m, or h, and refuse all other values (zero, negative, missing unit, unknown unit, empty or null, non-string) as environment/project_config_invalid (exit 3) with line <n>: naming acceptance.timeout and the accepted forms. (decision: D2, round 1) (constraint: Reject durations that overflow int64 time.Duration) (constraint: Both ParseConfig and LoadConfig enforce the same validation and line diagnostics) (evidence: project/config.go; project/yaml.go) (source: request)
- Keep run, steps_dir, all other configuration keys, Template(), RenderConfig(), ConfigDigest(), and golden files unchanged; update existing Acceptance equality and unkeyed-literal assertions in project/config_test.go, project/golden_test.go, and contract/config_test.go without altering contract/README.md or any earlier Intent. (decision: D3, round 1) (constraint: No earlier Intent scenario is made false) (constraint: Do not add extra settings, flags, or unrequested RenderConfig changes) (evidence: project/config_test.go; project/golden_test.go; project/render.go; project/provenance.go; contract/config_test.go; features/steps/k_contracts_coordinator.js) (source: request)

## Source comparison
- Addressed: Request Need and Acceptance 1 (absent `timeout` yields 30-minute limit on `Acceptance`, not marked explicit) map to D1 and scenario 1 in `acceptance.feature`.
- Addressed: Request Need and Acceptance 2 (positive durations in seconds, minutes, and hours parsed and marked explicit) map to D1, D2, and scenario 2 in `acceptance.feature`.
- Addressed: Request Need and Acceptance 3 (`none` yields no limit, marked explicit, distinguishable from the default) map to D1, D2, and scenario 3 in `acceptance.feature`.
- Addressed: Request Need and Acceptance 4 (refusal of zero, negative, unitless, unknown unit, and empty values as `environment/project_config_invalid` with line number and message naming `acceptance.timeout` and accepted forms) map to D2 and scenario 4 in `acceptance.feature`.
- Addressed: Request Need and Acceptance 5 (unchanged parsing of `run`, `steps_dir`, and all other keys when `timeout` is absent, with no earlier Intent made false) map to D3 and scenario 1 in `acceptance.feature`.
- Omitted: none. Conflicting: none. Superseded: none.

## Tests
- Absent acceptance timeout defaults to 30 minutes and is not marked explicit: add table-driven test cases in project/config_test.go and scenario 1 in acceptance.feature (unit)
- Explicit positive durations in seconds, minutes, and hours parse to their duration and are marked explicit: add table-driven test cases in project/config_test.go and scenario 2 in acceptance.feature (unit)
- Explicit none disables the limit, is marked explicit, and is distinct from the default: add test case in project/config_test.go and scenario 3 in acceptance.feature (unit)
- Invalid timeout values are refused with environment/project_config_invalid, line number, and a message naming acceptance.timeout and accepted forms: add table-driven error cases in project/config_test.go and scenario 4 in acceptance.feature (unit)
- Unchanged parsing of run, steps_dir, and other keys when timeout is absent: update existing Acceptance equality and unkeyed-literal assertions in project/config_test.go, project/golden_test.go, and contract/config_test.go and verify in scenario 1 (regression)

## Proof size
`project.ParseConfig` and `project.LoadConfig` are exported Go functions in a library package with no CLI entry point or existing step that inspects `Acceptance` timeout fields, so acceptance uses a minimal Go driver (`features/steps/acceptance-run-limit-setting__driver/main.go`) invoked by a single Cucumber step file across four focused scenarios.

## Feasibility
- none
