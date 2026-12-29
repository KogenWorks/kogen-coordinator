//go:build ignore

package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	p "github.com/KogenAI/kogen-coordinator/project"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

func must[T any](v T, e error) T { check(e); return v }
func check(e error) {
	if e != nil {
		panic(e)
	}
}
func main() {
	root := must(os.MkdirTemp("", "history"))
	defer os.RemoveAll(root)
	cand := must(os.MkdirTemp("", "material"))
	defer os.RemoveAll(cand)
	git := func(args ...string) string {
		c := exec.Command("git", args...)
		c.Dir = root
		return strings.TrimSpace(string(must(c.Output())))
	}
	git("init", "-q")
	write := func(dir, path, data string) {
		f := filepath.Join(dir, path)
		check(os.MkdirAll(filepath.Dir(f), 0755))
		check(os.WriteFile(f, []byte(data), 0644))
	}
	const slug = "repair"
	const driver = "features/steps/context__driver/main.go"
	const step = "features/steps/repair__checks.js"
	const sibling = "features/steps/context__checks.js"
	const rogue = "features/steps/context__other.js"
	feature := p.FeaturePath("canon")
	side := p.IntentDir(slug) + "/protected-changes.json"
	md := func(s, extra string) string {
		return "# Repair historical coverage\n\nSlug: " + s + "\nModel: not applicable — static\nAcceptance:\n- " + p.FeaturePath(s) + extra + "\n\n## Source comparison\nAddressed coverage\n\n## Feasibility\n- none\n\n## Tests\n- coverage: test changes (integration)\n"
	}
	cfgText := "version: 1\ncommands:\n  acceptance:\n    run: cucumber\n    steps_dir: features/steps\nprotect: [guard]\n"
	if len(os.Args) > 1 {
		cfgText = strings.Replace(cfgText, "[guard]", "[guard, .kogen/intents/canon/, .kogen/intents/context/, "+driver+", "+sibling+"]", 1)
	}
	old := map[string]string{p.ConfigPath: cfgText, "guard": "fixed", p.IntentMDPath("canon"): md("canon", ""), feature: "Feature: Canon\n  Scenario: Keep\n    Then old\n", p.IntentMDPath("context"): md("context", "\n- "+sibling+"\n- "+driver), p.FeaturePath("context"): "Feature: Context\n  Scenario: Keep\n    Then original\n", driver: "package main\n", sibling: "// existing\n", rogue: "unlisted"}
	for k, v := range old {
		write(root, k, v)
	}
	git("add", ".")
	git("-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-qm", "original")
	after := map[string]string{feature: strings.Replace(old[feature], "old", "corrected", 1), driver: "package main\n// retained\n", "guard": "updated"}
	row := func(k, b, a string) map[string]string {
		enc := base64.StdEncoding.EncodeToString
		return map[string]string{"path": k, "before": enc([]byte(b)), "after": enc([]byte(a))}
	}
	rows := []map[string]string{}
	for _, k := range []string{driver, feature, "guard"} {
		rows = append(rows, row(k, old[k], after[k]))
	}
	card := " " + string(must(json.Marshal(rows))) + "\n"
	overlay := map[string][]byte{p.IntentMDPath(slug): []byte(md(slug, "\n- "+step)), p.FeaturePath(slug): []byte("Feature: Repair\n  Scenario: Historical\n    Then repair: checked\n"), step: []byte("// owned\n"), side: []byte(card)}
	intent, _, err := p.CheckIntent(root, slug, overlay)
	check(err)
	failed := false
	report := func(label string, ok bool) {
		if !ok {
			failed = true
			fmt.Println(label)
		}
	}
	report("ownership", slices.Equal(intent.Acceptance, []string{p.FeaturePath(slug), step}) && slices.Equal(intent.StepFiles(), []string{step}))
	b, e := intent.ProtectedDiff()
	report("overlay", e == nil && string(b) == card)
	if e != nil {
		fmt.Println(e)
	}
	for _, k := range []string{rogue, driver} {
		before := old[k]
		if k == driver {
			before = "overlay"
		}
		bad := must(json.Marshal([]map[string]string{row(k, before, "edit")}))
		i := must(p.ReadIntent(root, slug, map[string][]byte{p.IntentMDPath(slug): overlay[p.IntentMDPath(slug)], side: bad, k: []byte(before)}))
		v, err := i.ProtectedDiff()
		report("refused", err != nil && v == nil)
	}
	for k, v := range overlay {
		write(root, k, string(v))
		old[k] = string(v)
	}
	i := must(p.LoadIntent(root, slug))
	b, e = i.ProtectedDiff()
	report("disk", e == nil && string(b) == card)
	cfg := must(p.LoadConfig(root))
	paths := must(p.Baseline(root, slug, cfg))
	want := []string{p.IntentMDPath(slug), p.FeaturePath(slug), step, side, p.ConfigPath, "guard", p.IntentMDPath("canon"), feature, p.IntentMDPath("context"), p.FeaturePath("context"), driver, sibling}
	slices.Sort(want)
	sorted := slices.Clone(paths)
	slices.Sort(sorted)
	report("coverage", slices.Equal(sorted, want))
	hash := p.Hash(root, want)
	res, refusal := p.ResolveReplay(root, slug, cfg)
	report("replay", refusal == nil && res.Hash == hash && slices.Equal(res.Paths, paths))
	check(p.WritePackageFacts(root, slug, cfg))
	var facts struct {
		Paths  []string
		SHA256 string `json:"sha256"`
	}
	check(json.Unmarshal(must(os.ReadFile(filepath.Join(root, ".kogen/local/packages/repair.json"))), &facts))
	report("facts", facts.SHA256 == hash && slices.Equal(facts.Paths, want))
	check(p.CaptureSource(root, slug, cfg, p.ShapeSource{Request: "Repair coverage", Origin: must(p.CaptureOrigin(root, cfg))}))
	ref := must(p.BindSource(root, slug))
	report("receipt", ref.ContractSHA256 == hash)
	a := p.Approval{Slug: slug, Base: git("rev-parse", "HEAD"), SHA256: hash, ProtectedDiffSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(card))), SourceProvenance: ref.Map()}
	check(p.WriteApproval(root, a))
	signed := must(p.ReadApproval(root, slug))
	for k, v := range old {
		write(cand, k, v)
	}
	for k, v := range after {
		write(cand, k, v)
	}
	valid := func() bool { return signed.ValidateProtectedCandidate(root, slug, cand) == nil }
	report("exact", valid())
	marker := signed.ProtectedDiffSHA256
	signed.ProtectedDiffSHA256 = ""
	report("unsigned", !valid())
	signed.ProtectedDiffSHA256 = strings.Repeat("0", 64)
	report("marker", !valid())
	signed.ProtectedDiffSHA256 = marker
	for _, k := range []string{driver, feature, sibling, step, side} {
		v := old[k]
		if s, ok := after[k]; ok {
			v = s
		}
		write(cand, k, v+" ")
		report("drift", !valid())
		write(cand, k, v)
	}
	f := filepath.Join(cand, driver)
	mode := must(os.Stat(f)).Mode()
	check(os.Chmod(f, mode|0100))
	report("mode", !valid())
	check(os.Chmod(f, mode))
	check(os.Rename(f, f+".copy"))
	check(os.Symlink(f+".copy", f))
	report("link", !valid())
	check(os.Remove(f))
	check(os.Rename(f+".copy", f))
	if len(os.Args) > 1 && os.Args[1] == "bad" {
		write(cand, feature, old[feature])
	}
	report("restored", valid())
	write(root, driver, "changed")
	report("original", !valid())
	write(root, driver, old[driver])
	f = filepath.Join(root, driver)
	check(os.Rename(f, f+".copy"))
	check(os.Symlink(f+".copy", f))
	b, e = i.ProtectedDiff()
	report("source-link", b == nil && e != nil && !valid())
	if !failed {
		fmt.Println("exact mixed replacement and all refusals verified")
	}
}
