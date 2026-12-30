Feature: Protected config refusals explain how to allow the edit

  This feature ensures that when a change to `.kogen/project.yaml` is refused because the approved declaration reason does not permit it, the refusal tells the reader what the reason must contain.

  Scenario: Changed check command refusal explains how to allow it
    Given protected-check-refusal-says-how: a project configuration with check "go-test", setup, fix and protect entries
    When protected-check-refusal-says-how: check "go-test" is changed to "timeout 600 go test ./..." with reason "update go-test to add a time guard"
    Then protected-check-refusal-says-how: declaration validation accepts the declaration for ".kogen/project.yaml"
    And protected-check-refusal-says-how: the refusal starts with ".kogen/project.yaml: check go-test must keep its name and command"
    And protected-check-refusal-says-how: that refusal explains that the reason must name "go-test" and use "remove", "delete", "retire", "drop" or "replace"

  Scenario: Removed setup, fix and protect refusals name their required word
    Given protected-check-refusal-says-how: a project configuration with check "go-test", setup, fix and protect entries
    When protected-check-refusal-says-how: the setup command, fix command and protect entry are removed with reason "cleanup"
    Then protected-check-refusal-says-how: the refusal for removed "commands.setup" explains that the reason must name "setup"
    And protected-check-refusal-says-how: the refusal for removed "commands.fix" explains that the reason must name "fix"
    And protected-check-refusal-says-how: the refusal for removed "protect" explains that the reason must name "protect"

  Scenario: Replacing a check command with a valid reason still rejects weak commands
    Given protected-check-refusal-says-how: a project configuration with check "go-test", setup, fix and protect entries
    When protected-check-refusal-says-how: check "go-test" is changed to "timeout 600 go test ./..." with reason "replace go-test with a time guard"
    Then protected-check-refusal-says-how: the integrity check accepts the change
    When protected-check-refusal-says-how: check "go-test" is changed to "true" with reason "replace go-test with a new command"
    Then protected-check-refusal-says-how: the integrity check refuses the change mentioning "does nothing"
    When protected-check-refusal-says-how: check "go-test" is changed to "go test ./... || true" with reason "replace go-test with a new command"
    Then protected-check-refusal-says-how: the integrity check refuses the change mentioning "swallows errors"
    When protected-check-refusal-says-how: check "go-test" is changed to "go test -skip TestSlow ./..." with reason "replace go-test with a new command"
    Then protected-check-refusal-says-how: the integrity check refuses the change mentioning "skips work"
