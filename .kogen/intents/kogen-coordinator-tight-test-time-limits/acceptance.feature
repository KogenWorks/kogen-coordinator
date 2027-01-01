# "Keep every behaviour check (timeout error type, message text, redacted secrets)."
# model: none — one constant in a test file; no state, order or concurrency changes.
# A loaded host is reproduced by suspending the compiled git test binary (SIGSTOP, then SIGCONT)
# while one of its hanging commands is running.
Feature: The git package's time bound tolerates a loaded host and still catches a hang

  # Acceptance 1
  Scenario: Several seconds of scheduling delay on every hanging command do not fail the git tests
    When kogen-coordinator-tight-test-time-limits: the git tests run with every hanging command delayed by 5 seconds
    Then kogen-coordinator-tight-test-time-limits: at least 5 hanging commands were delayed
    And kogen-coordinator-tight-test-time-limits: the git tests pass

  # Acceptance 2
  Scenario: A delay beyond a minute still fails the git tests well before 600 seconds
    When kogen-coordinator-tight-test-time-limits: the git tests run with the first hanging command delayed by 65 seconds
    Then kogen-coordinator-tight-test-time-limits: the git tests fail on an upper bound below 600 seconds

  # Acceptance 2
  Scenario: A hanging git command is stopped and the error names it
    Given coord-git-command-deadline: the command bound is 1500 ms and the commit bound is 1500 ms
    And coord-git-command-deadline: a repository whose git first on PATH "hangs only in the cat-file blob stream"
    When coord-git-command-deadline: I materialize the HEAD tree
    Then coord-git-command-deadline: the error is "git cat-file --batch timed out after 1.5s"
    And coord-git-command-deadline: no process of the hanging fake or hook remains

  # Acceptance 3
  # That the existing assertions remain intact cannot be run as a scenario; it is left to review of the diff.
  Scenario: The whole Go test suite passes
    When kogen-coordinator-tight-test-time-limits: all Go tests run
    Then kogen-coordinator-tight-test-time-limits: all Go tests pass
