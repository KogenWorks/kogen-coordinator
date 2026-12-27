Feature: Living behavioral specification checked by every Build
  This feature verifies that the living behavioral specification under spec/
  is present and executable offline, rejects invalid specification inputs,
  keeps writes out of the checkout when HOME is empty, and is registered as
  the spec check in .kogen/project.yaml.

  Scenario: Executable spec script passes offline
    Given living-spec-checked-by-every-build: the repository checkout is ready
    When living-spec-checked-by-every-build: the following shell command runs
      """
      test -x spec/check.sh && sh spec/check.sh
      """
    Then living-spec-checked-by-every-build: the command succeeds with exit status 0

  Scenario: Routing model and traces are present
    Given living-spec-checked-by-every-build: the repository checkout is ready
    When living-spec-checked-by-every-build: the following shell command runs
      """
      test -f spec/model/route.qnt && test -f spec/model/traces/route.json
      """
    Then living-spec-checked-by-every-build: the command succeeds with exit status 0

  Scenario: All 63 feature scenarios and outlines are present
    Given living-spec-checked-by-every-build: the repository checkout is ready
    When living-spec-checked-by-every-build: the following shell command runs
      """
      test "$(cat spec/features/*.feature | grep -c '^  Scenario')" -eq 63
      """
    Then living-spec-checked-by-every-build: the command succeeds with exit status 0

  Scenario: Four prose files and README are present
    Given living-spec-checked-by-every-build: the repository checkout is ready
    When living-spec-checked-by-every-build: the following shell command runs
      """
      test "$(ls spec/prose/*.md | wc -l)" -eq 4
      """
    Then living-spec-checked-by-every-build: the command succeeds with exit status 0
    And living-spec-checked-by-every-build: the file "spec/README.md" exists

  Scenario: Project configuration registers the spec check
    Given living-spec-checked-by-every-build: the repository checkout is ready
    When living-spec-checked-by-every-build: the following shell command runs
      """
      grep -A1 'name: spec' .kogen/project.yaml | grep -q "run: 'sh spec/check.sh'"
      """
    Then living-spec-checked-by-every-build: the command succeeds with exit status 0

  Scenario: Spec runner rejects invalid specification inputs
    Given living-spec-checked-by-every-build: the repository checkout is ready
    When living-spec-checked-by-every-build: the spec runner is exercised in a temporary copy against each fault
      | fault                      |
      | promise without a scenario |
      | scenario without Then      |
      | unbound step               |
      | unused binding             |
      | broken assertion           |
    Then living-spec-checked-by-every-build: the unmutated spec runner passes and every fault causes a nonzero exit

  Scenario: Spec runner writes only under its temporary folder when HOME is empty
    Given living-spec-checked-by-every-build: the repository checkout is ready
    When living-spec-checked-by-every-build: the spec runner executes with an empty HOME
    Then living-spec-checked-by-every-build: the command succeeds with exit status 0
    And living-spec-checked-by-every-build: no files in the repository checkout were added, changed or removed
