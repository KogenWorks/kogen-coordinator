package contract

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/KogenAI/kogen-coordinator/project"
)

// The Coordinator's own versioned replay conformance fixture. The producer emits the spec and
// evidence bytes; a fresh consumer loads and validates them through the production contract. The
// named paths are the fixture's firstTest and secondTest, paired with the check "behavior".
const (
	replayModelSource = "module model {\n  var expectText: str\n  action init = expectText' = \"ready\"\n  action step = expectText' = \"still ready\"\n  val validText = Set(\"ready\", \"still ready\").contains(expectText)\n  run firstTest = init.expect(expectText == \"ready\")\n  run secondTest = init.then(step).expect(expectText == \"still ready\")\n}\n"
	replayScript      = "#!/bin/sh\ncase \"$1\" in\nfirstTest) cat replay/input.txt ;;\nsecondTest) printf \"still %s\\n\" \"$(cat replay/input.txt)\" ;;\n*) exit 7 ;;\nesac\n"
	replayConfig      = "version: 1\ncommands:\n  checks:\n    - name: behavior\n      run: sh replay/app.sh\n  acceptance:\n    run: sh examples/accept.sh\n    steps_dir: examples/support\n"
	replayIntentMD    = "# Keep fixture bytes\n\nSlug: fixture\nModel: .kogen/intents/fixture/model.qnt invariants=validText seed=114 samples=20 steps=4\nAcceptance:\n- .kogen/intents/fixture/acceptance.feature\n- examples/support/steps.js\n\n## Tests\n- none: fixture only\n\n## Feasibility\n- none\n"
	replayCheck       = "behavior"
	replayFirst       = "firstTest"
	replaySecond      = "secondTest"
	replayInput       = "replay/input.txt"
)

// replayFx is a disposable original checkout with a frozen versioned Intent, its approval, and
// the inputs to produce evidence on a candidate. It uses plain Git through the suite's helpers.
type replayFx struct {
	root        string
	slug        string
	tree        string
	evidenceDir string
	checkpoint  string
	tool        project.ReplayTool
}

func newReplayFx(t *testing.T) *replayFx {
	t.Helper()
	f := newBareFx(t)
	f.write(t, ".gitignore", ".kogen/local/\n")
	f.write(t, ".kogen/project.yaml", replayConfig)
	f.write(t, ".kogen/intents/fixture/intent.md", replayIntentMD)
	f.write(t, ".kogen/intents/fixture/acceptance.feature", "Feature: Fixture\n  Scenario: Show a result\n    Then the result is visible\n")
	f.write(t, "examples/support/steps.js", "// existing step bytes\n")
	f.write(t, ".kogen/intents/fixture/model.qnt", replayModelSource)
	f.write(t, replayInput, "ready\n")
	f.write(t, "replay/app.sh", replayScript)
	f.git(t, "add", ".")
	f.git(t, "commit", "-qm", "fixture snapshot")

	spec := project.ReplaySpec{
		Version: project.ReplayVersion,
		Slug:    fixtureSlug,
		Inputs:  []string{replayInput},
		Obligations: []project.ReplayObligation{
			{Path: replayFirst, Check: replayCheck},
			{Path: replaySecond, Check: replayCheck},
		},
	}
	b, err := project.EncodeReplaySpec(spec, fixtureSlug)
	if err != nil {
		t.Fatal(err)
	}
	f.write(t, project.ReplaySpecPath(fixtureSlug), string(b))

	cfg := must(project.LoadConfig(f.Dir))
	res, ref := project.ResolveReplay(f.Dir, fixtureSlug, cfg)
	if ref != nil {
		t.Fatalf("resolve: %v", ref)
	}
	if err := project.WriteApproval(f.Dir, project.Approval{
		Slug: fixtureSlug, SHA256: res.Hash, Approver: fixtureIdentity,
		ApprovedAt: "2026-11-25T00:00:00Z", SourceProvenance: nil,
	}); err != nil {
		t.Fatal(err)
	}
	return &replayFx{root: f.Dir, slug: fixtureSlug, tree: "candidate-tree-exact", evidenceDir: t.TempDir()}
}

// evidence constructs synthetic records for testing the portable predicates; it does not run Quint or replay a candidate.
func (f *replayFx) evidence(t *testing.T) (*project.ReplayEvidence, map[string][]byte) {
	t.Helper()
	cfg := must(project.LoadConfig(f.root))
	res, ref := project.ResolveReplay(f.root, f.slug, cfg)
	if ref != nil {
		t.Fatalf("resolve: %v", ref)
	}
	sources, err := project.ReplaySourceDigests(f.root, res)
	if err != nil {
		t.Fatal(err)
	}
	modelLog := []byte("typecheck ok\ninvariant validText ok\n")
	firstTrace := []byte(`{"vars":["expectText"],"states":[{"expectText":"ready"}]}`)
	secondTrace := []byte(`{"vars":["expectText"],"states":[{"expectText":"still ready"}]}`)
	firstLog := []byte("ready\n")
	secondLog := []byte("still ready\n")
	artifacts := map[string][]byte{
		"model.log":                   modelLog,
		"witness-firstTest.itf.json":  firstTrace,
		"witness-secondTest.itf.json": secondTrace,
		"replay-firstTest.log":        firstLog,
		"replay-secondTest.log":       secondLog,
	}
	e := &project.ReplayEvidence{
		Version:       project.ReplayVersion,
		Owner:         "kogen-coordinator",
		Slug:          f.slug,
		IntentSHA256:  res.Hash,
		CandidateTree: f.tree,
		Checks:        []project.ReplayCheck{{Name: replayCheck, Run: "sh replay/app.sh"}},
		Sources:       sources,
		Model: project.ReplayModel{
			Path: ".kogen/intents/fixture/model.qnt", Invariants: []string{"validText"},
			Seed: "114", Samples: "20", Steps: "4", Status: 0,
			Log: project.ReplayRef{Name: "model.log", SHA256: project.SHA256Hex(modelLog)},
		},
		Witnesses: []project.ReplayWitness{
			{Path: replayFirst, Check: replayCheck, Expect: "ready\n", Trace: project.ReplayRef{Name: "witness-firstTest.itf.json", SHA256: project.SHA256Hex(firstTrace)}},
			{Path: replaySecond, Check: replayCheck, Expect: "still ready\n", Trace: project.ReplayRef{Name: "witness-secondTest.itf.json", SHA256: project.SHA256Hex(secondTrace)}},
		},
		Replays: []project.ReplayRecord{
			{Path: replayFirst, Check: replayCheck, Command: "sh replay/app.sh firstTest", Status: 0, Observed: "ready\n", Match: true, Log: project.ReplayRef{Name: "replay-firstTest.log", SHA256: project.SHA256Hex(firstLog)}},
			{Path: replaySecond, Check: replayCheck, Command: "sh replay/app.sh secondTest", Status: 0, Observed: "still ready\n", Match: true, Log: project.ReplayRef{Name: "replay-secondTest.log", SHA256: project.SHA256Hex(secondLog)}},
		},
		Tool: project.ReplayTool{Name: "quint", Version: "0.33.0", Executable: project.SHA256Hex([]byte("quint-cli")), Runtime: "v24.21.0"},
	}
	return e, artifacts
}

func (f *replayFx) save(t *testing.T, e *project.ReplayEvidence, artifacts map[string][]byte) {
	t.Helper()
	if err := project.WriteReplayEvidence(f.evidenceDir, e, artifacts); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(f.evidenceDir, project.ReplayManifestName))
	if err != nil {
		t.Fatal(err)
	}
	f.checkpoint = project.SHA256Hex(b)
	f.tool = e.Tool
}

func (f *replayFx) resume(t *testing.T, tree string) *project.ReplayRefusal {
	t.Helper()
	cfg := must(project.LoadConfig(f.root))
	_, _, ref := project.ResumeReplay(f.root, f.slug, tree, f.evidenceDir, f.checkpoint, f.tool, cfg)
	return ref
}

func wantRefusal(t *testing.T, ref *project.ReplayRefusal, subject string, details []string) {
	t.Helper()
	if ref == nil {
		t.Fatalf("expected refusal at %q, got acceptance", subject)
	}
	if ref.Subject != subject {
		t.Fatalf("refusal subject = %q, want %q (%s)", ref.Subject, subject, ref.Reason)
	}
	if !slices.Equal(ref.Details, details) {
		t.Fatalf("refusal details = %q, want %q", ref.Details, details)
	}
}

// TestReplayStatefulPaths consumes the retained Quint ITF event sequences and applies
// each event to the contract fixture; the replay events execute the candidate script.
func TestReplayStatefulPaths(t *testing.T) {
	paths := []string{"exactResumeTest_0", "omittedPathTest_1", "wrongReplayTest_2", "intentDriftTest_3", "candidateDriftTest_4", "checkDriftTest_5", "missingEvidenceTest_6"}
	for _, name := range paths {
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("testdata", "replay-paths", name+".itf.json"))
			if err != nil {
				t.Fatal(err)
			}
			var trace struct {
				States []struct {
					S struct {
						Event   string `json:"event"`
						Outcome string `json:"outcome"`
					} `json:"s"`
				} `json:"states"`
			}
			if err := json.Unmarshal(raw, &trace); err != nil || len(trace.States) == 0 {
				t.Fatalf("invalid trace: %v", err)
			}
			f := newReplayFx(t)
			candidate := filepath.Join(t.TempDir(), "candidate")
			run := func(dir, command string, args ...string) string {
				t.Helper()
				c := exec.Command(command, args...)
				c.Dir = dir
				out, err := c.CombinedOutput()
				if err != nil {
					t.Fatalf("%s %v: %s: %v", command, args, out, err)
				}
				return string(out)
			}
			run(f.root, "git", "add", project.ReplaySpecPath(f.slug))
			run(f.root, "git", "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "enroll fixture")
			run("", "git", "clone", "-q", "--local", f.root, candidate)
			if name == "wrongReplayTest_2" {
				if err := os.WriteFile(filepath.Join(candidate, "replay/app.sh"), []byte(strings.Replace(replayScript, "still %s", "wrong %s", 1)), 0644); err != nil {
					t.Fatal(err)
				}
				run(candidate, "git", "add", "replay/app.sh")
				run(candidate, "git", "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "wrong candidate")
			}
			tree := func() string { return strings.TrimSpace(run(candidate, "git", "rev-parse", "HEAD^{tree}")) }
			f.tree = tree()
			e, _ := f.evidence(t)
			artifacts := map[string][]byte{}
			toolBytes, err := os.ReadFile(filepath.Join("testdata", "replay-fixture", "tool.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(toolBytes, &e.Tool); err != nil {
				t.Fatal(err)
			}
			e.CandidateTree = f.tree
			e.Witnesses = nil
			e.Replays = nil
			modelLog, err := os.ReadFile(filepath.Join("testdata", "replay-fixture", "model.log"))
			if err != nil {
				t.Fatal(err)
			}
			artifacts["model.log"] = modelLog
			e.Model.Log.SHA256 = project.SHA256Hex(modelLog)
			reach := func(path, file string) {
				t.Helper()
				b, err := os.ReadFile(filepath.Join("testdata", "replay-fixture", file))
				if err != nil {
					t.Fatal(err)
				}
				var itf struct {
					States []map[string]any `json:"states"`
				}
				if err = json.Unmarshal(b, &itf); err != nil || len(itf.States) == 0 {
					t.Fatalf("invalid fixture trace: %v", err)
				}
				expect, ok := itf.States[len(itf.States)-1]["expectText"].(string)
				if !ok {
					t.Fatal("missing witness expectation")
				}
				n := "witness-" + path + ".itf.json"
				artifacts[n] = b
				e.Witnesses = append(e.Witnesses, project.ReplayWitness{Path: path, Check: replayCheck, Expect: expect + "\n", Trace: project.ReplayRef{Name: n, SHA256: project.SHA256Hex(b)}})
			}
			replay := func(path string) {
				t.Helper()
				var w project.ReplayWitness
				for _, x := range e.Witnesses {
					if x.Path == path {
						w = x
					}
				}
				if w.Path == "" {
					t.Fatalf("replay without witness %s", path)
				}
				observed := run(candidate, "sh", "replay/app.sh", path)
				n := "replay-" + path + ".log"
				artifacts[n] = []byte(observed)
				e.Replays = append(e.Replays, project.ReplayRecord{Path: path, Check: replayCheck, Command: "sh replay/app.sh " + path, Observed: observed, Match: observed == w.Expect, Log: project.ReplayRef{Name: n, SHA256: project.SHA256Hex([]byte(observed))}})
			}
			for _, state := range trace.States {
				switch state.S.Event {
				case "init":
				case "approve":
					if a, err := project.ReadApproval(f.root, f.slug); err != nil || a == nil || a.SHA256 != e.IntentSHA256 {
						t.Fatal("approval mismatch", err)
					}
				case "verifyModel":
					if e.Model.Status != 0 || len(modelLog) == 0 {
						t.Fatal("missing model verification")
					}
				case "reachFirst":
					reach(replayFirst, "firstTest_0.itf.json")
				case "reachSecond":
					reach(replaySecond, "secondTest_1.itf.json")
				case "replayFirst":
					replay(replayFirst)
					if !e.Replays[len(e.Replays)-1].Match {
						t.Fatal("first replay mismatch")
					}
				case "replaySecond":
					replay(replaySecond)
					if !e.Replays[len(e.Replays)-1].Match {
						t.Fatal("second replay mismatch")
					}
				case "wrongReplay":
					replay(replaySecond)
					if e.Replays[len(e.Replays)-1].Match {
						t.Fatal("wrong result matched")
					}
				case "save":
					f.save(t, e, artifacts)
				case "editIntent":
					appendFile(t, f.root, ".kogen/intents/fixture/intent.md", "\r\n")
				case "editCandidate":
					appendFile(t, candidate, "replay/app.sh", "# changed\n")
					run(candidate, "git", "add", "replay/app.sh")
					run(candidate, "git", "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "changed")
					f.tree = tree()
				case "editChecks":
					writeFile(t, f.root, ".kogen/local/checks.yaml", "checks:\n  - name: behavior\n    run: sh ./replay/app.sh\n")
				case "loseEvidence":
					if err := os.RemoveAll(f.evidenceDir); err != nil {
						t.Fatal(err)
					}
				case "resume":
					request, err := json.Marshal(struct {
						Root, Slug, Tree, Dir, Checkpoint string
						Tool                              project.ReplayTool
					}{f.root, f.slug, f.tree, f.evidenceDir, f.checkpoint, f.tool})
					if err != nil {
						t.Fatal(err)
					}
					result := filepath.Join(t.TempDir(), "result.json")
					cmd := exec.Command(os.Args[0], "-test.run=^TestReplayFreshConsumer$")
					cmd.Env = append(os.Environ(), "REPLAY_FIXTURE_CONSUMER=1", "REPLAY_FIXTURE_REQUEST="+string(request), "REPLAY_FIXTURE_RESULT="+result)
					if out, err := cmd.CombinedOutput(); err != nil {
						t.Fatalf("fresh consumer: %s: %v", out, err)
					}
					b, err := os.ReadFile(result)
					if err != nil {
						t.Fatal(err)
					}
					var ref *project.ReplayRefusal
					if err := json.Unmarshal(b, &ref); err != nil {
						t.Fatal(err)
					}
					if (ref == nil) != (state.S.Outcome == "accepted") {
						t.Fatalf("model outcome %s, refusal %v", state.S.Outcome, ref)
					}
					if ref != nil {
						want := map[string]string{"omittedPathTest_1": replaySecond, "wrongReplayTest_2": replaySecond, "intentDriftTest_3": "Intent", "candidateDriftTest_4": "candidate", "checkDriftTest_5": replayCheck, "missingEvidenceTest_6": "evidence"}[name]
						if ref.Subject != want {
							t.Fatalf("refusal at %q, want %q", ref.Subject, want)
						}
						if want == replaySecond && !slices.Equal(ref.Details, []string{replayCheck}) {
							t.Fatalf("refusal checks: %q", ref.Details)
						}
					}
				default:
					t.Fatalf("unknown model event %q", state.S.Event)
				}
			}
		})
	}
}

// TestReplayResolutionAndOutsideLink pins exact versioned path/ownership resolution and the
// original baseline selection, then refuses a registered input replaced by an outside link.
func TestReplayResolutionAndOutsideLink(t *testing.T) {
	f := newReplayFx(t)
	cfg := must(project.LoadConfig(f.root))
	res, ref := project.ResolveReplay(f.root, f.slug, cfg)
	if ref != nil {
		t.Fatalf("resolve: %v", ref)
	}
	want := []string{
		".kogen/intents/fixture/acceptance.feature",
		".kogen/intents/fixture/intent.md",
		".kogen/intents/fixture/model.qnt",
		".kogen/intents/fixture/replay.json",
		".kogen/project.yaml",
		"examples/support/steps.js",
		replayInput,
	}
	if !slices.Equal(res.Paths, want) {
		t.Fatalf("resolved paths = %q, want %q", res.Paths, want)
	}
	// The versioned hash reuses the legacy path/byte digest algorithm over the exact input set.
	equal(t, "versioned hash", res.Hash, project.Hash(f.root, want))
	if res.Spec == nil || len(res.Spec.Obligations) != 2 {
		t.Fatalf("spec not resolved: %+v", res.Spec)
	}

	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("ready\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(f.root, replayInput)
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, target); err != nil {
		t.Fatal(err)
	}
	_, ref = project.ResolveReplay(f.root, f.slug, cfg)
	wantRefusal(t, ref, replayInput, []string{})
}

// TestReplaySpecValidation exercises the spec encoder/reader with good and bad inputs: version,
// slug ownership, duplicate identities and exact registered paths.
func TestReplaySpecValidation(t *testing.T) {
	good := project.ReplaySpec{
		Version: project.ReplayVersion, Slug: fixtureSlug, Inputs: []string{replayInput},
		Obligations: []project.ReplayObligation{{Path: replayFirst, Check: replayCheck}},
	}
	b, err := project.EncodeReplaySpec(good, fixtureSlug)
	if err != nil {
		t.Fatalf("encode good: %v", err)
	}
	back, err := project.DecodeReplaySpec(b, fixtureSlug)
	if err != nil || back.Slug != fixtureSlug || len(back.Obligations) != 1 {
		t.Fatalf("round trip: %+v %v", back, err)
	}
	bad := []struct {
		name string
		spec project.ReplaySpec
	}{
		{"unknown version", project.ReplaySpec{Version: 2, Slug: fixtureSlug, Obligations: good.Obligations}},
		{"foreign slug", project.ReplaySpec{Version: 1, Slug: "other", Obligations: good.Obligations}},
		{"no obligations", project.ReplaySpec{Version: 1, Slug: fixtureSlug}},
		{"duplicate input", project.ReplaySpec{Version: 1, Slug: fixtureSlug, Inputs: []string{replayInput, replayInput}, Obligations: good.Obligations}},
		{"traversal input", project.ReplaySpec{Version: 1, Slug: fixtureSlug, Inputs: []string{"../outside.txt"}, Obligations: good.Obligations}},
		{"duplicate path", project.ReplaySpec{Version: 1, Slug: fixtureSlug, Obligations: []project.ReplayObligation{{Path: replayFirst, Check: replayCheck}, {Path: replayFirst, Check: replayCheck}}}},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := project.EncodeReplaySpec(tc.spec, fixtureSlug); err == nil {
				t.Fatalf("expected refusal for %s", tc.name)
			}
		})
	}
	if _, err := project.DecodeReplaySpec([]byte(`{"version":1,"slug":"fixture","inputs":[],"obligations":[{"path":"firstTest","check":"behavior"}],"extra":1}`), fixtureSlug); err == nil {
		t.Fatal("unknown member accepted")
	}
}

// TestReplayCheckIdentity exercises the ordered effective-check predicate: exact match, a
// same-name command override, reordering and missing/extra checks.
func TestReplayCheckIdentity(t *testing.T) {
	e := &project.ReplayEvidence{Checks: []project.ReplayCheck{
		{Name: "behavior", Run: "sh replay/app.sh"}, {Name: "lint", Run: "sh lint.sh"},
	}}
	same := []project.Check{{Name: "behavior", Run: "sh replay/app.sh"}, {Name: "lint", Run: "sh lint.sh"}}
	if ref := project.ExactChecks(e, same); ref != nil {
		t.Fatalf("exact checks refused: %v", ref)
	}
	override := []project.Check{{Name: "behavior", Run: "sh ./replay/app.sh"}, {Name: "lint", Run: "sh lint.sh"}}
	wantRefusal(t, project.ExactChecks(e, override), "behavior", []string{})
	reordered := []project.Check{{Name: "lint", Run: "sh lint.sh"}, {Name: "behavior", Run: "sh replay/app.sh"}}
	if ref := project.ExactChecks(e, reordered); ref == nil {
		t.Fatal("reordered checks accepted")
	}
	missing := []project.Check{{Name: "behavior", Run: "sh replay/app.sh"}}
	if ref := project.ExactChecks(e, missing); ref == nil {
		t.Fatal("missing check accepted")
	}
}

// TestReplayEvidenceValidation exercises manifest version/reference validation and the retained
// artifact digest predicate with good and bad inputs.
func TestReplayEvidenceValidation(t *testing.T) {
	f := newReplayFx(t)
	e, artifacts := f.evidence(t)
	f.save(t, e, artifacts)
	manifest, err := os.ReadFile(filepath.Join(f.evidenceDir, project.ReplayManifestName))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	loaded, err := project.DecodeReplayEvidence(manifest)
	if err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if ref := project.ValidateReplayReferences(f.evidenceDir, loaded); ref != nil {
		t.Fatalf("references refused: %v", ref)
	}
	// Tamper with a retained artifact: the recomputed digest no longer matches.
	if err := os.WriteFile(filepath.Join(f.evidenceDir, "replay-firstTest.log"), []byte("tampered\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wantRefusal(t, project.ValidateReplayReferences(f.evidenceDir, loaded), "evidence", []string{})
	// Restore the tampered artifact so the missing-artifact check stands alone.
	f.save(t, e, artifacts)
	// A missing artifact refuses the evidence.
	if err := os.Remove(filepath.Join(f.evidenceDir, "model.log")); err != nil {
		t.Fatal(err)
	}
	wantRefusal(t, project.ValidateReplayReferences(f.evidenceDir, loaded), "evidence", []string{})

	// Unknown version, unknown member and a malformed digest are refused on decode.
	badManifests := []string{
		`{"version":2}`,
		`{"version":1,"owner":"kogen-coordinator","slug":"fixture","intent_sha256":"zz","candidate_tree":"t","checks":[],"sources":[],"model":{},"witnesses":[],"replays":[],"tool":{"name":"quint","version":"0.33.0"}}`,
	}
	for _, m := range badManifests {
		if _, err := project.DecodeReplayEvidence([]byte(m)); err == nil {
			t.Fatalf("bad manifest accepted: %s", m)
		}
	}
}

func appendFile(t *testing.T, root, rel, extra string) {
	t.Helper()
	path := filepath.Join(root, rel)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(b, []byte(extra)...), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A retained manifest must describe the approved source bytes and a successful
// verification of the declared model, not merely name the same files.
func TestReplayRejectsInconsistentProof(t *testing.T) {
	for _, tc := range []struct {
		name, subject string
		mutate        func(*project.ReplayEvidence)
	}{
		{"source digest", "Intent", func(e *project.ReplayEvidence) { e.Sources[0].SHA256 = project.SHA256Hex([]byte("different")) }},
		{"model failure", ".kogen/intents/fixture/model.qnt", func(e *project.ReplayEvidence) { e.Model.Status = 1 }},
		{"model bounds", ".kogen/intents/fixture/model.qnt", func(e *project.ReplayEvidence) { e.Model.Seed = "1" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newReplayFx(t)
			e, a := f.evidence(t)
			tc.mutate(e)
			f.save(t, e, a)
			wantRefusal(t, f.resume(t, f.tree), tc.subject, []string{})
		})
	}
}

func TestReplayCheckpointAndToolDrift(t *testing.T) {
	f := newReplayFx(t)
	e, artifacts := f.evidence(t)
	f.save(t, e, artifacts)
	if ref := f.resume(t, f.tree); ref != nil {
		t.Fatal(ref)
	}
	f.tool.Executable = project.SHA256Hex([]byte("new tool"))
	wantRefusal(t, f.resume(t, f.tree), "evidence", []string{})
	f.tool = e.Tool
	e.Owner = "different-owner"
	if err := project.WriteReplayEvidence(f.evidenceDir, e, artifacts); err != nil {
		t.Fatal(err)
	}
	wantRefusal(t, f.resume(t, f.tree), "evidence", []string{})
	f.checkpoint = ""
	wantRefusal(t, f.resume(t, f.tree), "evidence", []string{})
}

// TestReplayFreshConsumer is invoked in a separate process by the stateful fixture.
func TestReplayFreshConsumer(t *testing.T) {
	if os.Getenv("REPLAY_FIXTURE_CONSUMER") != "1" {
		return
	}
	var request struct {
		Root, Slug, Tree, Dir, Checkpoint string
		Tool                              project.ReplayTool
	}
	if err := json.Unmarshal([]byte(os.Getenv("REPLAY_FIXTURE_REQUEST")), &request); err != nil {
		t.Fatal(err)
	}
	cfg, err := project.LoadConfig(request.Root)
	if err != nil {
		t.Fatal(err)
	}
	_, _, ref := project.ResumeReplay(request.Root, request.Slug, request.Tree, request.Dir, request.Checkpoint, request.Tool, cfg)
	b, err := json.Marshal(ref)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv("REPLAY_FIXTURE_RESULT"), b, 0600); err != nil {
		t.Fatal(err)
	}
}
