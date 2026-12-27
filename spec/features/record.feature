Feature: Run record

  @REC-1
  Scenario: Envelope
    Given an open record
    When a "note" event is written and the record is closed
    Then the lines are "run_start,note,run_end" numbered from 1

  @REC-2
  Scenario Outline: Refused events
    Given an open record
    When a "<event>" event is written with no fields
    Then the event is refused and the record has 1 line

    Examples:
      | event      |
      | check_run  |
      | model_turn |
      | tool_use   |
      | round      |
      | wait       |
      | run_end    |
      | run_start  |
      | allowance  |

  @REC-2
  Scenario Outline: A well-formed standard event is written
    Given an open record
    When a "<event>" event with "<field>" set to <value> is written
    Then the event is written

    Examples:
      | event | field | value |
      | model_turn | - | missing |
      | tool_use | - | missing |
      | check_run | - | missing |
      | round | - | missing |
      | wait | - | missing |
      | allowance | - | missing |
      | model_turn | effort | "" |
      | model_turn | round | 0 |
      | model_turn | usage.input | null |
      | model_turn | usage.input | 0 |
      | model_turn | usage | {"cached":1,"write":2,"output":3,"reasoning":4} |
      | tool_use | status | "refused" |
      | tool_use | status | "failed" |
      | check_run | command | "" |
      | check_run | exit | -1 |
      | check_run | source | "reused" |
      | check_run | source | "skipped" |
      | round | feedback | null |
      | round | gates | {} |
      | wait | kind | "lock" |
      | wait | kind | "backoff" |
      | wait | kind | "person" |
      | wait | kind | "parked" |
      | allowance | fraction | null |
      | allowance | fraction | 0 |
      | allowance | fraction | 0.5 |
      | allowance | fraction | float32 0.5 |

  @REC-2
  Scenario Outline: A malformed standard event
    Given an open record
    When a "<event>" event with "<field>" set to <value> is written
    Then the event is refused and nothing is written

    Examples:
      | event | field | value |
      | model_turn | role | missing |
      | model_turn | role | "" |
      | model_turn | role | 1 |
      | model_turn | role | null |
      | model_turn | round | missing |
      | model_turn | round | -1 |
      | model_turn | round | 1.5 |
      | model_turn | round | "1" |
      | model_turn | round | null |
      | model_turn | round | true |
      | model_turn | model | missing |
      | model_turn | model | "" |
      | model_turn | model | 1 |
      | model_turn | model | null |
      | model_turn | effort | missing |
      | model_turn | effort | 1 |
      | model_turn | effort | null |
      | model_turn | wall_ms | missing |
      | model_turn | wall_ms | -1 |
      | model_turn | wall_ms | 1.5 |
      | model_turn | wall_ms | "1" |
      | model_turn | wall_ms | null |
      | model_turn | wall_ms | true |
      | model_turn | usage | missing |
      | model_turn | usage | null |
      | model_turn | usage | {} |
      | model_turn | usage | "x" |
      | model_turn | usage | [1] |
      | model_turn | usage | {"other":1} |
      | model_turn | usage | {"input":1,"other":1} |
      | model_turn | usage | {"Input":1} |
      | model_turn | usage.input | -1 |
      | model_turn | usage.input | 1.5 |
      | model_turn | usage.input | "1" |
      | model_turn | usage.input | true |
      | model_turn | usage.input | huge uint |
      | model_turn | usage.cached | -1 |
      | model_turn | usage.cached | 1.5 |
      | model_turn | usage.cached | "1" |
      | model_turn | usage.cached | true |
      | model_turn | usage.cached | huge uint |
      | model_turn | usage.write | -1 |
      | model_turn | usage.write | 1.5 |
      | model_turn | usage.write | "1" |
      | model_turn | usage.write | true |
      | model_turn | usage.write | huge uint |
      | model_turn | usage.output | -1 |
      | model_turn | usage.output | 1.5 |
      | model_turn | usage.output | "1" |
      | model_turn | usage.output | true |
      | model_turn | usage.output | huge uint |
      | model_turn | usage.reasoning | -1 |
      | model_turn | usage.reasoning | 1.5 |
      | model_turn | usage.reasoning | "1" |
      | model_turn | usage.reasoning | true |
      | model_turn | usage.reasoning | huge uint |
      | tool_use | role | missing |
      | tool_use | role | "" |
      | tool_use | role | 1 |
      | tool_use | role | null |
      | tool_use | round | missing |
      | tool_use | round | -1 |
      | tool_use | round | 1.5 |
      | tool_use | round | "1" |
      | tool_use | round | null |
      | tool_use | round | true |
      | tool_use | name | missing |
      | tool_use | name | "" |
      | tool_use | name | 1 |
      | tool_use | name | null |
      | tool_use | elapsed_ms | missing |
      | tool_use | elapsed_ms | -1 |
      | tool_use | elapsed_ms | 1.5 |
      | tool_use | elapsed_ms | "1" |
      | tool_use | elapsed_ms | null |
      | tool_use | elapsed_ms | true |
      | tool_use | status | missing |
      | tool_use | status | "" |
      | tool_use | status | "OK" |
      | tool_use | status | "done" |
      | tool_use | status | 1 |
      | tool_use | status | null |
      | check_run | name | missing |
      | check_run | name | "" |
      | check_run | name | 1 |
      | check_run | name | null |
      | check_run | command | missing |
      | check_run | command | 1 |
      | check_run | command | null |
      | check_run | wall_ms | missing |
      | check_run | wall_ms | -1 |
      | check_run | wall_ms | 1.5 |
      | check_run | wall_ms | "1" |
      | check_run | wall_ms | null |
      | check_run | wall_ms | true |
      | check_run | exit | missing |
      | check_run | exit | 1.5 |
      | check_run | exit | "0" |
      | check_run | exit | null |
      | check_run | exit | huge uint |
      | check_run | exit | huge uint64 |
      | check_run | exit | huge float |
      | check_run | exit | float32 huge |
      | check_run | exit | float32 1.5 |
      | check_run | exit | number 1.5 |
      | check_run | exit | NaN |
      | check_run | exit | +Inf |
      | check_run | source | missing |
      | check_run | source | "" |
      | check_run | source | "cache" |
      | check_run | source | 1 |
      | check_run | source | null |
      | round | n | missing |
      | round | n | -1 |
      | round | n | 1.5 |
      | round | n | "1" |
      | round | n | null |
      | round | n | true |
      | round | wall_ms | missing |
      | round | wall_ms | -1 |
      | round | wall_ms | 1.5 |
      | round | wall_ms | "1" |
      | round | wall_ms | null |
      | round | wall_ms | true |
      | round | gates | missing |
      | round | gates | null |
      | round | feedback | missing |
      | wait | kind | missing |
      | wait | kind | "" |
      | wait | kind | "sleep" |
      | wait | kind | 1 |
      | wait | kind | null |
      | wait | wall_ms | missing |
      | wait | wall_ms | -1 |
      | wait | wall_ms | 1.5 |
      | wait | wall_ms | "1" |
      | wait | wall_ms | null |
      | wait | wall_ms | true |
      | allowance | name | missing |
      | allowance | name | "" |
      | allowance | name | 1 |
      | allowance | name | null |
      | allowance | fraction | missing |
      | allowance | fraction | "0.5" |
      | allowance | fraction | true |
      | allowance | fraction | [] |
      | allowance | fraction | {} |
      | allowance | fraction | NaN |
      | allowance | fraction | +Inf |
      | allowance | fraction | -Inf |
      | allowance | fraction | float32 NaN |
      | allowance | fraction | float32 +Inf |
      | allowance | fraction | huge uint |
      | allowance | fraction | huge uint64 |
      | allowance | fraction | number 1.5 |
      | model_turn | round | huge uint |
      | model_turn | round | huge uint64 |
      | model_turn | round | huge float |
      | model_turn | round | NaN |
      | model_turn | round | +Inf |
      | model_turn | round | float32 1.5 |
      | model_turn | round | float32 huge |
      | model_turn | round | number 1.5 |
      | model_turn | wall_ms | huge uint |
      | model_turn | wall_ms | huge uint64 |
      | model_turn | wall_ms | huge float |
      | model_turn | wall_ms | NaN |
      | model_turn | wall_ms | +Inf |
      | model_turn | wall_ms | float32 1.5 |
      | model_turn | wall_ms | float32 huge |
      | model_turn | wall_ms | number 1.5 |
      | tool_use | elapsed_ms | huge uint |
      | tool_use | elapsed_ms | huge uint64 |
      | tool_use | elapsed_ms | huge float |
      | tool_use | elapsed_ms | NaN |
      | tool_use | elapsed_ms | +Inf |
      | tool_use | elapsed_ms | float32 1.5 |
      | tool_use | elapsed_ms | float32 huge |
      | tool_use | elapsed_ms | number 1.5 |
      | check_run | wall_ms | huge uint |
      | check_run | wall_ms | huge uint64 |
      | check_run | wall_ms | huge float |
      | check_run | wall_ms | NaN |
      | check_run | wall_ms | +Inf |
      | check_run | wall_ms | float32 1.5 |
      | check_run | wall_ms | float32 huge |
      | check_run | wall_ms | number 1.5 |
      | round | n | huge uint |
      | round | n | huge uint64 |
      | round | n | huge float |
      | round | n | NaN |
      | round | n | +Inf |
      | round | n | float32 1.5 |
      | round | n | float32 huge |
      | round | n | number 1.5 |
      | wait | wall_ms | huge uint |
      | wait | wall_ms | huge uint64 |
      | wait | wall_ms | huge float |
      | wait | wall_ms | NaN |
      | wait | wall_ms | +Inf |
      | wait | wall_ms | float32 1.5 |
      | wait | wall_ms | float32 huge |
      | wait | wall_ms | number 1.5 |

  @REC-2
  Scenario Outline: A reserved name
    Given an open record
    When a well-formed event named "<name>" is written
    Then the event is refused and nothing is written

    Examples:
      | name      |
      | run_start |
      | run_end   |
      |           |

  @REC-3
  Scenario: Oversized strings
    Given an open record
    When a "note" event is written with a text of 4097 bytes
    Then the line holds the hash and the size 4097 instead of the text

  @REC-4
  Scenario Outline: Escaping sidecar
    Given an open record
    When a sidecar file "<name>" is written
    Then it is refused

    Examples:
      | name       |
      | ../x       |
      | /tmp/x     |
      | a/../../x  |

  @REC-5
  Scenario: After close
    Given an open record
    When the record is closed and a "note" event is written
    Then the event is refused and the record has 2 lines
