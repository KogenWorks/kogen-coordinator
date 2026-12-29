Feature: Pin Studio rules in knowledge and retire rules
  This feature verifies that knowledge.Prepare pins Studio rules at intake
  into shape.md, build.md, review.md, and manifest.json, keeps them fixed on
  Resume with zero studio_workflow rules calls, refreshes on a fresh checkout,
  handles empty rules and omitted Repo, fails closed on tampered files,
  changed or omitted Repo, invalid Repo, missing Studio fields, malformed or
  trailing-data replies, and token leaks, updates documentation and spec
  prose, and excludes the two historical rules Go drivers with //go:build ignore.

  Scenario: Pin Studio rules at intake, keep them on Resume, and refresh on a new checkout
    Given pin-studio-rules-in-knowledge: a stand-in Studio server serving rules r1 then flipping to r2
    When pin-studio-rules-in-knowledge: Prepare runs at intake, resumes after Studio flips to r2, and runs on a fresh checkout
    Then pin-studio-rules-in-knowledge: intake pins r1 in shape.md, build.md, review.md before Canon guidance and records repo and rules_sha256 in manifest.json
    And pin-studio-rules-in-knowledge: Resume makes zero studio_workflow rules calls and keeps r1
    And pin-studio-rules-in-knowledge: the fresh checkout pins r2

  Scenario: Pin empty Studio rules and omit Studio rules when Repo is empty
    Given pin-studio-rules-in-knowledge: a stand-in Studio server serving an empty rules list
    When pin-studio-rules-in-knowledge: Prepare runs with Repo set and then with Repo omitted
    Then pin-studio-rules-in-knowledge: empty rules record repo and the empty-array rules_sha256 without a Studio rules section
    And pin-studio-rules-in-knowledge: omitted Repo makes zero studio_workflow rules calls and omits repo and rules_sha256 from manifest.json

  Scenario: Fail closed on tampered files, changed Repo, or omitted Repo on Resume
    Given pin-studio-rules-in-knowledge: a completed r1 intake snapshot
    When pin-studio-rules-in-knowledge: Resume runs with changed Repo, omitted Repo, and a tampered phase file
    Then pin-studio-rules-in-knowledge: changed Repo, omitted Repo, and tampered phase file each fail closed on Resume

  Scenario: Fail closed on invalid Repo, missing Studio fields, malformed or trailing-data replies, and token leaks
    Given pin-studio-rules-in-knowledge: stand-in Studio refusal cases for Repo intake
    When pin-studio-rules-in-knowledge: Prepare runs against each refusal case
    Then pin-studio-rules-in-knowledge: every refusal case fails closed without publishing knowledge or leaking the token

  Scenario: Docs and spec omit retired Studio rule snapshots while keeping REC-1 and documenting Studio rules
    Given pin-studio-rules-in-knowledge: the repository checkout is ready
    When pin-studio-rules-in-knowledge: the following shell command runs
      """
      ! grep -q 'Studio rule snapshots' README.md spec/README.md && ! grep -q 'rules-api' contract/README.md && ! grep -q 'RUL-1' spec/prose/04-rules-and-record.md && grep -q 'REC-1' spec/prose/04-rules-and-record.md && grep -q 'Studio rules' knowledge/README.md
      """
    Then pin-studio-rules-in-knowledge: the command succeeds with exit status 0

  Scenario: Historical rules drivers start with go build ignore
    Given pin-studio-rules-in-knowledge: the repository checkout is ready
    When pin-studio-rules-in-knowledge: the historical rules driver main.go files are inspected
    Then pin-studio-rules-in-knowledge: both historical rules driver main.go files start with //go:build ignore before package main
