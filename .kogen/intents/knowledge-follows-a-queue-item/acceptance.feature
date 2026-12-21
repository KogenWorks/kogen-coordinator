Feature: Prepare knowledge from a Studio queue item
  This feature verifies that knowledge.Prepare can prepare product knowledge
  from a Studio queue item handoff without decision pins, writes cited and
  brand files with SHA-256 verification, shares rendered sections across
  shape.md, build.md and review.md, enforces Resume digest checks, refuses
  handoff errors and duplicate picture filenames, and preserves pin-only
  behaviour when QueueItem is empty.

  Scenario: Prepare queue item snapshot files and shared phase text
    Given knowledge-follows-a-queue-item: a stand-in Studio server with queue item "item-7"
    When knowledge-follows-a-queue-item: Prepare runs for queue item "item-7" with no pins
    Then knowledge-follows-a-queue-item: Prepare succeeds
    And knowledge-follows-a-queue-item: "cited/home.png" and "brand/kit/mark.png" exist with the stand-in bytes
    And knowledge-follows-a-queue-item: shape.md, build.md and review.md each contain the screen, direction, picture path, document body, identity.md text and brand identity

  Scenario: Refuse queue item when served picture bytes fail SHA-256 check
    Given knowledge-follows-a-queue-item: a stand-in Studio server serving mismatched bytes for "home.png"
    When knowledge-follows-a-queue-item: Prepare runs for queue item "item-7" with no pins
    Then knowledge-follows-a-queue-item: Prepare fails naming "home.png"
    And knowledge-follows-a-queue-item: no knowledge link is published

  Scenario: Refuse queue item when Studio refuses the handoff
    Given knowledge-follows-a-queue-item: a stand-in Studio server that refuses the handoff
    When knowledge-follows-a-queue-item: Prepare runs for queue item "item-7" with no pins
    Then knowledge-follows-a-queue-item: Prepare fails
    And knowledge-follows-a-queue-item: no snapshot directory or knowledge link is written

  Scenario: Refuse Resume when stand-in picture bytes change after intake
    Given knowledge-follows-a-queue-item: a stand-in Studio server that changes "home.png" bytes before Resume
    When knowledge-follows-a-queue-item: Prepare runs for queue item "item-7" and then resumes with the original digest
    Then knowledge-follows-a-queue-item: initial Prepare succeeds
    And knowledge-follows-a-queue-item: Resume fails

  Scenario: Refuse queue item when two pictures share one file name
    Given knowledge-follows-a-queue-item: a stand-in Studio server with two screens "home" and "detail" sharing picture "home.png"
    When knowledge-follows-a-queue-item: Prepare runs for queue item "item-7" with no pins
    Then knowledge-follows-a-queue-item: Prepare fails naming both "home" and "detail"
    And knowledge-follows-a-queue-item: no knowledge link is published

  Scenario: Keep existing file list for pin-only request without QueueItem
    Given knowledge-follows-a-queue-item: a stand-in Studio server with decision and asset pins
    When knowledge-follows-a-queue-item: Prepare runs without QueueItem using pins
    Then knowledge-follows-a-queue-item: Prepare succeeds
    And knowledge-follows-a-queue-item: the snapshot contains only the existing pin-mode files

  Scenario: Refuse queue item when Studio workspace, product, server or token is missing
    Given knowledge-follows-a-queue-item: a queue item request without Studio workspace, product, server or token
    When knowledge-follows-a-queue-item: Prepare runs for queue item "item-7" with no pins
    Then knowledge-follows-a-queue-item: Prepare fails
    And knowledge-follows-a-queue-item: no snapshot directory or knowledge link is written
