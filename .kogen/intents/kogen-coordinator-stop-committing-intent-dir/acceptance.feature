# model: none — stateless commit message construction and path exclusion with no ordering or concurrency
Feature: Stop reading and committing .kogen/intents/<slug>/

  Scenario: Commit and CheckCommitMsg do not read Closes from .kogen/intents/<slug>/intent.md
    When stop-committing-intent-dir: commit runs with Closes only in .kogen/intents/add-app/intent.md
    Then stop-committing-intent-dir: the commit message is "Add the app\n\nKogen-Intent: add-app\n\n"
    When stop-committing-intent-dir: check-commit-msg runs with Closes only in .kogen/intents/add-app/intent.md
    Then stop-committing-intent-dir: the commit-msg hook sees "Add the app\n\nKogen-Intent: add-app\n"

  Scenario: CommitPaths does not stage or commit files under .kogen/intents/<slug>/
    When stop-committing-intent-dir: commit-paths runs for ".kogen" with ".kogen/intents/add-app/intent.md" present
    Then stop-committing-intent-dir: the committed paths are only ".kogen/project.yaml"
    And stop-committing-intent-dir: the index has no staged paths

  Scenario: Commit emits Closes trailer when supplied through CommitSpec.Intent
    When stop-committing-intent-dir: commit runs with Closes "org/caller#42" in caller Intent and "org/disk#9" on disk
    Then stop-committing-intent-dir: the commit message is "Add the app\n\nCloses org/caller#42\n\nKogen-Intent: add-app\n\n"

  Scenario: Full Go test suite passes
    When stop-committing-intent-dir: go test ./... runs
    Then stop-committing-intent-dir: go test ./... succeeds
