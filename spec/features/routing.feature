Feature: Build routing

  @RTE-1
  Scenario: Every modelled run is followed
    Given the runs of the routing model
    When each run is routed with its recorded results
    Then every run makes the modelled calls and ends the modelled way

  @RTE-2
  Scenario: A red candidate goes back
    Given a candidate whose verification is red
    When the cycle runs
    Then the calls are "verify"
    And the feedback is returned and nothing landed

  @RTE-3
  Scenario: Drift is bounded
    Given a candidate that drifts before every commit
    When the cycle runs
    Then the cycle fails after 3 commits and 3 verifications

  @RTE-4
  Scenario: Cancellation between steps
    Given a context that is cancelled during each step in turn
    When the cycle and each resume run
    Then no call follows the cancelled one

  @RTE-5
  Scenario: Unknown stage
    Given a checkpoint stage "bogus"
    When the Build resumes
    Then the resume fails naming the stage and makes no call

  @RTE-6
  Scenario: Builder pass flag
    Given a candidate that drifts once after an implementer round
    When the cycle runs
    Then the verifications were builder passes "true,false"
