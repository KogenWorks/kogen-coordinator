# Default claude code builds to low effort

Slug: default-claude-code-builds-to-low-effort
Model: not applicable — the request is the whole contract
Acceptance:

## Feasibility

- none

## Source comparison

- addressed: the request below is the whole contract, quoted unchanged.

## Request

### default-claude-code-builds-to-low-effort
Depends-on: kogen-executor/0871d6f4-7d6e-4742-b939-0ec176af87e9

### Problem

A project on the claude-code route with no lineup file builds at medium effort. Lab experiment builder-prompt-climb-20261224 measured the short brief with low effort as cheaper with no lost task.

### Need

Fetch branch `lab/passed-results` (one commit on 92cef9799612c62818ef46056ce0df59d2ee9926, root tree `bac814ab4a7eb8c269ced548965b6d2ea539383f`) and apply its changes to the working tree, uncommitted, with `git diff --binary 92cef9799612c62818ef46056ce0df59d2ee9926 FETCH_HEAD | git apply`; write nothing else. The commit makes the default build role of the claude-code route use low effort and updates the two route tests. It changes `project/route.go` and `project/route_test.go`.

Unchanged: shape and review effort, the other routes, and any project's own lineup file. Earlier Intents are history; the unit tests stay green.

Evidence: Lab experiment builder-prompt-climb-20261224 (product kogen), step confirm-whole-build: one whole Build per task of the built change landed all 5 tasks, each Build session cheaper than the stored stock session (4 small tasks 0.396 USD against 0.748).

### Acceptance

Fails on main and passes after, run from the repository root.

```sh
grep -qF 'buildEffort = "low"' project/route.go
```


Landed prerequisites:
kogen-executor/0871d6f4-7d6e-4742-b939-0ec176af87e9 d7e84bfc52249d63631bb26eb4880f34738fb0a9
