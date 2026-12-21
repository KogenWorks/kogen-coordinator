Feature: Run record contract in package record

  This feature exercises the record package's file creation, line envelope,
  standard-event validation, oversized string hashing, sidecar file storage,
  concurrency, run_end summary folding, and non-fatal write errors.

  Scenario: Open creates a 0600 record file with the run_start line
    Given run-record-contract: an empty temporary checkout root
    When run-record-contract: the driver runs "open"
    Then run-record-contract: the record file exists with mode 0600 inside a 0700 directory
    And run-record-contract: the record has 1 line with run_start for command "shape" and intent "demo-feature"

  Scenario: Close folds model_turn usage and counts null usage in unknown_requests
    Given run-record-contract: an empty temporary checkout root
    When run-record-contract: the driver runs "usage"
    Then run-record-contract: the last line is run_end with build usage input 1000, output 120, and unknown_requests 1
    And run-record-contract: run_end folds tool_calls, last check_run per name, rounds, and waits

  Scenario: Concurrent goroutines produce contiguous sequence numbers and valid JSON
    Given run-record-contract: an empty temporary checkout root
    When run-record-contract: the driver runs "concurrent"
    Then run-record-contract: the record has 202 valid JSON lines with seq 1 to 202 without gaps

  Scenario: Malformed standard events are refused and add no line
    Given run-record-contract: an empty temporary checkout root
    When run-record-contract: the driver runs "malformed"
    Then run-record-contract: the malformed model_turn and tool_use events are refused and add no line

  Scenario: Oversized event string is hashed and File writes a 0600 sidecar
    Given run-record-contract: an empty temporary checkout root
    When run-record-contract: the driver runs "large"
    Then run-record-contract: the 5000-byte event field is stored without raw text as payload_sha256 and payload_bytes 5000
    And run-record-contract: the sidecar file exists with mode 0600 at its returned checkout-relative path

  Scenario: Close normalizes first_error and rejects a second Close or later Event
    Given run-record-contract: an empty temporary checkout root
    When run-record-contract: the driver runs "close"
    Then run-record-contract: run_end stores one first_error line with the checkout root shown as dot and second Close adds no line

  Scenario: Write errors never fail the run and Err reports the first one
    Given run-record-contract: a temporary checkout root with a non-writable records path
    When run-record-contract: the driver runs "write_error"
    Then run-record-contract: Open, Event, and Close do not fail the run and Err reports the first write error
