# Allow Intent-declared protected file edits

Slug: allow-intent-protected-file-edits
Model: not applicable — deterministic single-pass parsing and file checks with no state transitions
Acceptance:
- .kogen/intents/allow-intent-protected-file-edits/acceptance.feature
- features/steps/allow-intent-protected-file-edits__checks.js
- features/steps/allow-intent-protected-file-edits__driver/main.go

Protected-file edits rely on `protected-changes.json` (`(*Intent).ProtectedDiff`, `Approval.ProtectedDiffSHA256`), which needs exact final bytes at Shape time. That breaks for tool-generated lockfiles (`package-lock.json`, `go.sum`) and for a dependency bump whose tests must change with it in Build. Replace it with one mechanism: Intent-declared protected-file allowances bound in `project.Approval`, plus deterministic integrity checks for Verify.

Remove `project/protected_changes.go`, `(*Intent).ProtectedDiff`, `Approval.ProtectedDiffSHA256` and `Approval.ValidateProtectedCandidate` in this change, with no legacy route. Remove the tests tied only to them: the protected replacement and historical coverage tests in `project/intent_test.go` and `contract/approval_test.go`.

Unchanged: repository configuration, other packages, and `go build ./...`, `go vet ./...`, `GOFLAGS=-trimpath go test ./...` and `sh spec/check.sh` stay green.

## Interface

Add `project/protected_edits.go` exporting:

- `ProtectedEdit` (JSON `path`, `reason`) and `ProtectedEditMistake` (`Line int`, `Text string`).
- `ProtectedEdits(text string) ([]ProtectedEdit, []ProtectedEditMistake)`.
- `ValidateProtectedEdits(root, slug string, cfg *Config, intent *Intent) ([]ProtectedEdit, error)`.
- `type StartFileReader func(rel string) (data []byte, mode fs.FileMode, exists bool, err error)`.
- `CheckProtectedEdits(startCfg *Config, readStart StartFileReader, candidateRoot string, allowed []ProtectedEdit) []string`.

In `project/baseline.go`, replace `Approval.ProtectedDiffSHA256` with `AllowedProtected []ProtectedEdit` (`json:"allowed_protected,omitempty"`), encoded by `EncodeApproval` and read by `ReadApproval`. Remove `historicalCoverage` from `Baseline`, which returns the ordinary list and no longer reads any proposal file.

## Parsing

A declaration is a standalone line of the form `This change edits protected file <exact repository-relative path>: <reason>.` starting in the first column; a trailing carriage return or spaces are ignored. The path ends at the first `: `; the reason is the nonblank text before the final period. Ignored: fenced blocks, indented blocks (four spaces or a tab), HTML comments including multi-line ones, and the sections `## Source comparison`, `## Feasibility` and `## Tests` up to the next level-one or level-two heading. Any other line starting with `This change edits protected` is a mistake with its 1-based line number and whole text. Both results keep text order.

## Validation

`ValidateProtectedEdits` reads `intent.Text` and returns the edits sorted by path, or one error naming every problem: a malformed line; a path declared twice; a wildcard or non-normal path (absolute, empty, `.` or `..` component, backslash, NUL); a `.git` component in any case; local custody (anything under the parent directory of `LocalModelsPath`); the Intent's own directory or an `Acceptance:` path; a path that the text also names in `This change retires <path>.`; an existing target that is not a regular file, or is reached through a symlink; an unprotected path. A path is protected when it is in `Baseline`, is a file of an earlier Intent (under another `.kogen/intents/<other>/` directory or listed in its `Acceptance:`), matches `cfg.Protect` (also when the file does not exist yet), or is `project.ModelsPath` (also when absent).

## Integrity checks

`CheckProtectedEdits` compares each allowed path between `readStart` and `candidateRoot` and returns one string per problem, naming the path; an empty result means accepted. `startCfg` is the committed start configuration as `ParseConfig` reads it. A file with equal bytes and equal execute bits, or absent on both sides, is not judged by content rules. A read error is a problem.

File type: a candidate that is a symlink or is reached through one, has `Nlink > 1`, or is not a regular file is refused. Deleting an existing file is refused, except `project.ModelsPath` when the reason contains the word remove, delete, retire or drop. `project.ConfigPath` cannot be deleted.

A reason "names" a word when the word appears in it not adjacent to a letter, digit, `_` or `-`. Verbs match as whole words in any case.

`project.ConfigPath`:
- The candidate passes strict `ParseConfig`, has non-empty `commands.checks`, and `commands.acceptance.run` keeps `$KOGEN_ACCEPTANCE_FEATURES` and `$KOGEN_ACCEPTANCE_REPORT`.
- Each prior check stays with the same name and `run`, unless the reason names its exact name and one of remove, delete, retire, drop, replace.
- Each prior `commands.setup` entry stays verbatim unless the reason names `setup`; likewise `commands.fix` and `fix`, and `protect` entries and `protect`. Additions are allowed.
- A new or changed command in `commands.checks`, `commands.setup` or `commands.fix` is refused, also when named, if it is `true`, `:` or `exit 0`; contains `|| true`, `|| :` or `|| exit 0`; has a word starting with `-skip` or `--skip`; or drops a flag of the command it replaces (the check of the same name, or a removed setup or fix entry with the same first word). Guarded flags: `--strict`, `--warnings-as-errors`, `--max-warnings`, `-Werror`, `-D warnings`, `--check`, `--check-formatted`, `--frozen-lockfile`, `--frozen`, `--locked`. An entry removed without a replacement drops no flag.

`project.ModelsPath`: `parseModelsFile` reports no problem.

Manifests, recognised by file name:
- `package.json`: a JSON object. Unless the reason names the key, every prior `scripts` entry keeps its value (new scripts are allowed) and `eslintConfig`, `prettier`, `jest`, `vitest` and `biome` stay semantically equal. A new or changed script is also held to the no-op, error-swallowing and skip rules above.
- `go.mod`: the `module`, `replace` and `exclude` directives stay equal unless the reason names that directive. A `go.mod` that cannot be read is a problem.
- `mix.exs`: unless named, lines containing `warnings_as_errors` stay, and lines containing `aliases:` and the `def aliases` or `defp aliases` blocks stay.
- `pyproject.toml` and `Cargo.toml`: lint and test tables with their subtables stay equal (ignoring blank and comment lines) unless the reason names the table: `tool.ruff`, `tool.pytest`, `tool.mypy`, `tool.pylint`, `tool.flake8`, `tool.black`, `tool.isort`, `tool.coverage`; `lints`, `workspace.lints`, `test`, `profile.test`.

Lockfiles:
- `package-lock.json`: valid JSON with `lockfileVersion` and `packages`; `integrity` on every external `resolved` entry; the root `packages[""]` matches the candidate's sibling `package.json` in `name`, `version` and the four dependency maps (absent equals empty). A missing sibling is a problem. An entry is external when its `resolved` value is fetched from outside the project: it carries any URL scheme other than `file:`, such as `https:`, `git+ssh:` or `git+https:`. Relative paths and `file:` values are local.
- Open limit: npm can record a git dependency without `integrity`; an allowed `package-lock.json` edit holding such an entry is refused.
- `go.sum`: every non-blank line has 3 fields, the third `h1:` followed by the standard base64 of 32 bytes; it is non-empty when the sibling `go.mod` has a require with no replace.
- other lockfiles non-empty. Non-empty means holding a non-blank byte. Lockfiles are recognised by the file names their tools give them, including and not limited to `yarn.lock`, `pnpm-lock.yaml`, `deno.lock`, `Cargo.lock`, `mix.lock`, `go.work.sum`, `npm-shrinkwrap.json`, `Package.resolved`, `Cartfile.resolved`, `cabal.project.freeze` and `cpanfile.snapshot`.

Check scripts (a `.sh` path, or a path that a `startCfg` check command names as a word, with or without `./`): every start execute bit stays; the file keeps a command other than comments, `set`, `true`, `:` and `exit 0`; it gains no `exit 0` line and no `|| true`; it does not lose `set -e` (also written with other flags or as `set -o errexit`).

## Tests, documentation and historical files

Add `project/protected_edits_test.go` with `TestProtectedEditsParsingAndValidation` and `TestCheckProtectedEditsIntegrity` covering every rule above. Update `spec/project_test.go` (compare the read `Approval` with `reflect.DeepEqual`, using `AllowedProtected`), `contract/approval_test.go` (pin the `allowed_protected` encoding), `project/intent_test.go`, and `contract/README.md`: replace the exact protected replacement contract and its inventory rows with the new interface, including that `startCfg` is the committed configuration.

Exclude `features/steps/exact-historical-replacement-eligibility__driver/main.go` from `go build ./...` through this Intent's `protected-changes.json`: prepend `//go:build ignore` and a blank line before `package main`. Its Intent's scenario and step file are replaced the same way, so they check the exclusion instead of the removed replacement.

The bind-exact-protected-change-to-intent-approval Intent tests only removed behavior.

This change retires .kogen/intents/bind-exact-protected-change-to-intent-approval/intent.md.
This change retires .kogen/intents/bind-exact-protected-change-to-intent-approval/acceptance.feature.
This change retires .kogen/intents/bind-exact-protected-change-to-intent-approval/controls.json.
This change retires .kogen/intents/bind-exact-protected-change-to-intent-approval/model.qnt.
This change retires features/steps/bind-exact-protected-change-to-intent-approval__approval.js.
This change retires features/steps/bind-exact-protected-change-to-intent-approval__driver/main.go.

`controls.json` carries a non-blank `deferred` reason, omits `correct`, and lists each scenario under `unproven` with `needs` naming the protected driver.

## Decisions
- Intent-declared allowances bound in `project.Approval` replace `protected-changes.json` with no legacy route, and `Baseline` no longer extends through historical coverage (decision: D1, round 1) (evidence: project/baseline.go; project/protected_changes.go) (source: request)
- Any non-matching line starting with `This change edits protected` fails closed as a mistake, `project.ConfigPath` cannot be deleted, and `CheckProtectedEdits` checks every edited allowed file and returns every problem it finds (decision: D2, round 1) (evidence: project/config.go) (source: request)
- A prior check counts as kept only with the same name and command, and weakening refusals apply to new or changed commands even when the reason names them (decision: D3, round 1) (evidence: project/config.go) (assumption: that changing a check's command needs its name and a removal or replacement verb in the reason) (source: request)
- Only `*` and `?` are wildcards in a declared path; brackets and braces are literal (decision: D4, round 1) (evidence: project/baseline.go) (source: request)
- `go.mod` is read with `go mod edit -json`, while `mix.exs`, `pyproject.toml` and `Cargo.toml` are compared by their guarded lines and tables, adding no module dependency (decision: D5, round 1) (evidence: go.mod) (assumption: that a text comparison may refuse a harmless reformat of a guarded line or table) (source: request)
- The bind-exact Intent is retired, and the historical driver is excluded by `//go:build ignore` with its now-false scenario replaced by a check of that exclusion (decision: D6, round 1) (evidence: features/steps/exact-historical-replacement-eligibility__driver/main.go; features/steps/bind-exact-protected-change-to-intent-approval__driver/main.go) (source: request)
- `controls.json` is deferred because more than 8 files change and the protected historical driver is replaced (decision: D7, round 1) (evidence: features/steps/exact-historical-replacement-eligibility__driver/main.go) (source: request)

## Source comparison
- Addressed: the single replacement mechanism, the four removals and no legacy route; see Interface and One-time proofs.
- Addressed: every exported name and signature; see Interface.
- Addressed: parsing, ignored regions and fail-closed mistakes; see Parsing and the parse scenario.
- Addressed: every refused target and the four sources of protection; see Validation and the two validation scenarios.
- Addressed: file type, deletion, configuration, lineup, manifest, lockfile and check script rules; see Integrity checks and the six verdict scenarios.
- Addressed: `Approval` field, `EncodeApproval`, `ReadApproval`, `Baseline`; see Interface and the approval scenario.
- Addressed: named tests, test and contract README updates, the historical driver, deferred `controls.json`, unchanged configured checks.
- Acceptance 1 is a one-time proof plus the approval and verdict scenarios; acceptance 2 is the parse, validation and verdict scenarios, with the two named tests run by the configured `go test` check; acceptance 3 is the last scenario.
- Superseded: exact before and after bytes and historical coverage expansion. Omitted or conflicting: none.

## One-time proofs
- The replacement mechanism is gone and its successor exists: `test ! -f project/protected_changes.go && ! grep -rn 'ProtectedDiff' project/ contract/ spec/ && grep -q 'AllowedProtected' project/baseline.go && grep -q 'func CheckProtectedEdits(' project/protected_edits.go`
- Historical coverage and the candidate validator are gone: `! grep -rnE 'historicalCoverage|ValidateProtectedCandidate' project/ contract/ spec/`
- No proposal file is read or documented: `! grep -rn 'protected-changes.json' project/ contract/ spec/`

## Proof size
The new behavior is an exported Go library interface with no CLI entry point, and no existing step can call it. One small Go driver with `//go:build ignore` builds the fixtures and reports verdicts; the expected values are in the feature.

## Tests
- declarations are parsed and malformed lines fail closed: TestProtectedEditsParsingAndValidation in project/protected_edits_test.go (unit)
- forbidden targets and unprotected paths are refused and eligible ones sorted: TestProtectedEditsParsingAndValidation in project/protected_edits_test.go (integration)
- edited allowed files keep file type, configuration, lineup, manifest, lockfile and script integrity: TestCheckProtectedEditsIntegrity in project/protected_edits_test.go (integration)
- the approval binds the allowances: contract/approval_test.go and spec/project_test.go (integration)
- the exact replacement route and historical coverage are removed: delete their tests in project/intent_test.go and contract/approval_test.go (existing)
- none: no data store or external service is involved, and each declared file is read from the checkout because it is checked itself

## Feasibility
- The driver compiled against empty stubs of the requested signatures in a scratch copy and built its integrity cases; only the two deliberately invalid configuration and lineup cases failed the existing parsers.
- evidence: {"id":"observer","kind":"observer","inputs":["features/steps/allow-intent-protected-file-edits__checks.js"],"observers":["features/steps/allow-intent-protected-file-edits__checks.js"],"checks":[{"name":"good","command":"node features/steps/allow-intent-protected-file-edits__checks.js good","exit":0,"output":"accepted\n"},{"name":"bad","command":"node features/steps/allow-intent-protected-file-edits__checks.js bad","exit":1,"output":"rejected\n"}]}
