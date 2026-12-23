# Find added lint silences between two trees

Slug: added-silencing-is-found-in-a-diff
Model: not applicable — the package is pure functions over texts and two fixed Git trees, with no state between calls.
Acceptance:
- .kogen/intents/added-silencing-is-found-in-a-diff/acceptance.feature
- features/steps/added-silencing-is-found-in-a-diff__silencing.js
- features/steps/added-silencing-is-found-in-a-diff__driver/main.go

Agents pass a check by adding a comment that switches it off. A new package `silencing` (`github.com/KogenAI/kogen-coordinator/silencing`) answers which silences a change adds, so that Build and Shape can give the same answer later. It is a library only: no model call, no setting, and no caller in this change.

### Exported interface

The Request names only the package; the names below are the Shaper's choice for the new code.

- `Find(file, text string) []Marker` returns the markers of one file in order. `Marker` has `Line int` (the line its comment or attribute starts on, from 1), `Tool string`, `Rule string`, `WholeFile bool` and `Text string` (the comment or attribute on one line). A comment that names two rules gives two markers. A file that is not read has none.
- `Compare(repo *git.Repo, before, after string, options Options) (Result, error)` compares two trees. `Options` has `Exclude []string` (files, or folders with everything below), `Content map[string]string` (the new content of paths, in place of the second tree's) and `Permissions []Permission`. `Result` has `Rises []Rise` and `Configs []ConfigChange`, both in a fixed order. `Rise` has `Tool`, `Rule`, `WholeFile`, `Added int` and `Files []FileRise`; `FileRise` has `Path` and `Markers []Marker`; `ConfigChange` has `Path` and `Change` (`added`, `changed` or `deleted`).
- `Permissions(text string) ([]Permission, []Mistake)` reads permissions. `Permission` has `Line int`, `Rule string` (empty for a lint configuration), `Path` and `Reason`; `Mistake` has `Line int` and `Text string`.

### Markers, by extension

- `.ex`, `.exs`: comments starting with `credo:disable-for-` in all forms, and `sobelow_skip`.
- `.go`: `nolint`, `lint:ignore`, `lint:file-ignore`, `#nosec`.
- `.swift`: `swiftlint:disable` in all forms, `swift-format-ignore`.
- `.js`, `.jsx`, `.mjs`, `.cjs`, `.ts`, `.tsx`, `.mts`, `.cts`: `eslint-disable` in all forms, `biome-ignore`, `@ts-ignore`, `@ts-expect-error`, `@ts-nocheck`. The last three never name a rule; theirs are `ts-ignore`, `ts-expect-error` and `ts-nocheck`.
- `.py`, `.pyi`: `noqa`, `type: ignore`, `pyright: ignore`, `pylint: disable`.
- `.rs`: the attributes `allow` and `expect`, outer and inner, also inside `cfg_attr`.
- `.sh`, `.bash`: `shellcheck disable`.

### Not read

Other extensions (Markdown, Gherkin, JSON, text); anything below a folder named `.kogen`, `vendor`, `third_party`, `node_modules`, `deps`, `testdata`, `_build`, `Pods` or `Carthage`; files whose first lines hold a generated-file header, `Code generated ... DO NOT EDIT` or `@generated`. A file that existed without this header and gains it is one whole-file marker with the rule `generated-header`.

### Comparison

Per tool and rule, whole-file and single-line forms apart, the markers of all changed files, deleted ones included, are counted before and after. Only the rise counts: a moved line, a renamed file, a changed reason or a switch between the next-line and previous-line form adds nothing, and a removed marker is never a finding. Another rule, or a whole-file form for a single-line one, is a rise. The result gives the number, and the files whose own count rose with line and text of the markers on added lines.

### Lint configurations

`.credo.exs`, `.sobelow-conf`, `.sobelow-skips`, `.dialyzer_ignore.exs` (Elixir); `.golangci.*`, `staticcheck.conf` (Go); `.swiftlint.yml`, `.swift-format` (Swift); `.eslintrc*`, `.eslintignore`, `eslint.config.*`, `biome.json`, `biome.jsonc` (JavaScript and TypeScript); `.flake8`, `ruff.toml`, `.ruff.toml`, `mypy.ini`, `.mypy.ini`, `.pylintrc`, `pyrightconfig.json` (Python); `clippy.toml`, `.clippy.toml` (Rust); `.shellcheckrc` (shell), in any folder that is read. Each added, changed or deleted one is named; an added one counts only if the first tree already has a file of that tool's language.

### Permissions

A permission is a line of its own, outside code blocks and HTML comments:

- `This change silences RULE in PATH: REASON.`
- `This change edits the lint configuration PATH: REASON.`

RULE is a rule as above, never `*`. PATH is one exact file, also at the root. REASON is not empty. A line that starts like a permission without this form is returned as a mistake with its line number. A permission covers its rule in its file, or its configuration file, and nothing else: that file is left out of the count of that rule, and the rest is compared as above.

### Documentation

`README.md` lists the package under Packages. The contract suite gets a test of its interface, and `contract/README.md` names it, also where it lists the packages the suite imports. The package's documentation says what it does not cover: lint sections in shared manifests such as `pyproject.toml` or `package.json`, other languages, `@dialyzer` and `@sobelow_skip` attributes, and skipped tests.

## Decisions
- Add package silencing with the functions Find, Compare and Permissions and the types Marker, Options, Result, Rise, FileRise, ConfigChange, Permission and Mistake, names and fields chosen by the Shaper as the interface section states, with no model call and no new setting (decision: D10, round 1) (constraint: What the caller leaves out, its new content and its permissions are fields of Options, not settings) (constraint: The field WholeFile of Marker and Rise says whether a marker covers the whole file) (evidence: record/record.go; git/snapshot.go) (revises: D1 because the Request names only the package, so every other exported name is recorded as the Shaper choice for the new code) (source: request)
- Only real comments count, and real attributes in Rust; never the same words in a string, multi-line string, heredoc, raw string, template or sigil, nor in mid-sentence for tools that read only the start of a comment (decision: D2, round 1) (constraint: SwiftLint and Pylint markers count anywhere in a comment, #nosec at the start of any line of it, all others at its start, which in a # comment is also the text after a further #) (constraint: Code inside an interpolation is code again, and JSX text is neither code nor comment) (assumption: the upstream main branches of SwiftLint, Pylint, gosec, golangci-lint, flake8 and Credo, read during shaping, show these anchors) (source: request)
- A rule is its last part, after the last dot, slash or colon, and a marker without a rule, or with a pattern that is no plain list of names, has the rule `*` (decision: D3, round 1) (constraint: The name all counts as `*` for golangci-lint, SwiftLint, Pylint and ShellCheck, which read it as every rule) (constraint: Text after the list of rules is the reason and names no rule) (assumption: that all and a bare biome lint category mean every rule) (source: request)
- A marker covers the whole file when its form has no line limit, and a line otherwise (decision: D4, round 1) (constraint: Whole-file forms are credo this-file, lint:file-ignore, swiftlint:disable without a modifier, swift-format-ignore-file, eslint-disable without a line suffix, biome-ignore-all, biome-ignore-start, @ts-nocheck, flake8: noqa, ruff: noqa, and an inner Rust attribute outside every block) (constraint: nolint and #nosec at or above the package clause, type: ignore and shellcheck disable before the first code, and an unindented pylint: disable on its own line also cover the whole file) (assumption: that a region closed by a later enable comment still counts as whole-file) (source: request)
- Per tool and rule, whole-file and single-line forms apart, only the rise counts over all changed files, deleted ones included, and a removed marker is never a finding (decision: D11, round 1) (constraint: A file of the result is one whose own count rose, with its markers on the lines a line diff of that path shows as added) (constraint: A file that gains a generated-file header adds only its generated-header marker, and its other markers leave the count on both sides) (evidence: git/snapshot.go) (assumption: that markers hidden by a header do not offset a rise elsewhere) (revises: D5 because the Request sets no number of lines and no comment condition for the header) (source: request)
- A comparison starts no more Git commands for more changed files, and Build chooses how it reads their contents (decision: D12, round 1) (evidence: git/snapshot.go) (revises: D6 because the Request does not fix how the contents are read) (source: request)
- Name each added, changed or deleted lint configuration in any folder that is read, an added one only if the first tree already has a file of that tool's language (decision: D7, round 1) (constraint: A file below a folder that is not read is no file of the language) (assumption: that vendored files alone do not make a language present) (source: request)
- Read permissions line by line as Build reads its retirement sentences, RULE never `*`, PATH one exact file, REASON not empty, and return a line that starts like a permission without this form as a mistake with its line number (decision: D8, round 1) (constraint: Fenced and indented code and lines with or inside an HTML comment are skipped) (constraint: RULE is reduced to its last part, and a PATH with a wildcard, a trailing slash or a way out of the repository is a mistake) (constraint: A permission covers its rule in its file for every tool and both forms, and nothing else) (assumption: the reader in the kogen-build repository, read during shaping, skips exactly these lines) (source: request)
- Name the package in the README and the contract suite, and say in its documentation what it does not cover (decision: D9, round 1) (evidence: README.md; contract/README.md) (source: request)

## Source comparison
- Addressed: Need 1 and 2 (markers, rule names, extensions) by D10, D3, D4 and the scenarios on each marker and on patterns.
- Addressed: Need 3 (real comments and attributes only) by D2 and the scenario on strings and mid-sentence words.
- Addressed: Need 4 (files not read, the generated-file header) by D11 and the scenario on files that are not read.
- Addressed: Need 5 (two trees, left-out paths, new content, the rise) by D11, D12 and the scenarios on added, moved, second and swapped silences, on the caller's paths and on Git commands.
- Addressed: Need 6 (lint configurations) by D7 and the two scenarios on lint configurations.
- Addressed: Need 7 and 8 (permissions, mistakes, what they cover) by D8 and the two scenarios on permissions.
- Addressed: the README, the contract suite and the documentation of what is not covered by D9.
- Omitted: none. Conflicting: none. Superseded: none; the package is new and no earlier scenario becomes false.

## Tests
- Each marker is found with line, tool, rule, whole-file form and text, and not in a string or in mid-sentence: add table-driven tests per language in silencing (unit)
- A pattern gives its plain names or the rule for any rule: add a table-driven test in silencing (unit)
- Files that are not read give no marker, by extension, folder and header: add a table-driven test in silencing (unit)
- Only the rise between two trees counts, with the files and the markers on added lines, left-out paths, new content and a gained header: add tests with temporary Git repositories in silencing (integration)
- Lint configurations are named when added, changed or deleted, an added one only beside its language: add a test with temporary Git repositories in silencing (integration)
- Permissions and mistakes are read with their line numbers outside code blocks and comments, and cover their rule and file only: add tests in silencing (unit)
- The exported interface that kogen-build and kogen-shaping will call is pinned: add a test in contract (integration)
- The package answers end to end through its exported functions, without more Git commands for more files: acceptance.feature (scenario)

## Proof size
The package has no command or existing step that calls it, so one small Go driver passes a JSON request to its exported functions and prints their answer. Its build tag keeps it out of the module's ordinary build, as with the drivers of earlier Intents. The step file builds the temporary repositories and compares the answers with the tables of the feature.

## Feasibility
- none
