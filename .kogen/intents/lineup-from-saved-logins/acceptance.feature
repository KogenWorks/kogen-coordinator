Feature: Pick lineup from saved logins without models file
  This feature verifies that project.LoadConfig picks all three model roles from
  Kogen's saved logins or agy on PATH when neither .kogen/models.yaml nor
  .kogen/local/models.yaml exists, reports the choice once on session progress,
  refuses cleanly when no route is available, and leaves existing models-file
  behaviour unchanged.

  Scenario: Only the claude-code token saved with no models file
    Given lineup-from-saved-logins: a temp repo with a minimal project config and no models files
    And lineup-from-saved-logins: a temp home with saved logins "claude-code"
    When lineup-from-saved-logins: LoadConfig loads the project with the session
    Then lineup-from-saved-logins: the loaded roles match:
      | role   | provider | executor    | model             | effort |
      | shape  |          | claude-code | claude-sonnet-5-5 | high   |
      | build  |          | claude-code | claude-sonnet-5-5 | medium |
      | review |          | claude-code | claude-sonnet-5-5 | high   |
    And lineup-from-saved-logins: the session progress is exactly one line "kogen: no lineup file; using claude-code (only saved login)"
    And lineup-from-saved-logins: no lineup file is written to the repo

  Scenario: Only the chatgpt login saved with no models file
    Given lineup-from-saved-logins: a temp repo with a minimal project config and no models files
    And lineup-from-saved-logins: a temp home with saved logins "chatgpt"
    When lineup-from-saved-logins: LoadConfig loads the project with the session
    Then lineup-from-saved-logins: the loaded roles match:
      | role   | provider | executor | model         | effort |
      | shape  | chatgpt  |          | gpt-6.1-sol   | high   |
      | build  | chatgpt  |          | gpt-6.1-sol   | medium |
      | review | chatgpt  |          | gpt-6.1-terra | medium |
    And lineup-from-saved-logins: the session progress is exactly one line "kogen: no lineup file; using chatgpt (only saved login)"

  Scenario: Two routes saved with no KOGEN_INIT_ROUTE chooses first in catalog order
    Given lineup-from-saved-logins: a temp repo with a minimal project config and no models files
    And lineup-from-saved-logins: a temp home with saved logins "anthropic,claude-code"
    When lineup-from-saved-logins: LoadConfig loads the project with the session
    Then lineup-from-saved-logins: the loaded roles match:
      | role   | provider  | executor | model           | effort |
      | shape  | anthropic |          | claude-opus-5-5 | high   |
      | build  | anthropic |          | claude-opus-5-5 | medium |
      | review | anthropic |          | claude-opus-5-5 | high   |
    And lineup-from-saved-logins: the session progress is exactly one line "kogen: no lineup file; using anthropic (first of anthropic, claude-code saved logins; pin one in .kogen/models.yaml)"

  Scenario: KOGEN_INIT_ROUTE selects the second saved route
    Given lineup-from-saved-logins: a temp repo with a minimal project config and no models files
    And lineup-from-saved-logins: a temp home with saved logins "anthropic,claude-code"
    And lineup-from-saved-logins: KOGEN_INIT_ROUTE is set to "claude-code"
    When lineup-from-saved-logins: LoadConfig loads the project with the session
    Then lineup-from-saved-logins: the loaded roles match:
      | role   | provider | executor    | model             | effort |
      | shape  |          | claude-code | claude-sonnet-5-5 | high   |
      | build  |          | claude-code | claude-sonnet-5-5 | medium |
      | review |          | claude-code | claude-sonnet-5-5 | high   |
    And lineup-from-saved-logins: the session progress is exactly one line "kogen: no lineup file; using claude-code (KOGEN_INIT_ROUTE)"

  Scenario: KOGEN_INIT_ROUTE naming an unsaved route is refused
    Given lineup-from-saved-logins: a temp repo with a minimal project config and no models files
    And lineup-from-saved-logins: a temp home with saved logins "anthropic,claude-code"
    And lineup-from-saved-logins: KOGEN_INIT_ROUTE is set to "supergrok"
    When lineup-from-saved-logins: LoadConfig loads the project with the session
    Then lineup-from-saved-logins: LoadConfig refuses with class "provider" reason "selection_required" exit 4 mentioning "anthropic,claude-code"
    And lineup-from-saved-logins: the session progress is empty

  Scenario: No saved login with agy on PATH selects the antigravity route
    Given lineup-from-saved-logins: a temp repo with a minimal project config and no models files
    And lineup-from-saved-logins: a temp home with no saved logins
    And lineup-from-saved-logins: a fake agy executable on PATH
    When lineup-from-saved-logins: LoadConfig loads the project with the session
    Then lineup-from-saved-logins: the loaded roles match:
      | role   | provider | executor    | model         | effort |
      | shape  |          | antigravity | gemini-4-neon | high   |
      | build  |          | antigravity | gemini-4-neon | medium |
      | review |          | antigravity | gemini-4-neon | high   |
    And lineup-from-saved-logins: the session progress is exactly one line "kogen: no lineup file; using antigravity (no saved login; agy found on PATH)"
    And lineup-from-saved-logins: the fake agy executable was not run

  Scenario: A saved login wins over agy on PATH
    Given lineup-from-saved-logins: a temp repo with a minimal project config and no models files
    And lineup-from-saved-logins: a temp home with saved logins "claude-code"
    And lineup-from-saved-logins: a fake agy executable on PATH
    When lineup-from-saved-logins: LoadConfig loads the project with the session
    Then lineup-from-saved-logins: the loaded roles match:
      | role   | provider | executor    | model             | effort |
      | shape  |          | claude-code | claude-sonnet-5-5 | high   |
      | build  |          | claude-code | claude-sonnet-5-5 | medium |
      | review |          | claude-code | claude-sonnet-5-5 | high   |
    And lineup-from-saved-logins: the session progress is exactly one line "kogen: no lineup file; using claude-code (only saved login)"
    And lineup-from-saved-logins: the fake agy executable was not run

  Scenario: KOGEN_INIT_ROUTE antigravity without agy on PATH is refused
    Given lineup-from-saved-logins: a temp repo with a minimal project config and no models files
    And lineup-from-saved-logins: a temp home with saved logins "claude-code"
    And lineup-from-saved-logins: KOGEN_INIT_ROUTE is set to "antigravity"
    When lineup-from-saved-logins: LoadConfig loads the project with the session
    Then lineup-from-saved-logins: LoadConfig refuses with class "provider" reason "selection_required" exit 4
    And lineup-from-saved-logins: the session progress is empty

  Scenario: No saved login and no agy on PATH fails with provider login
    Given lineup-from-saved-logins: a temp repo with a minimal project config and no models files
    And lineup-from-saved-logins: a temp home with no saved logins
    When lineup-from-saved-logins: LoadConfig loads the project with the session
    Then lineup-from-saved-logins: LoadConfig refuses with class "provider" reason "login" exit 4 mentioning "chatgpt,supergrok,opencode-go,anthropic,claude-code,agy,PATH,kogen provider login"
    And lineup-from-saved-logins: the session progress is empty

  Scenario: Team models file present keeps defaults for unnamed roles and reports no route
    Given lineup-from-saved-logins: a temp repo with a minimal project config and ".kogen/models.yaml" naming only build as "anthropic" "claude-opus-5-5" "high"
    And lineup-from-saved-logins: a temp home with no saved logins
    When lineup-from-saved-logins: LoadConfig loads the project with the session
    Then lineup-from-saved-logins: the loaded roles match:
      | role   | provider  | executor | model           | effort |
      | shape  | chatgpt   |          | gpt-6.1-sol     | high   |
      | build  | anthropic |          | claude-opus-5-5 | high   |
      | review | chatgpt   |          | gpt-6.1-terra   | medium |
    And lineup-from-saved-logins: the session progress is empty

  Scenario: Local models file present keeps defaults for unnamed roles and reports no route
    Given lineup-from-saved-logins: a temp repo with a minimal project config and ".kogen/local/models.yaml" naming only build as "anthropic" "claude-opus-5-5" "high"
    And lineup-from-saved-logins: a temp home with no saved logins
    When lineup-from-saved-logins: LoadConfig loads the project with the session
    Then lineup-from-saved-logins: the loaded roles match:
      | role   | provider  | executor | model           | effort |
      | shape  | chatgpt   |          | gpt-6.1-sol     | high   |
      | build  | anthropic |          | claude-opus-5-5 | high   |
      | review | chatgpt   |          | gpt-6.1-terra   | medium |
    And lineup-from-saved-logins: the session progress is empty

  Scenario: Opencode-go saved login maps build effort to default
    Given lineup-from-saved-logins: a temp repo with a minimal project config and no models files
    And lineup-from-saved-logins: a temp home with saved logins "opencode-go"
    When lineup-from-saved-logins: LoadConfig loads the project with the session
    Then lineup-from-saved-logins: the loaded roles match:
      | role   | provider    | executor | model   | effort  |
      | shape  | opencode-go |          | kimi-k3 | high    |
      | build  | opencode-go |          | kimi-k3 | default |
      | review | opencode-go |          | kimi-k3 | high    |
    And lineup-from-saved-logins: the session progress is exactly one line "kogen: no lineup file; using opencode-go (only saved login)"
