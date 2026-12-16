Feature: Reduce the coordinator Go surface without losing used contracts

  Scenario: Remove obsolete files and dependencies across platform sources and tests
    Then simplify-kogen-coordinator: these files are absent
      | durable/run_store.go           |
      | durable/run_store_test.go      |
      | durable/run_store_lock_test.go |
      | project/edits.go               |

  Scenario: Consumers see only the retained side of each change
    Then simplify-kogen-coordinator: the Go packages and their pins respect this inventory
      | package  | removed                                                                                                            | retained                                                                                              |
      | durable  | RunStore OpenRunStore OverrideRunLockWait RunLockWait RunRecord RunEvent storedRun                                  | Sync SkipSyncInTests ObserveSyncInTests                                                               |
      | git      | ProcessBirth formatBirth osStartTime AcquireBuildStrict ErrBuildLockExists sameEntry strict DiffAll Unignored IndexBytes | osProcess observeProcess runPS psFailure sameFile AcquireBuild Diff SaveIndex RestoreIndex IndexPath |
      | project  | Owner() OwnerFacts RunCheckBaseline OwnedByIntent BuildEdits LoadReplayEvidence                                      | WriteJSONAtomic CheckRunner DecodeReplayEvidence WriteReplayEvidence ValidateReplayReferences         |
      | contract | OpenRunStore RunStore OwnerFacts ProcessBirth AcquireBuildStrict ErrBuildLockExists DiffAll Unignored IndexBytes RunCheckBaseline OwnedByIntent BuildEdits LoadReplayEvidence | TestIndexCustody TestTreeEntriesChangedAndDiff TestReplayEvidenceValidation |
