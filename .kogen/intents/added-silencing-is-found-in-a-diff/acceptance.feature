Feature: Added silencing is found in a diff

  This feature calls package silencing with small texts and temporary Git repositories.
  "line" and "file" say whether a marker covers a line or the whole file.

  Scenario: Each marker is found with its line and rule
    Given added-silencing-is-found-in-a-diff: the files
      | path     | text |
      | a1.ex    | x = 1\n# credo:disable-for-next-line Sample.Check.Refactor.Nesting\n |
      | a2.exs   | # credo:disable-for-this-file Sample.Check.SampleOne\n |
      | a3.ex    | x = 1\n# credo:disable-for-previous-line\n |
      | a4.ex    | # credo:disable-for-lines:3 Sample.Check.SampleOne\n |
      | a5.ex    | # sobelow_skip ["Traversal.FileModule", "XSS.Raw"]\ndef x, do: 1\n |
      | b1.go    | package a\n\nvar x = f() //nolint:errcheck,gosec // reason\n |
      | b2.go    | package a\n\n//lint:ignore SA1019 reason\nvar x = f()\n |
      | b3.go    | //lint:file-ignore U1000 reason\npackage a\n |
      | b4.go    | package a\n\nvar x = f() // #nosec G104 -- reason\n |
      | b5.go    | package a\n\nvar x = f() //nolint\n |
      | c1.swift | let x = 1\n// swiftlint:disable:next force_cast force_try - reason\n |
      | c2.swift | // swiftlint:disable line_length\n |
      | c3.swift | let x = y! // swiftlint:disable:this force_unwrapping\n// swiftlint:disable:previous todo\n |
      | c4.swift | // swift-format-ignore: SampleOne, SampleTwo\nlet x = 1\n |
      | c5.swift | // swift-format-ignore-file\n |
      | c6.swift | // the server is trusted, swiftlint:disable:next force_try\n |
      | d1.js    | f()\n/* eslint-disable no-alert, sample/no-console -- reason */\n |
      | d2.jsx   | // eslint-disable-next-line no-alert\nf() // eslint-disable-line\n |
      | d3.mjs   | // biome-ignore lint/suspicious/noExplicitAny: reason\n |
      | d4.ts    | // @ts-ignore\n// @ts-expect-error reason\n |
      | d5.tsx   | // @ts-nocheck\n |
      | d6.cjs   | // eslint-disable-next-line no-eval\n |
      | d7.mts   | // @ts-ignore\n |
      | d8.cts   | // @ts-ignore\n |
      | e1.py    | import x  # noqa: E402,F401\nimport y  # noqa\n |
      | e2.pyi   | import x\nx = 1  # type: ignore[attr-defined, arg-type]\n |
      | e3.py    | import x\nx = 1  # pyright: ignore[reportMissingImports]\n |
      | e4.py    | def f():\n    x = 1  # pylint: disable=invalid-name\n |
      | f1.rs    | #[allow(dead_code, clippy::unwrap_used)]\nfn f() {}\n |
      | f2.rs    | #![allow(dead_code)]\n |
      | f3.rs    | #[expect(unused_variables, reason = "later")]\nfn f() {}\n |
      | f4.rs    | #![expect(dead_code)]\n |
      | g1.sh    | #!/bin/sh\necho a\n# shellcheck disable=SC2034,SC2086\nx=1\n |
      | g2.bash  | #!/bin/bash\n# shellcheck disable=SC2034\nx=1\n |
    When added-silencing-is-found-in-a-diff: the markers of each file are read
    Then added-silencing-is-found-in-a-diff: the markers are exactly
      | path     | line | rule                 | covers |
      | a1.ex    | 2    | Nesting              | line   |
      | a2.exs   | 1    | SampleOne            | file   |
      | a3.ex    | 2    | *                    | line   |
      | a4.ex    | 1    | SampleOne            | line   |
      | a5.ex    | 1    | FileModule           | line   |
      | a5.ex    | 1    | Raw                  | line   |
      | b1.go    | 3    | errcheck             | line   |
      | b1.go    | 3    | gosec                | line   |
      | b2.go    | 3    | SA1019               | line   |
      | b3.go    | 1    | U1000                | file   |
      | b4.go    | 3    | G104                 | line   |
      | b5.go    | 3    | *                    | line   |
      | c1.swift | 2    | force_cast           | line   |
      | c1.swift | 2    | force_try            | line   |
      | c2.swift | 1    | line_length          | file   |
      | c3.swift | 1    | force_unwrapping     | line   |
      | c3.swift | 2    | todo                 | line   |
      | c4.swift | 1    | SampleOne            | line   |
      | c4.swift | 1    | SampleTwo            | line   |
      | c5.swift | 1    | *                    | file   |
      | c6.swift | 1    | force_try            | line   |
      | d1.js    | 2    | no-alert             | file   |
      | d1.js    | 2    | no-console           | file   |
      | d2.jsx   | 1    | no-alert             | line   |
      | d2.jsx   | 2    | *                    | line   |
      | d3.mjs   | 1    | noExplicitAny        | line   |
      | d4.ts    | 1    | ts-ignore            | line   |
      | d4.ts    | 2    | ts-expect-error      | line   |
      | d5.tsx   | 1    | ts-nocheck           | file   |
      | d6.cjs   | 1    | no-eval              | line   |
      | d7.mts   | 1    | ts-ignore            | line   |
      | d8.cts   | 1    | ts-ignore            | line   |
      | e1.py    | 1    | E402                 | line   |
      | e1.py    | 1    | F401                 | line   |
      | e1.py    | 2    | *                    | line   |
      | e2.pyi   | 2    | attr-defined         | line   |
      | e2.pyi   | 2    | arg-type             | line   |
      | e3.py    | 2    | reportMissingImports | line   |
      | e4.py    | 2    | invalid-name         | line   |
      | f1.rs    | 1    | dead_code            | line   |
      | f1.rs    | 1    | unwrap_used          | line   |
      | f2.rs    | 1    | dead_code            | file   |
      | f3.rs    | 1    | unused_variables     | line   |
      | f4.rs    | 1    | dead_code            | file   |
      | g1.sh    | 3    | SC2034               | line   |
      | g1.sh    | 3    | SC2086               | line   |
      | g2.bash  | 2    | SC2034               | file   |

  Scenario: The same words in a string or in mid-sentence are no marker
    Given added-silencing-is-found-in-a-diff: the files
      | path     | text |
      | a1.ex    | @doc """\n# credo:disable-for-this-file\n"""\n |
      | a2.ex    | x = ~S(\n# credo:disable-for-this-file\n)\ny = "# sobelow_skip"\n |
      | a3.ex    | # Never write credo:disable-for-this-file here\n |
      | b1.go    | package a\n\nvar x = `\n//nolint:errcheck\n// #nosec G104\n`\n |
      | b2.go    | package a\n\n// We do not use nolint here.\nvar x = "//nolint"\n |
      | c1.swift | let x = """\n// swiftlint:disable todo\n"""\nlet y = #"// swiftlint:disable todo"#\n |
      | d1.ts    | const x = `\n// @ts-ignore\n/* eslint-disable */\n${y}`\nconst z = "// @ts-ignore"\n |
      | d2.js    | // Never use eslint-disable here\n |
      | e1.py    | x = """\n# noqa\n# type: ignore\n"""\ny = '# pylint: disable=todo'\n |
      | f1.rs    | let x = r#"\n#[allow(dead_code)]\n"#;\nlet y = "#![allow(dead_code)]";\n |
      | f2.rs    | // #[allow(dead_code)]\nfn f() {}\n |
      | g1.sh    | cat <<EOF\n# shellcheck disable=SC2034\nEOF\necho '\n# shellcheck disable=SC2034\n'\n |
    When added-silencing-is-found-in-a-diff: the markers of each file are read
    Then added-silencing-is-found-in-a-diff: no marker is found

  Scenario: A pattern gives its names, or every rule when it is no plain list
    Given added-silencing-is-found-in-a-diff: the files
      | path | text |
      | a.ex | # credo:disable-for-next-line /Warning\\.SampleOne\|Readability\\.SampleTwo/\nx = 1\n |
      | b.ex | # credo:disable-for-next-line /.*/\nx = 1\n |
      | c.ex | # credo:disable-for-next-line /Refactor\\.Nesting/\nx = 1\n |
    When added-silencing-is-found-in-a-diff: the markers of each file are read
    Then added-silencing-is-found-in-a-diff: the markers are exactly
      | path | line | rule      | covers |
      | a.ex | 1    | SampleOne | line   |
      | a.ex | 1    | SampleTwo | line   |
      | b.ex | 1    | *         | line   |
      | c.ex | 1    | Nesting   | line   |

  Scenario: An added silence is reported with its file, line and rule
    Given added-silencing-is-found-in-a-diff: the first tree holds
      | path     | text |
      | lib/a.ex | # credo:disable-for-next-line Sample.Check.SampleOne\nx = 1\ny = 2\n |
    And added-silencing-is-found-in-a-diff: the second tree holds
      | path     | text |
      | lib/a.ex | # credo:disable-for-next-line Sample.Check.SampleOne\nx = 1\n# credo:disable-for-next-line Sample.Check.SampleOne\ny = 2\n |
    When added-silencing-is-found-in-a-diff: the trees are compared
    Then added-silencing-is-found-in-a-diff: the rises are exactly
      | rule      | covers | added |
      | SampleOne | line   | 1     |
    And added-silencing-is-found-in-a-diff: the markers on added lines are exactly
      | path     | line | rule      | text                                                 |
      | lib/a.ex | 3    | SampleOne | # credo:disable-for-next-line Sample.Check.SampleOne |

  Scenario: A move, a rename, a new reason, a turned form and a removal add nothing
    Given added-silencing-is-found-in-a-diff: the first tree holds
      | path       | text |
      | lib/a.ex   | # credo:disable-for-next-line Sample.Check.SampleOne\nx = 1\ny = 2\n |
      | lib/b.ex   | z = 3\n |
      | lib/old.go | package a\n\nvar x = f() //nolint:errcheck // old reason\n |
      | lib/c.ex   | # credo:disable-for-next-line Sample.Check.SampleTwo\nx = 1\n |
      | lib/d.py   | import x  # noqa: F401\nimport y  # noqa: F401\nimport z  # noqa: F401\n |
    And added-silencing-is-found-in-a-diff: the second tree holds
      | path       | text |
      | lib/a.ex   | y = 2\n |
      | lib/b.ex   | z = 3\n# credo:disable-for-next-line Sample.Check.SampleOne\nx = 1\n |
      | lib/new.go | package a\n\nvar x = f() //nolint:errcheck // new reason\n |
      | lib/c.ex   | x = 1\n# credo:disable-for-previous-line Sample.Check.SampleTwo\n |
      | lib/d.py   | import x\nimport y\nimport z\n |
    When added-silencing-is-found-in-a-diff: the trees are compared
    Then added-silencing-is-found-in-a-diff: no silence is added

  Scenario: A second silence added while the first moves is a rise of one
    Given added-silencing-is-found-in-a-diff: the first tree holds
      | path     | text |
      | lib/a.ex | # credo:disable-for-next-line Sample.Check.SampleOne\nx = 1\ny = 2\n |
      | lib/b.ex | z = 3\n |
    And added-silencing-is-found-in-a-diff: the second tree holds
      | path     | text |
      | lib/a.ex | y = 2\n |
      | lib/b.ex | # credo:disable-for-next-line Sample.Check.SampleOne\nx = 1\n# credo:disable-for-next-line Sample.Check.SampleOne\nz = 3\n |
    When added-silencing-is-found-in-a-diff: the trees are compared
    Then added-silencing-is-found-in-a-diff: the rises are exactly
      | rule      | covers | added |
      | SampleOne | line   | 1     |

  Scenario: Another rule and a whole-file form are rises
    Given added-silencing-is-found-in-a-diff: the first tree holds
      | path     | text |
      | lib/a.ex | # credo:disable-for-next-line Sample.Check.SampleOne\nx = 1\n |
      | lib/b.ex | # credo:disable-for-next-line Sample.Check.Nesting\nx = 1\n |
    And added-silencing-is-found-in-a-diff: the second tree holds
      | path     | text |
      | lib/a.ex | # credo:disable-for-next-line Sample.Check.SampleTwo\nx = 1\n |
      | lib/b.ex | # credo:disable-for-this-file Sample.Check.Nesting\nx = 1\n |
    When added-silencing-is-found-in-a-diff: the trees are compared
    Then added-silencing-is-found-in-a-diff: the rises are exactly
      | rule      | covers | added |
      | SampleTwo | line   | 1     |
      | Nesting   | file   | 1     |

  Scenario: Files that are not read add nothing, but gaining a generated header does
    Given added-silencing-is-found-in-a-diff: the first tree holds
      | path     | text        |
      | lib/a.go | package a\n |
    And added-silencing-is-found-in-a-diff: the second tree holds
      | path              | text |
      | lib/a.go          | // Code generated by hand. DO NOT EDIT.\npackage a\n\nvar x = f() //nolint:errcheck\n |
      | lib/new.go        | // Code generated by sample. DO NOT EDIT.\npackage a\n\nvar x = f() //nolint:errcheck\n |
      | lib/new.ts        | // @generated\n// @ts-ignore\n |
      | README.md         | // @ts-ignore\n# credo:disable-for-this-file\n |
      | third_party/b.go  | package b\n\nvar x = f() //nolint:errcheck\n |
      | lib/testdata/b.go | package b\n\nvar x = f() //nolint:errcheck\n |
      | .kogen/b.go       | package b\n\nvar x = f() //nolint:errcheck\n |
    When added-silencing-is-found-in-a-diff: the trees are compared
    Then added-silencing-is-found-in-a-diff: the rises are exactly
      | rule             | covers | added |
      | generated-header | file   | 1     |

  Scenario: The caller leaves out paths and gives new content
    Given added-silencing-is-found-in-a-diff: the first tree holds
      | path     | text    |
      | lib/a.ex | x = 1\n |
    When added-silencing-is-found-in-a-diff: the trees are compared with the new content
      | path     | text |
      | lib/a.ex | x = 1\n# credo:disable-for-previous-line Sample.Check.SampleOne\n |
    Then added-silencing-is-found-in-a-diff: the rises are exactly
      | rule      | covers | added |
      | SampleOne | line   | 1     |
    Given added-silencing-is-found-in-a-diff: the second tree holds
      | path     | text |
      | lib/a.ex | x = 1\n# credo:disable-for-previous-line Sample.Check.SampleOne\n |
    When added-silencing-is-found-in-a-diff: the trees are compared without "lib/a.ex"
    Then added-silencing-is-found-in-a-diff: no silence is added

  Scenario: Changed, deleted and added lint configurations are named
    Given added-silencing-is-found-in-a-diff: the first tree holds
      | path                | text |
      | lib/a.ex            | x = 1\n |
      | .credo.exs          | %{checks: [{Sample.Check.SampleOne, []}], excluded: []}\n |
      | apps/web/.credo.exs | %{checks: [], excluded: []}\n |
      | .sobelow-conf       | [exit: true]\n |
      | deps/x/.credo.exs   | %{}\n |
    And added-silencing-is-found-in-a-diff: the second tree holds
      | path                | text |
      | lib/a.ex            | x = 1\n |
      | .credo.exs          | %{checks: [{Sample.Check.SampleOne, false}], excluded: []}\n |
      | apps/web/.credo.exs | %{checks: [], excluded: ["lib/a.ex"]}\n |
      | apps/api/.credo.exs | %{checks: [], excluded: []}\n |
      | deps/x/.credo.exs   | %{checks: []}\n |
      | .golangci.yml       | version: "2"\n |
    When added-silencing-is-found-in-a-diff: the trees are compared
    Then added-silencing-is-found-in-a-diff: the lint configurations named are exactly
      | .credo.exs          |
      | apps/web/.credo.exs |
      | apps/api/.credo.exs |
      | .sobelow-conf       |

  Scenario: A new lint configuration is not named without a file of its language
    Given added-silencing-is-found-in-a-diff: the first tree holds
      | path    | text        |
      | main.go | package a\n |
    And added-silencing-is-found-in-a-diff: the second tree holds
      | path       | text        |
      | main.go    | package a\n |
      | .credo.exs | %{}\n       |
    When added-silencing-is-found-in-a-diff: the trees are compared
    Then added-silencing-is-found-in-a-diff: no lint configuration is named

  Scenario: Permissions are read outside code blocks and comments, and a wrong form is a mistake
    Given added-silencing-is-found-in-a-diff: the permissions
      """
      # Title
      This change silences Sample.Check.SampleOne in lib/a.ex: the macro needs it.
      This change edits the lint configuration .credo.exs: the check was renamed.

      ```
      This change silences SampleTwo in lib/a.ex: an example.
      ```
      <!--
      This change edits the lint configuration .sobelow-conf: a draft.
      -->
      This change silences SampleTwo in lib/a.ex.
      This change silences * in lib/a.ex: everything.
      This change edits the lint configuration .credo.exs: .
      This change silences SampleTwo in lib/*.ex: many files.
      """
    When added-silencing-is-found-in-a-diff: the permissions are read
    Then added-silencing-is-found-in-a-diff: the permissions read are exactly
      | line | rule      | path       | reason                |
      | 2    | SampleOne | lib/a.ex   | the macro needs it    |
      | 3    |           | .credo.exs | the check was renamed |
    And added-silencing-is-found-in-a-diff: the mistakes are on the lines "11, 12, 13, 14"

  Scenario: A permission covers its rule in its file and its configuration only
    Given added-silencing-is-found-in-a-diff: the first tree holds
      | path          | text           |
      | lib/a.ex      | x = 1\n        |
      | lib/b.ex      | x = 1\n        |
      | .credo.exs    | %{}\n          |
      | .sobelow-conf | [exit: true]\n |
    And added-silencing-is-found-in-a-diff: the second tree holds
      | path          | text |
      | lib/a.ex      | # credo:disable-for-next-line Sample.Check.SampleOne\nx = 1\n# credo:disable-for-previous-line Sample.Check.SampleTwo\n |
      | lib/b.ex      | x = 1\n# credo:disable-for-previous-line Sample.Check.SampleOne\n |
      | .credo.exs    | %{checks: []}\n |
      | .sobelow-conf | [exit: false]\n |
    And added-silencing-is-found-in-a-diff: the permissions
      """
      This change silences SampleOne in lib/a.ex: the macro needs it.
      This change edits the lint configuration .credo.exs: the check was renamed.
      """
    When added-silencing-is-found-in-a-diff: the trees are compared
    Then added-silencing-is-found-in-a-diff: the rises are exactly
      | rule      | covers | added |
      | SampleOne | line   | 1     |
      | SampleTwo | line   | 1     |
    And added-silencing-is-found-in-a-diff: the markers on added lines are exactly
      | path     | line | rule      | text                                                     |
      | lib/a.ex | 3    | SampleTwo | # credo:disable-for-previous-line Sample.Check.SampleTwo |
      | lib/b.ex | 2    | SampleOne | # credo:disable-for-previous-line Sample.Check.SampleOne |
    And added-silencing-is-found-in-a-diff: the lint configurations named are exactly
      | .sobelow-conf |

  Scenario: The number of Git commands does not grow with the number of files
    When added-silencing-is-found-in-a-diff: changes that add one silence to each of 10 and of 100 files are compared
    Then added-silencing-is-found-in-a-diff: the rises are 10 and 100
    And added-silencing-is-found-in-a-diff: the comparison of the 100 files started no more Git commands than that of the 10 files
