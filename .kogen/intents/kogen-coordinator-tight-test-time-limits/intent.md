# Widen tight bound in git/deadline_test.go

Slug: kogen-coordinator-tight-test-time-limits
Model: not applicable — the request is the whole contract
Acceptance:

## Feasibility

- none

## Source comparison

- addressed: the request below is the whole contract, quoted unchanged.

## Request

### Widen tight bound in git/deadline_test.go

Slug: kogen-coordinator-tight-test-time-limits

### Problem
`git/deadline_test.go:146` (`wantWithinBound`) asserts `took <= testBound+testSlack` (`1.5s + 2s = 3.5s`) around a real git subprocess running `sleep 600`. On a loaded host, subprocess scheduling slack can exceed 2s and fail the test.

### Need
Raise `testSlack` so subprocess scheduling delay on a loaded host cannot fail `wantWithinBound`, while keeping the bound clearly below `600s` (highest safe: `60s`) to still prove the hanging git command was stopped. Keep every behaviour check (timeout error type, message text, redacted secrets).

### Acceptance
1. `wantWithinBound` callers do not fail when subprocess scheduling adds several seconds of delay.
2. The upper bound remains clearly below `600s` so a real hang fails and names the timed-out command.
3. All existing behaviour assertions remain intact and `go test ./...` passes.
