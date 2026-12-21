module run_record {
  var seq: int
  var lines: int
  var closed: bool
  var endLines: int
  var knownInput: int
  var unknownRequests: int
  var modelTurns: int
  var hasWriteErr: bool

  val SeqMatchesLines = seq == lines and seq >= 1
  val SingleRunEnd = (not(closed) and endLines == 0) or (closed and endLines == 1)
  val ClosedStopsAppends = endLines <= 1 and lines >= 1 + endLines
  val UsageAccounting = knownInput >= 0 and unknownRequests >= 0 and unknownRequests <= modelTurns

  action init = all {
    seq' = 1,
    lines' = 1,
    closed' = false,
    endLines' = 0,
    knownInput' = 0,
    unknownRequests' = 0,
    modelTurns' = 0,
    hasWriteErr' = false,
  }

  action eventKnownTurn = all {
    not(closed),
    seq' = seq + 1,
    lines' = lines + 1,
    closed' = closed,
    endLines' = endLines,
    knownInput' = knownInput + 1000,
    unknownRequests' = unknownRequests,
    modelTurns' = modelTurns + 1,
    hasWriteErr' = hasWriteErr,
  }

  action eventNullTurn = all {
    not(closed),
    seq' = seq + 1,
    lines' = lines + 1,
    closed' = closed,
    endLines' = endLines,
    knownInput' = knownInput,
    unknownRequests' = unknownRequests + 1,
    modelTurns' = modelTurns + 1,
    hasWriteErr' = hasWriteErr,
  }

  action eventMalformed = all {
    seq' = seq,
    lines' = lines,
    closed' = closed,
    endLines' = endLines,
    knownInput' = knownInput,
    unknownRequests' = unknownRequests,
    modelTurns' = modelTurns,
    hasWriteErr' = hasWriteErr,
  }

  action eventAfterClose = all {
    closed,
    seq' = seq,
    lines' = lines,
    closed' = closed,
    endLines' = endLines,
    knownInput' = knownInput,
    unknownRequests' = unknownRequests,
    modelTurns' = modelTurns,
    hasWriteErr' = hasWriteErr,
  }

  action closeFirst = all {
    not(closed),
    seq' = seq + 1,
    lines' = lines + 1,
    closed' = true,
    endLines' = endLines + 1,
    knownInput' = knownInput,
    unknownRequests' = unknownRequests,
    modelTurns' = modelTurns,
    hasWriteErr' = hasWriteErr,
  }

  action closeAgain = all {
    closed,
    seq' = seq,
    lines' = lines,
    closed' = closed,
    endLines' = endLines,
    knownInput' = knownInput,
    unknownRequests' = unknownRequests,
    modelTurns' = modelTurns,
    hasWriteErr' = hasWriteErr,
  }

  action writeFail = all {
    seq' = seq,
    lines' = lines,
    closed' = closed,
    endLines' = endLines,
    knownInput' = knownInput,
    unknownRequests' = unknownRequests,
    modelTurns' = modelTurns,
    hasWriteErr' = true,
  }

  action step = any {
    eventKnownTurn,
    eventNullTurn,
    eventMalformed,
    eventAfterClose,
    closeFirst,
    closeAgain,
    writeFail,
  }
}
