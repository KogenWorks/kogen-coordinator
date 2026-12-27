Feature: Build commit

  @CMT-1
  Scenario: The reviewed tree lands
    Given a repository with a reviewed candidate
    When the candidate is committed
    Then HEAD holds the reviewed tree on the start commit
    And the message is the title and one "Kogen-Intent" trailer

  @CMT-2
  Scenario: A hook changes the tree
    Given a repository with a reviewed candidate
    And a "pre-commit" hook that runs "echo hook > extra.txt; git add extra.txt"
    When the candidate is committed
    Then the error is "candidate/hook_changed_commit"
    And HEAD is the start commit

  @CMT-3
  Scenario: A hook fails
    Given a repository with a reviewed candidate
    And a "pre-commit" hook that runs "echo refused; exit 1"
    When the candidate is committed
    Then the error is "environment/commit_failed"
    And HEAD is the start commit

  @CMT-4
  Scenario: The message file
    Given a repository with a reviewed candidate
    And a "pre-commit" hook that records the message file mode
    When the candidate is committed
    Then the recorded mode is "600" and the message file is gone

  @CMT-5
  Scenario: A hook removes the trailer
    Given a repository with a reviewed candidate
    And a "commit-msg" hook that runs "printf 'other\n' > \"$1\""
    When the candidate is committed
    Then the error is "candidate/hook_changed_commit"
    And HEAD is the start commit

  @CMT-6
  Scenario: A linked message file
    Given a repository with a reviewed candidate
    And the message file path is a symbolic link
    When the candidate is committed
    Then the commit fails and the link and its target are untouched
    And HEAD is the start commit

  @CMT-7
  Scenario: The message hook is tried first
    Given a repository with a reviewed candidate
    And a "commit-msg" hook that runs "exit 1"
    When the commit message is checked
    Then the error is "environment/commit_rejected"
    And HEAD is the start commit

  @CMT-8
  Scenario: A stuck hook
    Given a repository with a reviewed candidate
    And a "pre-commit" hook that runs "sleep 20"
    And a commit bound of 1 second
    When the candidate is committed
    Then the commit fails with a timeout within 10 seconds
    And HEAD is the start commit
