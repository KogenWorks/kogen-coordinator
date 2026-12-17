package contract

import (
	"encoding/base64"
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/KogenAI/kogen-coordinator/project"
)

// approval-path and approval-json: kogen cli/approve_deadline_test.go and kogen-shaping
// shape/approve_test.go read and write the approval of an Intent.
func TestApprovalPathAndJSON(t *testing.T) {
	root := t.TempDir()
	equal(t, "ApprovalPath", project.ApprovalPath(root, "s"), filepath.Join(root, ".kogen", "local", "approvals", "s.json"))

	a := project.Approval{Slug: "s", SHA256: "h", Approver: "A <a@example.invalid>", ApprovedAt: "2026-11-03T00:00:00Z"}
	b, err := project.EncodeApproval(a)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "EncodeApproval", string(b), `{"slug":"s","sha256":"h","approver":"A <a@example.invalid>","approved_at":"2026-11-03T00:00:00Z","source_provenance":null}`+"\n")

	based := a
	based.Base = "abc123"
	based.SourceProvenance = map[string]any{"path": "p", "sha256": "d"}
	b, err = project.EncodeApproval(based)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "EncodeApproval with base", string(b),
		`{"slug":"s","sha256":"h","base":"abc123","approver":"A <a@example.invalid>","approved_at":"2026-11-03T00:00:00Z","source_provenance":{"path":"p","sha256":"d"}}`+"\n")

	if got, err := project.ReadApproval(root, "s"); got != nil || err != nil {
		t.Fatalf("ReadApproval without a file = %+v, %v", got, err)
	}
	for _, want := range []project.Approval{a, based} {
		if err := project.WriteApproval(root, want); err != nil {
			t.Fatal(err)
		}
		got, err := project.ReadApproval(root, "s")
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(*got, want) {
			t.Fatalf("ReadApproval = %+v, want %+v", *got, want)
		}
		equal(t, "approval file", readFile(t, project.ApprovalPath(root, "s")), mustEncode(t, want))
	}
	equal(t, "Slug", based.Slug, "s")
	equal(t, "SHA256", based.SHA256, "h")
	equal(t, "Base", based.Base, "abc123")
	equal(t, "Approver", based.Approver, "A <a@example.invalid>")
	equal(t, "ApprovedAt", based.ApprovedAt, "2026-11-03T00:00:00Z")
	equal(t, "SourceProvenance", based.SourceProvenance["path"], any("p"))

	if err := os.WriteFile(project.ApprovalPath(root, "s"), []byte("not an approval"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := project.ReadApproval(root, "s"); got != nil || err == nil {
		t.Fatalf("ReadApproval of a damaged file = %+v, %v", got, err)
	}
}

func mustEncode(t *testing.T, a project.Approval) string {
	t.Helper()
	return string(must(project.EncodeApproval(a)))
}

// hash-line: kogen cli/buildprogram/helper_test.go and kogen-verification verify/readiness_test.go
// recompute the approval hash; the line is <path>\0<digest>\n in path order.
func TestHashIsTheDigestOfPathDigestLines(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "b.txt", "bee\n")
	writeFile(t, root, "a/z.txt", "")
	paths := []string{"b.txt", "gone.txt", "a/z.txt"}

	digest := func(rel string) string {
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			return "missing"
		}
		return sha256Hex(b)
	}
	var lines strings.Builder
	for _, p := range []string{"a/z.txt", "b.txt", "gone.txt"} {
		lines.WriteString(p + "\x00" + digest(p) + "\n")
	}
	want := sha256Hex([]byte(lines.String()))
	equal(t, "Hash", project.Hash(root, paths), want)
	equal(t, "Hash is order independent", project.Hash(root, []string{"gone.txt", "a/z.txt", "b.txt"}), want)
	equal(t, "missing", digest("gone.txt"), "missing")
	equal(t, "Hash of nothing", project.Hash(root, nil), sha256Hex(nil))
	writeFile(t, root, "b.txt", "changed\n")
	if project.Hash(root, paths) == want {
		t.Fatal("Hash ignores the content")
	}
}

// baseline-order and protect-glob: kogen-shaping shape/approve_test.go.
func TestBaselineOrderAndProtectGlobs(t *testing.T) {
	f := newProjectFx(t)
	f.write(t, ".kogen/intents/fixture/intent.md", strings.Replace(fixtureIntentMD,
		"- features/steps/fixture_steps.js\n", "- features/steps/zz_steps.js\n- features/steps/aa_steps.js\n", 1))
	f.write(t, "features/steps/zz_steps.js", "// zz\n")
	f.write(t, "features/steps/aa_steps.js", "// aa\n")
	f.write(t, ".kogen/intents/fixture/notes.md", "notes\n")
	f.write(t, ".kogen/intents/fixture/b.txt", "b\n")
	f.write(t, "x.cfg", "x\n")
	f.write(t, "a/b/x.cfg", "x\n")
	f.write(t, "y.cfg", "y\n")
	f.write(t, "cfg/one", "1\n")
	f.write(t, "cfg/two/deep", "2\n")
	f.write(t, "ignored.cfg", "ignored\n")
	f.write(t, ".gitignore", ".kogen/local/\nignored.cfg\n")
	cfg := &project.Config{Protect: []string{"**/x.cfg", "cfg/", "features/steps/aa_steps.js", "ignored.cfg"}}

	protected, err := project.Protected(f.Dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	equalList(t, "Protected", protected, []string{"a/b/x.cfg", "cfg/one", "cfg/two/deep", "features/steps/aa_steps.js", "x.cfg"})
	none, err := project.Protected(f.Dir, &project.Config{})
	if err != nil || len(none) != 0 {
		t.Fatalf("Protected without patterns = %q, %v", none, err)
	}

	got, err := project.Baseline(f.Dir, "fixture", cfg)
	if err != nil {
		t.Fatal(err)
	}
	equalList(t, "Baseline", got, []string{
		".kogen/intents/fixture/intent.md", ".kogen/intents/fixture/acceptance.feature",
		"features/steps/zz_steps.js", "features/steps/aa_steps.js",
		".kogen/intents/fixture/b.txt", ".kogen/intents/fixture/notes.md",
		".kogen/project.yaml",
		"a/b/x.cfg", "cfg/one", "cfg/two/deep", "x.cfg",
	})
	if !slices.IsSorted(got[7:]) {
		t.Fatalf("protect matches are not sorted: %q", got[7:])
	}
}

// kogen cli/buildprogram/helper_test.go and kogen-shaping shape/approve_test.go write the
// approval for the hash of the Baseline.
func TestApprovalOfTheBaselineHash(t *testing.T) {
	f := newProjectFx(t)
	cfg := must(project.LoadConfig(f.Dir))
	paths := must(project.Baseline(f.Dir, "fixture", cfg))
	hash := project.Hash(f.Dir, paths)
	if err := project.WriteApproval(f.Dir, project.Approval{Slug: "fixture", SHA256: hash, Approver: fixtureIdentity, ApprovedAt: "2026-11-03T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	approval := must(project.ReadApproval(f.Dir, "fixture"))
	equal(t, "approved hash", approval.SHA256, hash)
	f.write(t, "guard.cfg", "changed\n")
	if project.Hash(f.Dir, must(project.Baseline(f.Dir, "fixture", cfg))) == approval.SHA256 {
		t.Fatal("a changed protected file keeps the approval hash")
	}
}

// Shape and Build share exact card input and the ordinary persisted approval. The candidate
// needs neither a Git repository nor the original receipt and cannot choose its baseline.
func TestApprovalOfExactProtectedReplacement(t *testing.T) {
	f := newProjectFx(t)
	sidecar := project.IntentDir(fixtureSlug) + "/protected-changes.json"
	replacement := strings.Replace(fixtureConfig, "protect:\n  - guard.cfg", "protect: []", 1)
	b64 := base64.StdEncoding.EncodeToString
	proposal := " [\n  {\"path\":\".kogen/project.yaml\",\"before\":\"" + b64([]byte(fixtureConfig)) +
		"\",\"after\":\"" + b64([]byte(replacement)) + "\"}\n ]\n"
	f.write(t, sidecar, proposal)
	i := must(project.LoadIntent(f.Dir, fixtureSlug))
	card := must(i.ProtectedDiff())
	equal(t, "card bytes", string(card), proposal)
	var rows []struct{ Path, Before, After string }
	if err := json.Unmarshal(card, &rows); err != nil {
		t.Fatal(err)
	}
	equal(t, "card path", rows[0].Path, project.ConfigPath)
	equal(t, "card before", string(must(base64.StdEncoding.DecodeString(rows[0].Before))), fixtureConfig)
	equal(t, "card after", string(must(base64.StdEncoding.DecodeString(rows[0].After))), replacement)

	cfg := must(project.LoadConfig(f.Dir))
	paths := must(project.Baseline(f.Dir, fixtureSlug, cfg))
	hash := project.Hash(f.Dir, paths)
	if err := project.CaptureSource(f.Dir, fixtureSlug, cfg, project.ShapeSource{
		Request: "Replace configuration", Origin: must(project.CaptureOrigin(f.Dir, cfg)),
	}); err != nil {
		t.Fatal(err)
	}
	ref := must(project.BindSource(f.Dir, fixtureSlug))
	equal(t, "receipt contract", ref.ContractSHA256, hash)
	approval := project.Approval{Slug: fixtureSlug, Base: f.Head(), SHA256: hash,
		Approver: fixtureIdentity, ApprovedAt: "2026-11-03T00:00:00Z",
		SourceProvenance: ref.Map(), ProtectedDiffSHA256: sha256Hex(card)}
	persist := func(t *testing.T, a project.Approval) *project.Approval {
		t.Helper()
		if err := project.WriteApproval(f.Dir, a); err != nil {
			t.Fatal(err)
		}
		return must(project.ReadApproval(f.Dir, fixtureSlug))
	}
	signed := persist(t, approval)
	approvalPath := project.ApprovalPath(f.Dir, fixtureSlug)
	wire := readFile(t, approvalPath)
	var fields map[string]any
	if err := json.Unmarshal([]byte(wire), &fields); err != nil {
		t.Fatal(err)
	}
	equal(t, "wire marker", fields["protected_diff_sha256"], any(sha256Hex([]byte(proposal))))
	equal(t, "signed original full baseline", signed.SHA256, hash)

	candidate := t.TempDir()
	for _, p := range paths {
		writeFile(t, candidate, p, readFile(t, filepath.Join(f.Dir, p)))
	}
	writeFile(t, candidate, project.ConfigPath, replacement)
	if err := signed.ValidateProtectedCandidate(f.Dir, fixtureSlug, candidate); err != nil {
		t.Fatal(err)
	}
	equal(t, "approval unchanged", readFile(t, approvalPath), wire)
	equal(t, "receipt unchanged", must(project.BindSource(f.Dir, fixtureSlug)).Equal(ref), true)
	equal(t, "original configuration untouched", readFile(t, filepath.Join(f.Dir, project.ConfigPath)), fixtureConfig)
	equal(t, "candidate configuration untouched", readFile(t, filepath.Join(candidate, project.ConfigPath)), replacement)

	refuses := func(t *testing.T, a *project.Approval, slug string) {
		t.Helper()
		if a.ValidateProtectedCandidate(f.Dir, slug, candidate) == nil {
			t.Fatal("candidate unexpectedly matched")
		}
	}
	refuses(t, nil, fixtureSlug)
	refuses(t, signed, "other")
	for _, tc := range []struct {
		name string
		edit func(*project.Approval)
	}{
		{"missing base", func(a *project.Approval) { a.Base = "" }},
		{"wrong marker", func(a *project.Approval) { a.ProtectedDiffSHA256 = strings.Repeat("0", 64) }},
		{"wrong receipt binding", func(a *project.Approval) { a.SourceProvenance["contract_sha256"] = strings.Repeat("0", 64) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := approval
			a.SourceProvenance = maps.Clone(a.SourceProvenance)
			tc.edit(&a)
			refuses(t, persist(t, a), fixtureSlug)
		})
	}
	signed = persist(t, approval)
	t.Run("candidate proposal changed", func(t *testing.T) {
		writeFile(t, candidate, sidecar, proposal+"\n")
		refuses(t, signed, fixtureSlug)
		writeFile(t, candidate, sidecar, proposal)
	})
	t.Run("target mode changed", func(t *testing.T) {
		p := filepath.Join(candidate, project.ConfigPath)
		original := must(os.Stat(p)).Mode()
		if err := os.Chmod(p, original|fs.FileMode(0o100)); err != nil {
			t.Fatal(err)
		}
		refuses(t, signed, fixtureSlug)
		if err := os.Chmod(p, original); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("target cannot be read as a regular file", func(t *testing.T) {
		p := filepath.Join(candidate, project.ConfigPath)
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
		refuses(t, signed, fixtureSlug)
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		writeFile(t, candidate, project.ConfigPath, replacement)
	})

	t.Run("receipt binds a different baseline", func(t *testing.T) {
		other := strings.Repeat("1", 64)
		newRef := must(project.RefreshSource(f.Dir, fixtureSlug, other, ref))
		a := approval
		a.SourceProvenance = newRef.Map()
		refuses(t, persist(t, a), fixtureSlug)
	})

	legacy := approval
	legacy.Base, legacy.ProtectedDiffSHA256, legacy.SourceProvenance = "", "", nil
	readLegacy := persist(t, legacy)
	refuses(t, readLegacy, fixtureSlug)
	writeFile(t, candidate, project.ConfigPath, fixtureConfig)
	if err := readLegacy.ValidateProtectedCandidate(f.Dir, fixtureSlug, candidate); err != nil {
		t.Fatalf("unchanged legacy baseline: %v", err)
	}
}

// Historical replacement eligibility preserves ordinary ownership and full original coverage across
// overlay, publication, receipt, approval round trip, and read-only candidate validation.
func TestHistoricalProtectedReplacement(t *testing.T) {
	f := newBareFx(t)
	const slug = "repair"
	driver := "features/steps/context__driver/main.go"
	outside := "scripts/context_helper.sh"
	sibling := "features/steps/context__checks.js"
	rogue := "features/steps/context__other.js"
	step := "features/steps/repair_steps.js"
	canonFeature := project.FeaturePath("canon")
	sidecar := project.IntentDir(slug) + "/protected-changes.json"

	md := func(s, extra string) string {
		return "# Historical replacement\n\nSlug: " + s + "\nModel: not applicable — static\nAcceptance:\n- " +
			project.FeaturePath(s) + extra + "\n\n## Decisions\n- Keep coverage (source: request)\n\n" +
			"## Tests\n- coverage: checked (integration)\n\n## Feasibility\n- none\n\n## Source comparison\n- Addressed historical coverage.\n"
	}

	originals := map[string]string{
		".gitignore":                    ".kogen/local/\n",
		project.ConfigPath:              fixtureConfig,
		"guard.cfg":                     "guard\n",
		project.IntentMDPath("canon"):   md("canon", ""),
		canonFeature:                    "Feature: Canon\n  Scenario: Keep\n    Then old\n",
		project.IntentMDPath("context"): md("context", "\n- "+sibling+"\n- "+driver+"\n- "+outside),
		project.FeaturePath("context"):  "Feature: Context\n  Scenario: Keep\n    Then context\n",
		driver:                          "package main\n",
		outside:                         "#!/bin/sh\necho old\n",
		sibling:                         "// existing sibling\n",
		rogue:                           "// unlisted\n",
	}
	for k, v := range originals {
		f.write(t, k, v)
	}
	f.git(t, "add", ".")
	f.git(t, "commit", "-qm", "original")

	after := map[string]string{
		canonFeature: "Feature: Canon\n  Scenario: Keep\n    Then fixed\n",
		driver:       "package main\n// updated\n",
		outside:      "#!/bin/sh\necho new\n",
		"guard.cfg":  "guard updated\n",
	}
	b64 := base64.StdEncoding.EncodeToString
	type cardRow struct {
		Path   string `json:"path"`
		Before string `json:"before"`
		After  string `json:"after"`
	}
	var rows []cardRow
	for _, k := range []string{driver, canonFeature, outside, "guard.cfg"} {
		rows = append(rows, cardRow{Path: k, Before: b64([]byte(originals[k])), After: b64([]byte(after[k]))})
	}
	rawRows, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	card := " " + string(rawRows) + "\n"

	repairOverlay := map[string][]byte{
		project.IntentMDPath(slug): []byte(md(slug, "\n- "+step)),
		project.FeaturePath(slug):  []byte("Feature: Repair\n  Scenario: Mixed\n    Then repair succeeds\n"),
		step:                       []byte("// repair owned\n"),
		sidecar:                    []byte(card),
	}

	// Overlay boundary before publication on disk.
	checked, _, err := project.CheckIntent(f.Dir, slug, repairOverlay)
	if err != nil {
		t.Fatal(err)
	}
	equalList(t, "Acceptance", checked.Acceptance, []string{project.FeaturePath(slug), step})
	equalList(t, "StepFiles", checked.StepFiles(), []string{step})
	equal(t, "overlay card", string(must(checked.ProtectedDiff())), card)

	// Overlay declarations and overlay-only targets cannot grant eligibility or before bytes.
	badOverlay := maps.Clone(repairOverlay)
	badOverlay[sidecar] = []byte(`[{"path":"` + rogue + `","before":"` + b64([]byte(originals[rogue])) + `","after":"` + b64([]byte("edit")) + `"}]`)
	badIntent := must(project.ReadIntent(f.Dir, slug, badOverlay))
	if got, err := badIntent.ProtectedDiff(); got != nil || err == nil {
		t.Fatalf("unlisted rogue file allowed: %q, %v", got, err)
	}

	// Publish the new Intent to disk and verify all baseline consumers.
	for k, v := range repairOverlay {
		f.write(t, k, string(v))
		originals[k] = string(v)
	}
	diskIntent := must(project.LoadIntent(f.Dir, slug))
	equal(t, "disk card", string(must(diskIntent.ProtectedDiff())), card)

	cfg := must(project.LoadConfig(f.Dir))
	paths := must(project.Baseline(f.Dir, slug, cfg))
	wantAll := []string{
		project.IntentMDPath(slug), project.FeaturePath(slug), step, sidecar,
		project.ConfigPath, "guard.cfg",
		project.IntentMDPath("canon"), canonFeature,
		project.IntentMDPath("context"), project.FeaturePath("context"), driver, outside, sibling,
	}
	slices.Sort(wantAll)
	gotSorted := slices.Clone(paths)
	slices.Sort(gotSorted)
	equalList(t, "expanded baseline", gotSorted, wantAll)
	hash := project.Hash(f.Dir, paths)

	if err := project.WritePackageFacts(f.Dir, slug, cfg); err != nil {
		t.Fatal(err)
	}
	var facts struct {
		Paths  []string `json:"paths"`
		SHA256 string   `json:"sha256"`
	}
	if err := json.Unmarshal([]byte(readFile(t, filepath.Join(f.Dir, ".kogen/local/packages/"+slug+".json"))), &facts); err != nil {
		t.Fatal(err)
	}
	equalList(t, "facts paths", facts.Paths, wantAll)
	equal(t, "facts hash", facts.SHA256, hash)

	res, refusal := project.ResolveReplay(f.Dir, slug, cfg)
	if refusal != nil {
		t.Fatalf("ResolveReplay refused: %v", refusal)
	}
	equalList(t, "replay paths", res.Paths, paths)
	equal(t, "replay hash", res.Hash, hash)

	if err := project.CaptureSource(f.Dir, slug, cfg, project.ShapeSource{
		Request: "Repair historical coverage", Origin: must(project.CaptureOrigin(f.Dir, cfg)),
	}); err != nil {
		t.Fatal(err)
	}
	ref := must(project.BindSource(f.Dir, slug))
	equal(t, "receipt contract", ref.ContractSHA256, hash)

	approval := project.Approval{
		Slug:                slug,
		Base:                f.Head(),
		SHA256:              hash,
		Approver:            fixtureIdentity,
		ApprovedAt:          "2026-12-17T00:00:00Z",
		SourceProvenance:    ref.Map(),
		ProtectedDiffSHA256: sha256Hex([]byte(card)),
	}
	persist := func(t *testing.T, a project.Approval) *project.Approval {
		t.Helper()
		if err := project.WriteApproval(f.Dir, a); err != nil {
			t.Fatal(err)
		}
		return must(project.ReadApproval(f.Dir, slug))
	}
	signed := persist(t, approval)
	equal(t, "signed SHA256", signed.SHA256, hash)
	equal(t, "signed marker", signed.ProtectedDiffSHA256, sha256Hex([]byte(card)))
	wire := readFile(t, project.ApprovalPath(f.Dir, slug))

	candidate := t.TempDir()
	for k, v := range originals {
		writeFile(t, candidate, k, v)
	}
	for k, v := range after {
		writeFile(t, candidate, k, v)
	}
	if err := signed.ValidateProtectedCandidate(f.Dir, slug, candidate); err != nil {
		t.Fatalf("exact mixed candidate refused: %v", err)
	}
	equal(t, "approval unchanged", readFile(t, project.ApprovalPath(f.Dir, slug)), wire)
	equal(t, "receipt unchanged", must(project.BindSource(f.Dir, slug)).Equal(ref), true)
	equal(t, "original driver untouched", readFile(t, filepath.Join(f.Dir, driver)), originals[driver])

	// Sibling, Intent, and proposal drift must be refused.
	for _, path := range []string{sibling, project.IntentMDPath("canon"), project.FeaturePath("context"), step, sidecar, project.ConfigPath} {
		t.Run("drift "+path, func(t *testing.T) {
			writeFile(t, candidate, path, originals[path]+" ")
			if signed.ValidateProtectedCandidate(f.Dir, slug, candidate) == nil {
				t.Fatalf("drift at %s unexpectedly accepted", path)
			}
			writeFile(t, candidate, path, originals[path])
		})
	}

	// Wrong mode on a historical target is refused.
	t.Run("wrong mode", func(t *testing.T) {
		p := filepath.Join(candidate, driver)
		origMode := must(os.Stat(p)).Mode()
		if err := os.Chmod(p, origMode|fs.FileMode(0o100)); err != nil {
			t.Fatal(err)
		}
		if signed.ValidateProtectedCandidate(f.Dir, slug, candidate) == nil {
			t.Fatal("mode change unexpectedly accepted")
		}
		if err := os.Chmod(p, origMode); err != nil {
			t.Fatal(err)
		}
	})

	// Symlink standing in for a replacement target in candidate or root is refused.
	t.Run("candidate symlink", func(t *testing.T) {
		p := filepath.Join(candidate, outside)
		if err := os.Rename(p, p+".real"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(p+".real", p); err != nil {
			t.Fatal(err)
		}
		if signed.ValidateProtectedCandidate(f.Dir, slug, candidate) == nil {
			t.Fatal("candidate symlink unexpectedly accepted")
		}
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(p+".real", p); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("original symlink", func(t *testing.T) {
		p := filepath.Join(f.Dir, driver)
		if err := os.Rename(p, p+".real"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(p+".real", p); err != nil {
			t.Fatal(err)
		}
		if got, err := diskIntent.ProtectedDiff(); got != nil || err == nil {
			t.Fatalf("ProtectedDiff accepted symlinked original: %q, %v", got, err)
		}
		if signed.ValidateProtectedCandidate(f.Dir, slug, candidate) == nil {
			t.Fatal("ValidateProtectedCandidate accepted symlinked original")
		}
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(p+".real", p); err != nil {
			t.Fatal(err)
		}
	})

	// Missing marker, wrong marker, empty base with marker, and changed base are refused.
	for _, tc := range []struct {
		name string
		edit func(*project.Approval)
	}{
		{"missing marker", func(a *project.Approval) { a.ProtectedDiffSHA256 = "" }},
		{"wrong marker", func(a *project.Approval) { a.ProtectedDiffSHA256 = strings.Repeat("0", 64) }},
		{"empty base with marker", func(a *project.Approval) { a.Base = "" }},
		{"changed base", func(a *project.Approval) { a.Base = strings.Repeat("f", 40) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := approval
			a.SourceProvenance = maps.Clone(a.SourceProvenance)
			tc.edit(&a)
			if persist(t, a).ValidateProtectedCandidate(f.Dir, slug, candidate) == nil {
				t.Fatalf("%s unexpectedly accepted", tc.name)
			}
		})
	}
}
