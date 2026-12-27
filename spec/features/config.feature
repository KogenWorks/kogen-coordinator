Feature: Configuration

  @CFG-1
  Scenario: Not initialized
    Given a repository without a project configuration
    When the configuration is loaded
    Then the error is "environment/not_initialized"

  @CFG-2
  Scenario: Local check command
    Given a project with checks "one" and "two"
    And a local file that runs "local-two" for check "two"
    When the configuration is loaded
    Then the checks are "one=run-one,two=local-two"

  @CFG-3
  Scenario: Unknown local check
    Given a project with checks "one" and "two"
    And a local file that runs "x" for check "three"
    When the configuration is loaded
    Then the error is "environment/project_config_invalid"

  @CFG-4
  Scenario: Whole role replacement
    Given a project with checks "one" and "two"
    And a team lineup and a local lineup for role "build"
    When the configuration is loaded
    Then role "build" is exactly the local one

  @CFG-4
  Scenario Outline: Nothing is carried over
    Given a project with checks "one" and "two"
    And a team lineup giving every role <team>
    And a local lineup giving role "<role>" <local>
    Then both loaders give that role "<provider>" "<model>" "<effort>" "<base>" "<executor>" and keep the others

    Examples:
      | team | role | local | provider | model | effort | base | executor |
      | {provider: openai-compatible, base_url: "http://team.invalid/v1", model: team-$, effort: high} | shape | {model: l, effort: low} | chatgpt | l | low | - | - |
      | {executor: claude-code, model: team-$, effort: high} | shape | {model: l, effort: low} | chatgpt | l | low | - | - |
      | {provider: anthropic, model: team-$, effort: high} | shape | {executor: claude-code, model: l, effort: low} | - | l | low | - | claude-code |
      | {provider: openai-compatible, base_url: "http://team.invalid/v1", model: team-$, effort: high} | build | {model: l, effort: low} | chatgpt | l | low | - | - |
      | {executor: claude-code, model: team-$, effort: high} | build | {model: l, effort: low} | chatgpt | l | low | - | - |
      | {provider: anthropic, model: team-$, effort: high} | build | {executor: claude-code, model: l, effort: low} | - | l | low | - | claude-code |
      | {provider: openai-compatible, base_url: "http://team.invalid/v1", model: team-$, effort: high} | review | {model: l, effort: low} | chatgpt | l | low | - | - |
      | {executor: claude-code, model: team-$, effort: high} | review | {model: l, effort: low} | chatgpt | l | low | - | - |
      | {provider: anthropic, model: team-$, effort: high} | review | {executor: claude-code, model: l, effort: low} | - | l | low | - | claude-code |
      | {provider: openai-compatible, base_url: "http://team.invalid/v1", model: team-$, effort: high} | build | {executor: antigravity, model: l, effort: low} | - | l | low | - | antigravity |
      | {provider: messages-compatible, base_url: "http://team.invalid/v1", model: team-$, effort: high} | review | {executor: claude-code, model: l, effort: low} | - | l | low | - | claude-code |
      | {provider: openai-compatible, base_url: "http://team.invalid/v1", model: team-$, effort: high} | shape | {provider: anthropic, model: l, effort: low} | anthropic | l | low | - | - |
      | {provider: openai-compatible, base_url: "http://team.invalid/v1", model: team-$, effort: high} | build | {provider: messages-compatible, base_url: "http://local.invalid/v1/", model: l, effort: low} | messages-compatible | l | low | http://local.invalid/v1 | - |
      | {provider: openai-compatible, base_url: "http://team.invalid/v1", model: team-$, effort: high} | build | {provider: openai-compatible, base_url: "http://local.invalid/v1", model: l, effort: low} | openai-compatible | l | low | http://local.invalid/v1 | - |
      | {provider: anthropic, model: team-$, effort: high} | review | {model: l, effort: low} | chatgpt | l | low | - | - |
      | {provider: anthropic, model: team-$, effort: high} | build | {executor: native, model: l, effort: low} | chatgpt | l | low | - | - |
      | {executor: claude-code, model: team-$, effort: high} | build | {executor: native, model: l, effort: low} | chatgpt | l | low | - | - |
      | {executor: antigravity, model: team-$, effort: high} | shape | {provider: supergrok, model: l, effort: low} | supergrok | l | low | - | - |
      | {executor: claude-code, model: team-$, effort: high} | review | {executor: antigravity, model: l, effort: low} | - | l | low | - | antigravity |
      | {provider: messages-compatible, base_url: "http://team.invalid/v1", model: team-$, effort: high} | build | {model: l, effort: ""} | chatgpt | l | - | - | - |

  @CFG-4
  Scenario Outline: A partial role is not merged
    Given a project with checks "one" and "two"
    And a team lineup giving every role <team>
    And a local lineup giving role "build" <local>
    Then both loaders refuse the lineups

    Examples:
      | team | local |
      | {provider: openai-compatible, base_url: "http://team.invalid/v1", model: team-$, effort: high} | {} |
      | {provider: openai-compatible, base_url: "http://team.invalid/v1", model: team-$, effort: high} | {model: l} |
      | {provider: openai-compatible, base_url: "http://team.invalid/v1", model: team-$, effort: high} | {effort: low} |
      | {provider: openai-compatible, base_url: "http://team.invalid/v1", model: team-$, effort: high} | {provider: anthropic} |
      | {provider: openai-compatible, base_url: "http://team.invalid/v1", model: team-$, effort: high} | {base_url: "http://local.invalid/v1"} |
      | {provider: openai-compatible, base_url: "http://team.invalid/v1", model: team-$, effort: high} | {executor: claude-code} |
      | {provider: openai-compatible, base_url: "http://team.invalid/v1", model: team-$, effort: high} | {executor: claude-code, model: l} |
      | {provider: openai-compatible, base_url: "http://team.invalid/v1", model: team-$, effort: high} | {executor: native, effort: low} |
      | {provider: openai-compatible, base_url: "http://team.invalid/v1", model: team-$, effort: high} | {provider: openai-compatible, model: l, effort: low} |
      | {provider: openai-compatible, base_url: "http://team.invalid/v1", model: team-$, effort: high} | null |
      | {executor: claude-code, model: team-$, effort: high} | {} |
      | {executor: claude-code, model: team-$, effort: high} | {model: l} |
      | {executor: claude-code, model: team-$, effort: high} | {effort: low} |
      | {executor: claude-code, model: team-$, effort: high} | {provider: anthropic} |
      | {executor: claude-code, model: team-$, effort: high} | {base_url: "http://local.invalid/v1"} |
      | {executor: claude-code, model: team-$, effort: high} | {executor: claude-code} |
      | {executor: claude-code, model: team-$, effort: high} | {executor: claude-code, model: l} |
      | {executor: claude-code, model: team-$, effort: high} | {executor: native, effort: low} |
      | {executor: claude-code, model: team-$, effort: high} | {provider: openai-compatible, model: l, effort: low} |
      | {executor: claude-code, model: team-$, effort: high} | null |

  @CFG-5
  Scenario: Models in the project file
    Given a project file with a models key
    When the configuration is loaded
    Then the error is "environment/project_config_invalid"
