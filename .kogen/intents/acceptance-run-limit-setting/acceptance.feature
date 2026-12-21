Feature: Configure the acceptance command timeout in project.yaml

  Scenario: Omitting acceptance timeout yields the default 30-minute limit and keeps other fields unchanged
    Given acceptance-run-limit-setting: a temporary project with configuration:
      """
      version: 1
      commands:
        setup: [deps-get, npm-install]
        fix: [fmt-fix]
        checks: [{name: unit, run: run-unit}, {name: lint, run: run-lint}]
        acceptance:
          run: npx cucumber --format message:$KOGEN_ACCEPTANCE_REPORT
          steps_dir: features/steps/
      protect: [".credo.exs", "config/**/*.yaml"]
      """
    When acceptance-run-limit-setting: ParseConfig and LoadConfig read the project configuration
    Then acceptance-run-limit-setting: both loaders return an Acceptance limit of "30m" not marked explicit
    And acceptance-run-limit-setting: both loaders keep run, steps_dir, setup, fix, checks, protect and default models unchanged

  Scenario Outline: Explicit positive acceptance timeout durations are parsed and marked explicit
    Given acceptance-run-limit-setting: a temporary project with configuration:
      """
      version: 1
      commands:
        acceptance:
          run: echo ok
          steps_dir: features/steps
          <timeout_line>
      """
    When acceptance-run-limit-setting: ParseConfig and LoadConfig read the project configuration
    Then acceptance-run-limit-setting: both loaders return an Acceptance limit of "<duration>" marked explicit

    Examples:
      | timeout_line | duration |
      | timeout: 45m | 45m      |
      | timeout: 90s | 90s      |
      | timeout: 2h  | 2h       |

  Scenario: Explicit none disables the acceptance limit and differs from the default
    Given acceptance-run-limit-setting: a temporary project with configuration:
      """
      version: 1
      commands:
        acceptance:
          run: echo ok
          steps_dir: features/steps
          timeout: none
      """
    When acceptance-run-limit-setting: ParseConfig and LoadConfig read the project configuration
    Then acceptance-run-limit-setting: both loaders return no Acceptance limit marked explicit and distinct from the default

  Scenario Outline: Invalid acceptance timeout values are refused with line number and guidance
    Given acceptance-run-limit-setting: a temporary project with configuration:
      """
      version: 1
      commands:
        acceptance:
          run: echo ok
          <timeout_line>
      """
    When acceptance-run-limit-setting: ParseConfig and LoadConfig read the project configuration
    Then acceptance-run-limit-setting: both loaders refuse the configuration with "environment/project_config_invalid", exit 3, line 5, and a message naming "acceptance.timeout" and the accepted forms

    Examples:
      | case        | timeout_line     |
      | zero        | timeout: 0m      |
      | negative    | timeout: -5m     |
      | no unit     | timeout: 30      |
      | bad unit    | timeout: 5 weeks |
      | empty value | timeout:         |
