Feature: Protected paths and approvals

  @PRT-1
  Scenario Outline: Protect patterns
    Given a repository with files "a.lock,x/a.lock,x/y/a.lock,x/b.txt,x/b1.txt,dir/in/f,dir2/f"
    When the protect entry "<entry>" is applied
    Then the protected files are "<files>"

    Examples:
      | entry     | files                       |
      | *.lock    | a.lock                      |
      | **/a.lock | a.lock,x/a.lock,x/y/a.lock  |
      | x/*       | x/a.lock,x/b.txt,x/b1.txt   |
      | x/**      | x/a.lock,x/b.txt,x/b1.txt,x/y/a.lock |
      | x/b?.txt  | x/b1.txt                    |
      | dir/      | dir/in/f                    |

  @PRT-2
  Scenario: Protect diagnostics
    Given a repository with files "a.lock"
    When the protect entry "[ab].lock" is applied
    Then the diagnostics are "lint,warning"

  @PRT-3
  Scenario: Baseline
    Given a repository with an Intent and a protected file
    When the baseline is listed
    Then it holds the Intent files, the project configuration and the protected file

  @PRT-4
  Scenario: Approval hash
    Given a repository with files "a,b"
    When the hash of "a,b" is taken
    Then the order does not matter
    And changing or removing a file changes it

  @PRT-5
  Scenario: Approval file
    Given a written approval for "one"
    When it is read back
    Then it equals what was written
    And a file for "two" that records "one" is refused

  @STG-1
  Scenario: A valid plan
    Given an Intent text with stages "first,second"
    When the stages are read
    Then they are "first,second"
    And a text without a plan has no stages

  @STG-2
  Scenario Outline: A malformed stage
    Given an Intent text whose second stage is <stage>
    When the stages are read
    Then the plan is refused

    Examples:
      | stage |
      | {"id":"second","title":"t","goal":"g","checks":["true"],"more":1} |
      | {"id":"second","title":"t","goal":"g","checks":["true"],"more":null} |
      | {"title":"t","goal":"g","checks":["true"]} |
      | {"id":"second","goal":"g","checks":["true"]} |
      | {"id":"second","title":"t","checks":["true"]} |
      | {"id":"second","title":"t","goal":"g"} |
      | {"id":"second","title":"t","goal":"g","check":["true"]} |
      | {"id":"second","title":"t","goal":"g","checks":[]} |
      | {"id":"second","title":"t","goal":"g","checks":[""]} |
      | {"id":"second","title":"t","goal":"g","checks":["  "]} |
      | {"id":"second","title":"t","goal":"g","checks":["\t\n"]} |
      | {"id":"second","title":"t","goal":"g","checks":["\u00a0"]} |
      | {"id":"second","title":"t","goal":"g","checks":["true"," "]} |
      | {"id":"second","title":"t","goal":"g","checks":["true",1]} |
      | {"id":"second","title":"t","goal":"g","checks":[null]} |
      | {"id":"second","title":"t","goal":"g","checks":"true"} |
      | {"id":"second","title":"t","goal":"g","checks":null} |
      | {"id":"first","title":"t","goal":"g","checks":["true"]} |
      | {"id":"Second","title":"t","goal":"g","checks":["true"]} |
      | {"id":"se cond","title":"t","goal":"g","checks":["true"]} |
      | {"id":"se_cond","title":"t","goal":"g","checks":["true"]} |
      | {"id":"-second","title":"t","goal":"g","checks":["true"]} |
      | {"id":"second-","title":"t","goal":"g","checks":["true"]} |
      | {"id":"se--cond","title":"t","goal":"g","checks":["true"]} |
      | {"id":"","title":"t","goal":"g","checks":["true"]} |
      | {"id":2,"title":"t","goal":"g","checks":["true"]} |
      | {"id":"second","title":"","goal":"g","checks":["true"]} |
      | {"id":"second","title":" ","goal":"g","checks":["true"]} |
      | {"id":"second","title":1,"goal":"g","checks":["true"]} |
      | {"id":"second","title":"t","goal":"","checks":["true"]} |
      | {"id":"second","title":"t","goal":"\t","checks":["true"]} |
      | {"id":"second","title":"t","goal":null,"checks":["true"]} |
      | "second" |
      | null |
      | [] |

  @STG-2
  Scenario Outline: A malformed plan
    Given an Intent text whose plan is <plan>
    When the stages are read
    Then the plan is refused

    Examples:
      | plan |
      | {"version":1,"stages":[{"id":"first","title":"t","goal":"g","checks":["true"]},{"id":"second","title":"t","goal":"g","checks":["true"]}],"more":1} |
      | {"version":1,"stages":[{"id":"first","title":"t","goal":"g","checks":["true"]},{"id":"second","title":"t","goal":"g","checks":["true"]}],"more":null} |
      | {"stages":[{"id":"first","title":"t","goal":"g","checks":["true"]},{"id":"second","title":"t","goal":"g","checks":["true"]}]} |
      | {"version":1} |
      | {"version":1,"phases":[{"id":"first","title":"t","goal":"g","checks":["true"]},{"id":"second","title":"t","goal":"g","checks":["true"]}]} |
      | {"version":2,"stages":[{"id":"first","title":"t","goal":"g","checks":["true"]},{"id":"second","title":"t","goal":"g","checks":["true"]}]} |
      | {"version":"1","stages":[{"id":"first","title":"t","goal":"g","checks":["true"]},{"id":"second","title":"t","goal":"g","checks":["true"]}]} |
      | {"version":1.0,"stages":[{"id":"first","title":"t","goal":"g","checks":["true"]},{"id":"second","title":"t","goal":"g","checks":["true"]}]} |
      | {"version":null,"stages":[{"id":"first","title":"t","goal":"g","checks":["true"]},{"id":"second","title":"t","goal":"g","checks":["true"]}]} |
      | {"version":1,"stages":[]} |
      | {"version":1,"stages":[{"id":"first","title":"t","goal":"g","checks":["true"]}]} |
      | {"version":1,"stages":{}} |
      | {"version":1,"stages":null} |
      | {"version":1,"stages":[{"id":"first","title":"t","goal":"g","checks":["true"]},{"id":"second","title":"t","goal":"g","checks":["true"]},{"id":"first","title":"t","goal":"g","checks":["true"]}]} |
      | {"version":1,"stages":[{"id":"first","title":"t","goal":"g","checks":["true"]},{"id":"second","title":"t","goal":"g","checks":["true"]}]}{} |
      | {"version":1,"stages":[{"id":"first","title":"t","goal":"g","checks":["true"]},{"id":"second","title":"t","goal":"g","checks":["true"]}]} x |
      | {"version":1,"stages":[{"id":"first","title":"t","goal":"g","checks":["true"]},{"id":"second","title":"t","goal":"g","checks":["true"]}] |
      | [{"id":"first","title":"t","goal":"g","checks":["true"]},{"id":"second","title":"t","goal":"g","checks":["true"]}] |
      | null |

  @STG-2
  Scenario Outline: A malformed section
    Given an Intent text whose stages section has <layout>
    When the stages are read
    Then the plan is refused

    Examples:
      | layout |
      | no fence |
      | an untagged fence |
      | a yaml fence |
      | a tilde fence |
      | an unclosed fence |
      | text before the fence |
      | text after the fence |
      | two fences |
      | nothing |

  @STG-2
  Scenario Outline: A second section
    Given an Intent text with a second stages section <place>
    When the stages are read
    Then the plan is refused

    Examples:
      | place |
      | right after the first |
      | after another section |
      | with trailing blanks |
      | with a carriage return |
      | that is empty |
      | after a longer fence holding a shorter one |
      | after a tilde fence holding a backtick fence |
      | after an indented fence |
