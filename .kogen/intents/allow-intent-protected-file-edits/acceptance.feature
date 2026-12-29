Feature: Intent-declared protected file edits
  This feature exercises the exported project interface that declares, validates,
  binds and checks edits of protected files.

  Scenario: Parse only standalone declarations and report malformed ones
    Given allow-intent-protected-file-edits: this Intent text
      """
      # Bump the linter

      This change edits protected file package-lock.json: bump the linter.
      This change edits protected file go.sum: refresh the sums.
      This change edits protected file guard/open.txt: missing the period
      This change edits protected guard/short.txt.

      ```text
      This change edits protected file fenced.txt: ignored.
      ```

          This change edits protected file indented.txt: ignored.

      <!--
      This change edits protected file commented.txt: ignored.
      -->

      ## Source comparison
      This change edits protected file comparison.txt: ignored.

      ## Feasibility
      This change edits protected file feasibility.txt: ignored.

      ## Tests
      This change edits protected file tests.txt: ignored.

      ## Decisions
      This change edits protected file guard/sample_test.go: change it with the bump.
      """
    Then allow-intent-protected-file-edits: parsing it yields exactly these edits and mistakes
      | kind    | value                | detail                                                              |
      | edit    | package-lock.json    | bump the linter                                                     |
      | edit    | go.sum               | refresh the sums                                                    |
      | edit    | guard/sample_test.go | change it with the bump                                             |
      | mistake | 5                    | This change edits protected file guard/open.txt: missing the period |
      | mistake | 6                    | This change edits protected guard/short.txt.                        |

  Scenario: Validate returns eligible targets sorted
    Then allow-intent-protected-file-edits: declaring these files in reverse order returns them in this order
      | .kogen/intents/older/acceptance.feature |
      | .kogen/models.yaml                      |
      | .kogen/project.yaml                     |
      | features/steps/older.js                 |
      | guard/a.txt                             |
      | guard/new.txt                           |

  Scenario: Validate refuses forbidden targets and declarations
    Then allow-intent-protected-file-edits: validation returns an error for each of these declarations
      | path                             | extra line                                       |
      | .git/config                      |                                                  |
      | .kogen/local/models.yaml         |                                                  |
      | .kogen/local/approvals/mine.json |                                                  |
      | .kogen/intents/mine/intent.md    |                                                  |
      | features/steps/mine.js           |                                                  |
      | guard/*.txt                      |                                                  |
      | guard/../guard/a.txt             |                                                  |
      | /etc/hosts                       |                                                  |
      | guard/link.txt                   |                                                  |
      | guard/sub                        |                                                  |
      | src/main.go                      |                                                  |
      | guard/a.txt                      | This change edits protected file guard/a.txt: x. |
      | guard/a.txt                      | This change retires guard/a.txt.                 |
      | guard/a.txt                      | This change edits protected guard/a.txt          |

  Scenario: Check file types, deletions and the team lineup
    Then allow-intent-protected-file-edits: the integrity check gives these verdicts
      | case                               | verdict |
      | regular file edited                | accepts |
      | file created                       | accepts |
      | file becomes a symlink             | refuses |
      | file becomes a hardlink            | refuses |
      | file becomes a directory           | refuses |
      | file deleted                       | refuses |
      | team models edited                 | accepts |
      | team models invalid                | refuses |
      | team models deleted by reason      | accepts |
      | team models deleted without reason | refuses |

  Scenario: Check the project configuration checks
    Then allow-intent-protected-file-edits: the integrity check gives these verdicts
      | case                            | verdict |
      | unchanged configuration         | accepts |
      | check added                     | accepts |
      | check removed by name           | accepts |
      | check replaced by name          | accepts |
      | check removed without a verb    | refuses |
      | check removed without its name  | refuses |
      | check replaced without its name | refuses |
      | check replaced by true          | refuses |
      | check swallows errors           | refuses |
      | check skips tests               | refuses |
      | check drops strict              | refuses |
      | added check is a colon          | refuses |
      | added check exits zero          | refuses |
      | no check left                   | refuses |
      | unparseable configuration       | refuses |
      | report variable lost            | refuses |
      | features variable lost          | refuses |
      | configuration deleted           | refuses |

  Scenario: Check setup, fix and protect entries
    Then allow-intent-protected-file-edits: the integrity check gives these verdicts
      | case                          | verdict |
      | setup entry added             | accepts |
      | setup entry removed by name   | accepts |
      | fix entry removed by name     | accepts |
      | protect entry removed by name | accepts |
      | setup entry dropped unnamed   | refuses |
      | setup drops frozen lockfile   | refuses |
      | setup becomes a no-op         | refuses |
      | fix entry dropped unnamed     | refuses |
      | fix swallows errors           | refuses |
      | protect entry dropped unnamed | refuses |

  Scenario: Check manifests
    Then allow-intent-protected-file-edits: the integrity check gives these verdicts
      | case                                | verdict |
      | package dependency bumped           | accepts |
      | package script changed by name      | accepts |
      | package check key changed by name   | accepts |
      | package script changed unnamed      | refuses |
      | package script becomes a no-op      | refuses |
      | package check key changed unnamed   | refuses |
      | package manifest invalid            | refuses |
      | go requirement bumped               | accepts |
      | go replace dropped by name          | accepts |
      | go module renamed unnamed           | refuses |
      | go replace dropped unnamed          | refuses |
      | go exclude dropped unnamed          | refuses |
      | mix dependency bumped               | accepts |
      | mix alias changed by name           | accepts |
      | mix warnings allowed unnamed        | refuses |
      | mix alias weakened unnamed          | refuses |
      | python dependency bumped            | accepts |
      | python lint section changed by name | accepts |
      | python lint section changed unnamed | refuses |
      | python test section removed unnamed | refuses |
      | cargo dependency bumped             | accepts |
      | cargo lint section weakened unnamed | refuses |

  Scenario: Check lockfiles
    Then allow-intent-protected-file-edits: the integrity check gives these verdicts
      | case                                           | verdict |
      | package lock regenerated                       | accepts |
      | dependency bumped with its lock and test       | accepts |
      | package lock without integrity                 | refuses |
      | package lock git entry without integrity       | refuses |
      | package lock without version                   | refuses |
      | package lock without packages                  | refuses |
      | package lock root differs from manifest        | refuses |
      | package lock invalid                           | refuses |
      | go sums regenerated                            | accepts |
      | go sum emptied with every requirement replaced | accepts |
      | go sum with two fields                         | refuses |
      | go sum with another hash kind                  | refuses |
      | go sum with bad base64                         | refuses |
      | go sum emptied despite requirements            | refuses |
      | yarn lock regenerated                          | accepts |
      | yarn lock emptied                              | refuses |
      | deno lock emptied                              | refuses |

  Scenario: Check scripts
    Then allow-intent-protected-file-edits: the integrity check gives these verdicts
      | case                                       | verdict |
      | shell script extended                      | accepts |
      | untouched weak script                      | accepts |
      | shell script loses its execute bit         | refuses |
      | shell script emptied to a no-op            | refuses |
      | shell script exits zero early              | refuses |
      | shell script drops set -e                  | refuses |
      | shell script swallows errors               | refuses |
      | check-referenced script emptied to a no-op | refuses |

  Scenario: Bind the allowances in the approval
    Then allow-intent-protected-file-edits: an approval binding "go.sum" for "refresh the sums" records and reads back the allowance

  Scenario: Keep the historical driver out of ordinary builds
    Then allow-intent-protected-file-edits: "features/steps/exact-historical-replacement-eligibility__driver/main.go" starts with "//go:build ignore", a blank line and "package main"
    And allow-intent-protected-file-edits: building every package succeeds
