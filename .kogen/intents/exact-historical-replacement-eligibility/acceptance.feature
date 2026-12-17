Feature: Exact replacement eligibility without step_ownership conflicts
  This reproduces the EU2 Build 006c15c3 and Coordinator b9bb37f5 refusal without the Shape a5b6e7a workaround.
  The repair overlay owns only its feature and step. The card names the Canon feature,
  Context driver and ordinary guard. Keep mixed historical coverage (Context 9ffe7851,
  Doctor 26381d98 and Setup 01a2c03e) rather than relisting files to avoid Canon 0f7f1e4b.
  Expect identical card bytes before and after publication and full original coverage
  in replay, facts and receipt. Accept only the exact signed candidate. Reject unlisted
  lookalikes, overlay originals, marker loss, extra edits, mode drift and links.
  Scenario: Approve mixed historical originals without taking ownership
    Then exact-historical-replacement-eligibility: the coordinator reports "exact mixed replacement and all refusals verified"
