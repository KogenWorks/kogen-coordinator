Feature: Build lock

  @LCK-1
  Scenario: A held lock
    Given a lock held by this process
    When a second owner acquires it
    Then the second owner is told it is held by this process
    And releasing the second owner leaves the lock held

  @LCK-2
  Scenario: Release
    Given a lock held by this process
    When the owner releases it
    Then a new owner acquires it

  @LCK-3
  Scenario: Observing
    Given a free lock path with no file
    When someone asks whether it is held
    Then it is not held and a new owner acquires it
    And asking about a held lock leaves it held

  @LCK-4
  Scenario: Killed owner
    Given a lock held by another process
    When that process is killed
    Then a new owner acquires it

  @LCK-5
  Scenario: Stale pid file
    Given a pid file of a process that has ended
    When a new owner acquires it
    Then the lock is taken as a removed stale lock

  @LCK-6
  Scenario: Second Build
    Given a repository whose Build lock is held
    When a Build acquires it
    Then the refusal is "environment/build_running"
