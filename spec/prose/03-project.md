# Configuration

- CFG-1 A repository without `.kogen/project.yaml` is `environment/not_initialized`.
- CFG-2 A host-local check replaces the command of the committed check with its name and keeps the committed order.
- CFG-3 A host-local check the committed file does not name is an error.
- CFG-4 A role in a later models file replaces that whole role: no provider, model, effort, base URL or executor is carried over, a role the file does not name is kept, and a role without both model and effort is refused.
- CFG-5 A `models` key in `.kogen/project.yaml` is refused.

# Protected paths and approvals

- PRT-1 A protect entry matches with `**/`, `**`, `*`, `?` and folder prefixes, and `*` does not cross a folder.
- PRT-2 Unsupported syntax is reported as `lint` and an entry matching nothing as `warning`.
- PRT-3 The baseline lists the Intent files, the project configuration and the protected files.
- PRT-4 The approval hash ignores listing order and changes when a listed file changes or disappears.
- PRT-5 A written approval reads back equal, and one that records another slug is refused.

# Intent stages

- STG-1 A valid `## Stages` plan is read in order, and no plan is not an error.
- STG-2 A plan with one stage, a repeated id, an extra field, an empty check or a second section is refused, and so is any other `## Stages` section that is not one `json` fence holding `version` 1 and `stages`, each with `id`, `title`, `goal` and `checks` of the right type, none blank. The Intent check reports the refusal.
