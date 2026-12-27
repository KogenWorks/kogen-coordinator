Feature: Studio rule snapshots

  @RUL-1
  Scenario: Live
    Given a configured project and Studio answering with one rule
    When the rules are loaded
    Then the snapshot is "advisory" and "live" with one rule
    And the cache file exists

  @RUL-2
  Scenario: Outage with cache
    Given a configured project with a cached snapshot
    When Studio answers 503 and the rules are loaded
    Then the snapshot is "advisory" and "cached" with one rule
    And the fallback reason is "http_503"
    And the cached snapshot is used for the reason "http_503"

  @RUL-2
  Scenario Outline: Every kind of outage uses the cache
    Given a project configured to "<policy>" with a cached snapshot
    When Studio fails by "<failure>" and the rules are loaded
    Then the cached snapshot is used for the reason "<reason>"

    Examples:
      | policy | failure | reason |
      | hold | status 500 | http_500 |
      | unavailable | status 502 | http_502 |
      | hold | status 599 | http_599 |
      | hold | no connection | unreachable |
      | unavailable | no connection | unreachable |
      | hold | a reply cut off | unreachable |
      | hold | status 201 | malformed_response |
      | hold | status 204 | malformed_response |
      | hold | a reply over 16 MiB | malformed_response |

  @RUL-2
  Scenario Outline: A reply that is not an answer for this scope
    Given a configured project with a cached snapshot
    When Studio replies with <defect> and the rules are loaded
    Then the cached snapshot is used for the reason "malformed_response"

    Examples:
      | defect |
      | no JSON |
      | an array |
      | trailing data |
      | a duplicate key |
      | another product |
      | another repo |
      | no product |
      | no repo |
      | no rules |
      | null rules |
      | rules that are an object |
      | a rule that is no object |
      | a rule with a duplicate key |
      | no id |
      | no scope |
      | no topic |
      | no owner |
      | no text |
      | an empty id |
      | an empty scope |
      | an empty topic |
      | an empty owner |
      | a numeric text |
      | no revision |
      | a null revision |
      | no overrides |
      | a repeated id |
      | a repeated topic |

  @RUL-2
  Scenario Outline: The cache of another scope
    Given a cached snapshot of scope "<cached>"
    When scope "<other>" meets an outage
    Then loading fails with class "rules/hold"

    Examples:
      | cached | other |
      | w/p/r | w2/p/r |
      | w/p/r | w/p2/r |
      | w/p/r | w/p/r2 |
      | ab/c/r | a/bc/r |
      | w/ab/c | w/a/bc |

  @RUL-2
  Scenario Outline: Each scope keeps its own cache
    Given a cached snapshot of scope "<first>"
    And a cached snapshot of scope "<second>"
    When scope "<first>" meets an outage
    Then the snapshot cached for scope "<first>" is used

    Examples:
      | first | second |
      | w/p/r | w2/p/r |
      | w/p/r | w/p2/r |
      | w/p/r | w/p/r2 |
      | ab/c/r | a/bc/r |
      | w/ab/c | w/a/bc |

  @RUL-2
  Scenario Outline: A cache file that records another scope
    Given a cached snapshot of scope "<first>"
    And a cached snapshot of scope "<second>"
    And the cache file of scope "<second>" takes the place of the one of scope "<first>"
    When scope "<first>" meets an outage
    Then loading fails with class "rules/hold"

    Examples:
      | first | second |
      | w/p/r | w2/p/r |
      | w/p/r | w/p2/r |
      | w/p/r | w/p/r2 |

  @RUL-2
  Scenario: The latest snapshot is the cached one
    Given a configured project with a cached snapshot
    And Studio now has a newer rule which is loaded
    When Studio answers 503 and the rules are loaded
    Then the cached snapshot is used for the reason "http_503"

  @RUL-2
  Scenario: A snapshot without rules
    Given a configured project with a cached snapshot of no rules
    When Studio answers 503 and the rules are loaded
    Then the cached snapshot is used for the reason "http_503"

  @RUL-2
  Scenario: Only the scope names the cache
    Given a configured project with a cached snapshot
    And the rules file is rewritten with quotes, comments and another address, token variable and policy
    When Studio answers 503 and the rules are loaded
    Then the cached snapshot is used for the reason "http_503"

  @RUL-2
  Scenario: Cached rules stay advisory
    Given a configured project with a cached snapshot
    And the cache file claims another authority
    When Studio answers 503 and the rules are loaded
    Then the cached snapshot is used for the reason "http_503"

  @RUL-2
  Scenario Outline: A cancelled request is not an outage
    Given a configured project with a cached snapshot
    When the context ends <moment> and the rules are loaded
    Then loading returns the context error and no snapshot

    Examples:
      | moment             |
      | during the request |
      | during the reply   |

  @RUL-3
  Scenario: Refusal
    Given a configured project with a cached snapshot
    When Studio answers 403 and the rules are loaded
    Then loading fails with class "rules/refused"

  @RUL-4
  Scenario Outline: Outage without cache
    Given a project configured to "<policy>" and Studio answering with one rule
    When Studio answers 500 and the rules are loaded
    Then loading fails with class "<class>"

    Examples:
      | policy      | class             |
      | hold        | rules/hold        |
      | unavailable | rules/unavailable |

  @RUL-5
  Scenario: No token
    Given a configured project with a cached snapshot
    And the token is unset
    When the rules are loaded
    Then loading fails with class "rules/refused"
    And no request was made

  @RUL-6
  Scenario: Tampered cache
    Given a configured project with a cached snapshot
    And the cached rule text is edited
    When Studio answers 503 and the rules are loaded
    Then loading fails with class "rules/hold"

  @RUL-7
  Scenario: Unconfigured
    Given a project without the rules file
    When the rules are loaded
    Then loading reports that rules are not configured
    And no request was made
    And the project folder is empty

  @RUL-8
  Scenario: Secret handling
    Given a configured project with a cached snapshot
    When Studio answers 401 and the rules are loaded
    Then no log line or cache file holds the token
