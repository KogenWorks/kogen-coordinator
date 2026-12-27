# Routing

- RTE-1 The order of verify, review and commit, and where a stopped Build continues, follow the model in `../model/route.qnt`.
- RTE-2 A red candidate is never reviewed or committed; its feedback goes back to the caller.
- RTE-3 Three drifted approvals end a cycle with an error and no further verification.
- RTE-4 A cancelled context starts no further step.
- RTE-5 An unrecognized resume stage is refused, naming it, before any step runs.
- RTE-6 Only the verification after an implementer round is marked as a builder pass.
