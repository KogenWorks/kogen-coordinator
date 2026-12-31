Feature: Run artifacts stay out of commits and snapshots
  This feature covers .kogen/runs/ both when Git ignores it and when it does not.

  Scenario: The candidate tree and its commit leave out run artifacts
    When coordinator-spec-only-exclude-runs-v4: the candidate operation runs with visible run artifacts
    Then coordinator-spec-only-exclude-runs-v4: the visible observation is:
      """
      {"changed":[".kogen/runs-notes.txt","app.txt","nested/.kogen/runs/log"],"committed":[".kogen/runs-notes.txt","app.txt","nested/.kogen/runs/log"]}
      """
    When coordinator-spec-only-exclude-runs-v4: the candidate operation runs with ignored run artifacts
    Then coordinator-spec-only-exclude-runs-v4: the ignored observation is:
      """
      {"changed":[".kogen/runs-notes.txt","app.txt","nested/.kogen/runs/log"],"committed":[".kogen/runs-notes.txt","app.txt","nested/.kogen/runs/log"]}
      """

  Scenario: A run file already in history is not updated by a snapshot
    When coordinator-spec-only-exclude-runs-v4: the tracked operation runs with visible run artifacts
    Then coordinator-spec-only-exclude-runs-v4: the visible observation is:
      """
      {"changed":["app.txt"],"old":"before\n"}
      """
    When coordinator-spec-only-exclude-runs-v4: the tracked operation runs with ignored run artifacts
    Then coordinator-spec-only-exclude-runs-v4: the ignored observation is:
      """
      {"changed":["app.txt"],"old":"before\n"}
      """

  Scenario: A commit of a folder leaves out the run artifacts inside it
    When coordinator-spec-only-exclude-runs-v4: the paths operation runs with visible run artifacts
    Then coordinator-spec-only-exclude-runs-v4: the visible observation is:
      """
      {"committed":[".kogen/project.yaml"]}
      """
    When coordinator-spec-only-exclude-runs-v4: the paths operation runs with ignored run artifacts
    Then coordinator-spec-only-exclude-runs-v4: the ignored observation is:
      """
      {"committed":[".kogen/project.yaml"]}
      """

  Scenario: The baseline walk does not list run artifacts
    When coordinator-spec-only-exclude-runs-v4: the baseline operation runs with visible run artifacts
    Then coordinator-spec-only-exclude-runs-v4: the visible observation is:
      """
      {"protected":[".kogen/intents/demo/intent.md",".kogen/project.yaml",".kogen/runs-notes.txt"],"baseline":[".kogen/intents/demo/intent.md",".kogen/project.yaml",".kogen/runs-notes.txt"]}
      """
    When coordinator-spec-only-exclude-runs-v4: the baseline operation runs with ignored run artifacts
    Then coordinator-spec-only-exclude-runs-v4: the ignored observation is:
      """
      {"protected":[".kogen/intents/demo/intent.md",".kogen/project.yaml",".kogen/runs-notes.txt"],"baseline":[".kogen/intents/demo/intent.md",".kogen/project.yaml",".kogen/runs-notes.txt"]}
      """

  Scenario: Verification does not report run artifacts as mutations
    When coordinator-spec-only-exclude-runs-v4: the mutations operation runs with visible run artifacts
    Then coordinator-spec-only-exclude-runs-v4: the visible observation is:
      """
      {"mutations":[".kogen/runs-notes.txt","app.txt"]}
      """

  Scenario Outline: The behaviour of a retired scenario file is still checked
    When coordinator-spec-only-exclude-runs-v4: the tests "<tests>" run in "<packages>"
    Then coordinator-spec-only-exclude-runs-v4: each of those tests passes

    Examples:
      | owner                                        | packages             | tests |
      | allow-intent-protected-file-edits            | ./project ./contract | TestProtectedEditsParsingAndValidation TestCheckProtectedEditsIntegrity TestApprovalOfDeclaredProtectedEdits |
      | coord-baseline-intent-walk-errors-visible    | ./project            | TestBaselineUnreadableIntentSubfolderFails TestBaselineSkipsDanglingSymlink TestBaselineWithoutIntentFiles |
      | coord-baseline-optional-files-when-present   | ./project ./contract | TestBaselineListsTeamModelsOnlyWhenPresent TestBaselineContractGolden |
      | coord-intent-wrapped-bullets                 | ./project            | TestReadIntentWrappedBullets TestCheckIntentWrappedAndMarkers |
      | coord-text-files-utf8-bom                    | ./project            | TestGherkinIgnoresOneLeadingBOM TestParseIntentIgnoresOneLeadingBOM TestParseConfigIgnoresOneLeadingBOM |
      | k-coord-intent-not-found-names-next-command  | ./project ./contract | TestCheckIntentMissingIntent TestIntentExistsAndRequireIntentDir |
      | k-coord-lint-all-problems                    | ./project            | TestCheckIntentRules |
      | kogen-coordinator-show-all-problems          | ./project            | TestGherkinReportsEveryProblem |
      | quint-spec-replay-coordinator                | ./contract           | TestReplayStatefulPaths TestReplayResolutionAndOutsideLink TestReplayCheckIdentity TestReplayEvidenceValidation TestReplayCheckpointAndToolDrift TestReplayFreshConsumer |
