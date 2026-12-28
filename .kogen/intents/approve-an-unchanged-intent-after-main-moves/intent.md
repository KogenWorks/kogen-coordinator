# Approve an unchanged intent after main moves

Slug: approve-an-unchanged-intent-after-main-moves
Model: not applicable — the request is the whole contract
Acceptance:

## Feasibility

- none

## Source comparison

- addressed: the request below is the whole contract, quoted unchanged.

## Request

### approve-an-unchanged-intent-after-main-moves

### Problem
An Intent was approved, its Build did not land, and main moved. Shaping the same request again writes the same Intent and a new source receipt for the new base. `kogen intent approve` then refuses with `candidate/source_provenance_changed`, although the receipt the old approval names is still kept in the history beside the current one. No command recovers it, so the slug can never be built again on that checkout.

### Need
A stale approval, one whose base is no longer HEAD, is checked against the receipt it names wherever it is kept, so a fresh approval of the unchanged Intent succeeds. A damaged or missing receipt is still refused, and an approval that is current is still checked as it stands.

### Acceptance
1. A project where an Intent was shaped and approved, then got one new commit, then the same request was shaped again: `kogen intent approve <slug>` shows the review card and no `source_provenance_changed`.
2. The same project with the earlier receipt deleted from the history: `kogen intent approve <slug>` still refuses with `source_provenance_changed`.
