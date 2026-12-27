# kogen-coordinator living spec

Run `sh spec/check.sh` from any directory. It needs Go, Git and the module cache; it opens no network connection and reads no user configuration.

- `prose/`: the promises, each with an ID.
- `features/`: one scenario per ID, run against the exported Go API.
- `model/route.qnt`: the Quint model of Build routing. `model/traces/route.json` holds its distinct finished runs, and the `@RTE-1` scenario replays every one through `route.Cycle` and `route.Resume`.
- `*_test.go`: the runner and step bindings, built only with the `spec` tag.

The run fails on a promise without a scenario, a scenario without a promise, a step without a binding, a binding no step uses, and a scenario without `Then`.

Regenerate the traces after a model change:

```sh
quint run spec/model/route.qnt --invariants bounded reviewedBeforeCommit --max-samples=3000 --n-traces=300 --max-steps=14 --seed=11 --out-itf='/tmp/t_{seq}.itf.json'
```

Each distinct finished run is kept as its inputs, calls and outcome.

Covered: routing, the Build lock, the Build commit, configuration, protected paths, approvals, Intent stages, Studio rule snapshots and the run record. Other packages and behaviour are held by `go test ./...` alone.
