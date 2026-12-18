# Pick lineup from saved logins without models file

Slug: lineup-from-saved-logins
Model: not applicable — LoadConfig is a stateless synchronous read and deterministic route selection that writes nothing.
Acceptance:
- .kogen/intents/lineup-from-saved-logins/acceptance.feature
- features/steps/lineup-from-saved-logins__load.js
- features/steps/lineup-from-saved-logins__driver/main.go

When a repository has neither `.kogen/models.yaml` nor `.kogen/local/models.yaml`, `project.LoadConfig(root, s)` (`project/config.go`, `applyFiles`) selects all three model roles (`shape`, `build`, `review`) at run time from Kogen's saved logins under `<home>/.kogen/credentials/` (for example `<home>/.kogen/credentials/<name>.json`) or `agy` on `PATH` when no saved login exists, instead of falling back to `DefaultModels()` (`DefaultProvider = "chatgpt"`). Nothing is written to the repository, and no network or executor probe is made.

A models file that exists (`.kogen/models.yaml` or `.kogen/local/models.yaml`) keeps today's behaviour exactly, including `DefaultModels()` for roles it does not name, and no route is read or reported. The existing `LoadConfig(root)` signature keeps working until callers in other repositories migrate.

### Route selection and role mapping

When neither models file exists and a non-nil `*sys.Session` is provided (after `.kogen/project.yaml` and `.kogen/local/checks.yaml` validate), route selection follows `kogen-setup` `setup/init_route.go` (`initSelectRoute` and `initRoute.models()`) without prompting:

1. Read `HOME` (falling back to `os.UserHomeDir()` only when `HOME` is absent from `s.Env`), `PATH`, and `KOGEN_INIT_ROUTE` from `s`.
2. If `KOGEN_INIT_ROUTE=antigravity`: select `antigravity` when an executable `agy` file is found on `PATH` (plain `PATH` lookup only, never executing `agy`); otherwise return `provider/selection_required` (exit 4).
3. Otherwise collect saved routes in `provider.Catalog()` order, skipping `openai-compatible`, keeping each provider where `provider.RequireLogin(home, [{Provider: name}])` returns `nil` (using the catalog entry's first model), followed by `claude-code` (model `claude-sonnet-5-5`) when `provider.ClaudeCodeToken(home)` is set.
4. If `KOGEN_INIT_ROUTE=<name>` is set: pick that route from the saved routes; if not among them, return `provider/selection_required` (exit 4) listing the available saved routes.
5. With no `KOGEN_INIT_ROUTE`:
   - One saved route: pick it with reason `only saved login`.
   - Multiple saved routes: pick the first in the order above (no prompt) with reason `first of <a, b> saved logins; pin one in .kogen/models.yaml`.
   - No saved route: if `agy` is executable on `PATH`, pick `antigravity` with reason `no saved login; agy found on PATH`. A saved login always wins over `agy`.
   - No saved route and no `agy` on `PATH`: return one `provider/login` error (exit 4) naming what was checked (every catalog provider except `openai-compatible`, a saved `claude-code` token, and `agy` on `PATH`) and the sign-in command `kogen provider login <name>`, reusing the lines of `initLoginRouteLines`.
6. Role mapping matches `initRoute.models()`:
   - `chatgpt`: `DefaultModels()` (`DefaultProvider = "chatgpt"`, `shape`: `gpt-6.1-sol` `high`, `build`: `gpt-6.1-sol` `medium`, `review`: `gpt-6.1-terra` `medium`).
   - Any other catalog provider: its first catalog model, effort `high` for `shape` and `review`, `medium` for `build` (`default` for `opencode-go` `build`), with `Provider` set and `Executor` empty.
   - `claude-code`: `Executor: "claude-code"`, empty `Provider`, model `claude-sonnet-5-5`, effort `high` for `shape` and `review`, `medium` for `build`.
   - `antigravity`: `Executor: "antigravity"`, empty `Provider`, model `gemini-4-neon`, effort `high` for `shape` and `review`, `medium` for `build`.
7. Report the chosen route once on the session progress channel (`s.Progress`): `kogen: no lineup file; using <route> (<why>)`, where `<why>` is one of `only saved login`, `first of <a, b> saved logins; pin one in .kogen/models.yaml`, `KOGEN_INIT_ROUTE`, or `no saved login; agy found on PATH`. Emit no progress line on error.

### Follow-up callers in other repositories (Build notes)

The old one-argument `project.LoadConfig(root)` signature stays working for non-run callers in this repository (`project/protected_changes.go`, `project/provenance.go`) and for callers in other repositories until they migrate to pass `*sys.Session`:
- `kogen`: `cli/readiness`, `cli/credential_states`, `cli/native`
- `kogen-shaping`: `shape/*`
- `kogen-setup`: `setup/init.go`

## Decisions
- Keep project.LoadConfig(root string) compatible for existing callers by adding an optional trailing *sys.Session parameter LoadConfig(root string, session ...*sys.Session) (*Config, error); runtime route selection runs only when a non-nil session is provided and neither .kogen/models.yaml nor .kogen/local/models.yaml exists (decision: D1, round 1) (constraint: Callers without a session (LoadConfig(root)) keep DefaultModels() when neither models file exists) (constraint: Runtime route selection reads HOME, PATH and KOGEN_INIT_ROUTE from the session environment and writes progress through Session.Progress) (evidence: project/config.go; project/protected_changes.go; project/provenance.go; contract/config_test.go) (source: request)
- Evaluate saved logins in provider.Catalog() order (skipping openai-compatible) via provider.RequireLogin, then claude-code via provider.ClaudeCodeToken, and fall back to antigravity only when no saved login exists and agy is executable on the session PATH without executing agy (decision: D5, round 1) (constraint: Use fixture files <home>/.kogen/credentials/<name>.json as {"provider":"<name>","api_key":"fixture"}) (constraint: Never execute agy or make network calls during LoadConfig) (evidence: go.mod) (assumption: kogen-loop provider.Catalog order (chatgpt, supergrok, opencode-go, anthropic, openai-compatible) was inspected in the pinned kogen-loop module) (revises: D2 because align fixture constraint with the request requirement) (source: request)
- When either .kogen/models.yaml or .kogen/local/models.yaml exists, keep existing file precedence and DefaultModels() fallback for unnamed roles, read no credentials or agy PATH entry, and emit no route-selection progress line (decision: D3, round 1) (constraint: Never write or modify any file in the repository during LoadConfig) (evidence: project/config.go; project/models.go; contract/models_test.go) (source: request)
- Report the chosen route once on the session progress channel as kogen: no lineup file; using <route> (<why>) on success, and on missing routes return provider/login (exit 4) naming every catalog provider except openai-compatible, the claude-code token, agy on PATH, and kogen provider login <name> (decision: D4, round 1) (constraint: Emit no progress line when LoadConfig returns an error) (constraint: Invalid or unavailable KOGEN_INIT_ROUTE returns provider/selection_required (exit 4)) (evidence: project/config.go; consumes/kogen-loop/README.md) (source: request)

## Source comparison
- Addressed: runtime route selection in `project.LoadConfig` (`applyFiles`) when neither `.kogen/models.yaml` nor `.kogen/local/models.yaml` exists, using `provider.Catalog()`, `provider.RequireLogin(home, [{Provider: name}])`, `provider.ClaudeCodeToken`, `KOGEN_INIT_ROUTE`, and `agy` on `PATH`.
- Addressed: exact role mappings matching `setup/init_route.go` `initRoute.models()` (`chatgpt` -> `DefaultModels()` with `DefaultProvider = "chatgpt"`, `claude-code` -> `claude-sonnet-5-5`, `antigravity` -> `gemini-4-neon`, `opencode-go` build effort `default`, other catalog providers `high`/`medium`/`high`).
- Addressed: single progress line `kogen: no lineup file; using <route> (<why>)` with the four exact `<why>` strings, `provider/selection_required` (exit 4) for invalid/unavailable `KOGEN_INIT_ROUTE`, and `provider/login` (exit 4) naming catalog logins, `claude-code`, `agy` on `PATH`, and `kogen provider login <name>`, reusing the lines of `initLoginRouteLines`.
- Addressed: signature compatibility via optional `*sys.Session` parameter and Build notes listing cross-repo callers (`kogen: cli/readiness, cli/credential_states, cli/native; kogen-shaping: shape/*; kogen-setup: setup/init.go`).
- Addressed: acceptance uses a temp home with fixture files `<home>/.kogen/credentials/<name>.json` as `{"provider":"<name>","api_key":"fixture"}` and a temp repo with a minimal `.kogen/project.yaml`.
- Preserved unchanged: models file parsing/validation, file precedence, `DefaultModels()`, `kogen init` (out of scope), no file writes, no network or `agy` sign-in probes.

## Tests
- Runtime route selection from saved logins, KOGEN_INIT_ROUTE, and agy on PATH when no models file exists: table-driven tests in project/route_test.go exercising LoadConfig with a temp home, session environment, and progress buffer (integration)
- Role mapping parity with initRoute.models() for chatgpt, catalog providers, opencode-go, claude-code, and antigravity: table-driven role mapping tests in project/route_test.go (unit)
- Missing saved login and absent agy returns provider/login exit 4 naming checked routes and login command without network or executor calls: negative test cases in project/route_test.go (integration)
- Existing team or local models file bypasses runtime route selection and preserves DefaultModels for unnamed roles: control test cases in project/route_test.go and existing LoadConfig tests in project/config_test.go and contract/config_test.go (regression)
- End-to-end LoadConfig route selection, progress output, refusal diagnostics, and models-file bypass: acceptance scenarios in .kogen/intents/lineup-from-saved-logins/acceptance.feature (scenario)

## Feasibility
- none
