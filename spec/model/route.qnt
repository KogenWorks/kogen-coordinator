module route {
  var calls: List[str]
  var inputs: List[str]
  var phase: str
  var drifts: int
  var outcome: str

  action init = {
    nondet entry = Set("cycle", "commit_failed", "review_only", "review", "review_fresh").oneOf()
    all {
      inputs' = List(entry),
      calls' = List(),
      drifts' = 0,
      outcome' = "",
      phase' = if (entry == "cycle") "verify" else if (entry == "commit_failed") "approved"
               else if (entry == "review_only" or entry == "review_fresh") "fresh" else "continue",
    }
  }

  action keep = all { drifts' = drifts, outcome' = outcome }

  action verify = all {
    phase == "verify",
    nondet green = Set("green", "red").oneOf()
    all {
      inputs' = inputs.append(green),
      calls' = calls.append("verify"),
      drifts' = drifts,
      phase' = if (green == "green") "review" else "done",
      outcome' = if (green == "green") "" else if (inputs[0] == "cycle") "feedback" else "error",
    }
  }

  action move(name: str, src: str, dst: str): bool = all {
    phase == src,
    calls' = calls.append(name),
    inputs' = inputs,
    phase' = dst,
    keep,
  }

  action commit = all {
    or { phase == "commit", phase == "recommit" },
    nondet drifted = Set("landed", "drifted").oneOf()
    all {
      inputs' = inputs.append(drifted),
      calls' = calls.append("commit"),
      drifts' = if (drifted == "drifted") drifts + 1 else drifts,
      phase' = if (drifted == "landed" or phase == "recommit" or drifts + 1 >= 3) "done" else "verify",
      outcome' = if (drifted == "landed") "landed" else if (phase == "recommit") "refused"
                 else if (drifts + 1 >= 3) "error" else "",
    }
  }

  action done = all { phase == "done", calls' = calls, inputs' = inputs, phase' = phase, keep }

  action step = any {
    verify,
    move("review", "review", "commit"),
    move("fresh", "fresh", "review"),
    move("continue", "continue", "commit"),
    move("approved", "approved", "recommit"),
    commit,
    done,
  }

  val bounded = drifts <= 3
  val reviewedBeforeCommit = calls.indices().forall(i =>
    calls[i] == "commit" implies (i > 0 and Set("review", "continue", "approved").contains(calls[i-1])))
}
