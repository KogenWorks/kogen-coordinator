# Studio rule snapshots

- RUL-1 A live snapshot is `advisory`, is `live` and is cached.
- RUL-2 During an outage (no answer, a 5xx, or a reply that is not a well-formed answer for the configured product and repo) the verified cache of the same workspace, product and repo is used as it was last written, as `cached` with the reason; the cache of any other scope is not. A request whose context ended is not an outage.
- RUL-3 A refused request never reads the cache.
- RUL-4 An outage without a cache is `rules/hold` or `rules/unavailable`, as configured.
- RUL-5 A missing token is refused without a request.
- RUL-6 A cache whose content no longer matches its hash is not used.
- RUL-7 A project without the rules file makes no request and writes nothing.
- RUL-8 No log line or cache holds the token.

# Run record

- REC-1 A record starts with `run_start`, ends with `run_end` and numbers its lines from 1.
- REC-2 A malformed standard event (`model_turn`, `tool_use`, `check_run`, `round`, `wait`, `allowance`) or a reserved name (empty, `run_start`, `run_end`) is refused and writes nothing, neither a line nor a part of the `run_end` summary.
- REC-3 A string over 4096 bytes is stored as its hash and size.
- REC-4 A sidecar file cannot be written outside the run folder.
- REC-5 A closed record takes no more events.
