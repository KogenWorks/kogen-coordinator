Feature: Superseded exact replacement eligibility
  This feature once verified exact historical replacements. Intent-declared
  protected file edits replaced that mechanism, so only the retained driver's
  exclusion from ordinary builds is left to check.
  Scenario: Approve mixed historical originals without taking ownership
    Then exact-historical-replacement-eligibility: the superseded driver stays out of ordinary Go builds
