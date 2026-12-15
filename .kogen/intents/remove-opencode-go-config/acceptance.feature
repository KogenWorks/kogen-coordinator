Feature: Remove OpenCode Go from project provider configuration
  Scenario: Preserve the other providers and advertise only supported selections
    Given remove-opencode-go-config: separate temporary projects with these team build selections:
      | provider            | model                      | effort | base_url                |
      | chatgpt             | Acme/preview:next          | high   |                         |
      | supergrok           | Acme/preview:next          | high   |                         |
      | anthropic           | Acme/preview:next          | high   |                         |
      | openai-compatible   | Acme/preview:next          | high   | http://localhost:8000/v1 |
      | messages-compatible | Acme/preview:next          | high   | http://localhost:8000/v1 |
    When remove-opencode-go-config: both configuration loaders read the projects
    Then remove-opencode-go-config: both loaders return each selection unchanged
    And remove-opencode-go-config: the advertised providers are exactly those in the table, in order

  Scenario Outline: Refuse the removed provider in team and host-local roles without substitution
    Given remove-opencode-go-config: a temporary project with these role selections for "<role>":
      | file                     | provider         | model   | effort |
      | .kogen/models.yaml       | <team_provider>  | kimi-k3 | high   |
      | .kogen/local/models.yaml | <local_provider> | kimi-k3 | high   |
    When remove-opencode-go-config: both configuration loaders read the projects
    Then remove-opencode-go-config: both loaders refuse "opencode-go" for "<role>" at "<source>" line 2 and identify ".kogen/project.yaml" and how to fix it

    Examples:
      | role   | team_provider | local_provider | source                   |
      | shape  | opencode-go   | chatgpt        | .kogen/models.yaml       |
      | build  | opencode-go   | chatgpt        | .kogen/models.yaml       |
      | review | opencode-go   | chatgpt        | .kogen/models.yaml       |
      | shape  | chatgpt       | opencode-go    | .kogen/local/models.yaml |
      | build  | chatgpt       | opencode-go    | .kogen/local/models.yaml |
      | review | chatgpt       | opencode-go    | .kogen/local/models.yaml |

  Scenario: Refuse a stale selection in the old versioned project role block
    Given remove-opencode-go-config: a temporary project with this old project configuration:
      """
      version: 1
      models:
        build: {provider: opencode-go, model: kimi-k3, effort: high}
      """
    When remove-opencode-go-config: LoadConfig reads the old project configuration
    Then remove-opencode-go-config: LoadConfig refuses "opencode-go" for "build" at ".kogen/project.yaml" line 3 and identifies ".kogen/models.yaml" and how to fix it

  Scenario: Refuse a stale selection in the old project role block without a version
    Given remove-opencode-go-config: a temporary project with this old project configuration:
      """
      models:
        review: {provider: opencode-go, model: kimi-k3, effort: high}
      """
    When remove-opencode-go-config: LoadConfig reads the old project configuration
    Then remove-opencode-go-config: LoadConfig refuses "opencode-go" for "review" at ".kogen/project.yaml" line 2 and identifies ".kogen/models.yaml" and how to fix it
