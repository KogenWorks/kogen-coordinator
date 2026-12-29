# Run record

- REC-1 A record starts with `run_start`, ends with `run_end` and numbers its lines from 1.
- REC-2 A malformed standard event (`model_turn`, `tool_use`, `check_run`, `round`, `wait`, `allowance`) or a reserved name (empty, `run_start`, `run_end`) is refused and writes nothing, neither a line nor a part of the `run_end` summary.
- REC-3 A string over 4096 bytes is stored as its hash and size.
- REC-4 A sidecar file cannot be written outside the run folder.
- REC-5 A closed record takes no more events.
