# Explain how to allow protected config edits

Slug: protected-check-refusal-says-how
Model: not applicable — this change only adds guidance text to existing refusal messages and alters no state or transitions
Acceptance:
- .kogen/intents/protected-check-refusal-says-how/acceptance.feature
- features/steps/protected-check-refusal-says-how__refusal.js
- features/steps/protected-check-refusal-says-how__driver/main.go

When an approved change edits `.kogen/project.yaml` and the declaration line `This change edits protected file .kogen/project.yaml: <reason>.` does not allow changing or removing a check, a setup command, a fix command or a protect entry, the refusal also states what the reason must contain to allow that edit.

The existing validation of the declaration line is unchanged: a reason that names an existing check without one of `remove`, `delete`, `retire`, `drop` or `replace` is still accepted at declaration validation time and refused at integrity-check time with the clearer message. What is allowed and what is refused does not change, and weakened commands (doing nothing, swallowing errors, skipping work or dropping guarded flags) remain refused even with an allowing reason.

## Decisions
- Keep the existing refusal prefixes for checks, `setup`, `fix` and `protect`, and append how the declaration reason can allow the edit (evidence: project/protected_edits.go; project/protected_edits_test.go) (source: request)
- For a changed or removed check, state that the reason must name that check and say one of `remove`, `delete`, `retire`, `drop` or `replace` (evidence: project/protected_edits.go) (source: request)
- For a removed `setup` command, a removed `fix` command or a removed `protect` entry, state that the reason must name `setup`, `fix` or `protect` respectively (evidence: project/protected_edits.go) (source: request)
- Keep declaration validation unchanged so a declaration line for `.kogen/project.yaml` whose reason names a check such as `go-test` without an allowing verb is still accepted by `ValidateProtectedEdits` (evidence: project/protected_edits.go) (source: request)
- Keep all permission rules and command-strength checks unchanged, including refusing commands that do nothing, swallow errors or skip work when the reason names the check and says `replace` (evidence: project/protected_edits.go) (source: request)

## Source comparison
- Request problem example `.kogen/project.yaml: check go-test must keep its name and command`: preserved as the prefix of the check refusal, followed by the reason guidance.
- Request need 1 (check refusal says reason must name the check and say replaced or removed): addressed in `configEditProblems` in `project/protected_edits.go` and verified by Acceptance scenario 1.
- Request need 2 (same help for setup, fix and protect): addressed in `configEditProblems` in `project/protected_edits.go` and verified by Acceptance scenario 2.
- Request need 3 (declaration naming a check without a verb still accepted): preserved in `ValidateProtectedEdits` and verified by Acceptance scenario 1.
- Request need 4 (what is allowed/refused does not change, no check gets weaker): preserved in `configEditProblems` and verified by Acceptance scenario 3.

## Tests
- Changed check command refusal names the check and says the reason must name it and include `remove`, `delete`, `retire`, `drop` and `replace`: update `TestCheckProtectedEditsIntegrity` in `project/protected_edits_test.go` (unit)
- Removed `setup`, `fix` and `protect` refusals each tell the reader the reason must name the matching key: update `TestCheckProtectedEditsIntegrity` in `project/protected_edits_test.go` (unit)
- Declaration line for `.kogen/project.yaml` naming a check without an allowing verb is still accepted by validation: `TestProtectedEditsParsingAndValidation` in `project/protected_edits_test.go` (unit)
- Replacing a check command with a reason naming the check and `replace` is still accepted for a valid command and still refused for commands that do nothing, swallow errors or skip work: `TestCheckProtectedEditsIntegrity` in `project/protected_edits_test.go` (unit)

## Proof size
`project.CheckProtectedEdits` and `project.ValidateProtectedEdits` are Go library functions with no CLI entry point in this repository, so `features/steps/protected-check-refusal-says-how__driver/main.go` compiles and invokes them directly over JSON stdin/stdout.

## Feasibility
- none
