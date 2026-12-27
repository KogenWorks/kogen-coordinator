//go:build spec

package spec_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/KogenAI/kogen-coordinator/project"
	"github.com/KogenAI/kogen-loop/sys"
)

const projectFile = "version: 1\ncommands:\n  setup: []\n  fix: []\n  checks:\n    - name: one\n      run: 'run-one'\n    - name: two\n      run: 'run-two'\n"

func (w *world) files(list string) {
	w.newRepository()
	for _, f := range strings.Split(list, ",") {
		w.write(f, f+"\n")
	}
}

func (w *world) protect(entries ...string) ([]string, *project.Config) {
	cfg := &project.Config{Protect: entries}
	got, err := project.Protected(w.root, cfg)
	w.ok(err)
	return got, cfg
}

const goodStages = `{"version":1,"stages":[{"id":"first","title":"t","goal":"g","checks":["true"]},{"id":"second","title":"t","goal":"g","checks":["true"]}]}`

func fenced(plan string) string { return "```json\n" + plan + "\n```\n" }

func stagesSection(body string) string { return "# Title\n\n## Stages\n\n" + body }

func stagesLayout(layout string) string {
	good := fenced(goodStages)
	switch layout {
	case "no fence":
		return goodStages + "\n"
	case "an untagged fence":
		return "```\n" + goodStages + "\n```\n"
	case "a yaml fence":
		return "```yaml\n" + goodStages + "\n```\n"
	case "a tilde fence":
		return "~~~json\n" + goodStages + "\n~~~\n"
	case "an unclosed fence":
		return "```json\n" + goodStages + "\n"
	case "text before the fence":
		return "plan:\n" + good
	case "text after the fence":
		return good + "done\n"
	case "two fences":
		return good + "\n" + good
	}
	return ""
}

func secondSection(place string) string {
	text, again := stagesSection(fenced(goodStages)), "## Stages\n\n"+fenced(goodStages)
	switch place {
	case "right after the first":
		return text + again
	case "after another section":
		return text + "\n## Notes\n\nx\n\n" + again
	case "with trailing blanks":
		return text + "\n## Stages \t\n\n" + fenced(goodStages)
	case "with a carriage return":
		return text + "\n## Stages\r\n\r\n" + fenced(goodStages)
	case "that is empty":
		return text + "\n## Stages\n"
	case "after a longer fence holding a shorter one":
		return text + "\n## Notes\n\n````\n```\n````\n\n" + again
	case "after a tilde fence holding a backtick fence":
		return text + "\n## Notes\n\n~~~\n```\n~~~\n\n" + again
	case "after an indented fence":
		return text + "\n## Notes\n\n   ```\n   ```\n\n" + again
	}
	return ""
}

func stagesText(defect string) string {
	switch defect {
	case "one stage":
		return stagesSection(fenced(`{"version":1,"stages":[{"id":"first","title":"t","goal":"g","checks":["true"]}]}`))
	case "repeated id":
		return stagesSection(fenced(strings.Replace(goodStages, "second", "first", 1)))
	case "extra field":
		return stagesSection(fenced(strings.Replace(goodStages, `"id":"second"`, `"more":1,"id":"second"`, 1)))
	case "empty check":
		return stagesSection(fenced(strings.Replace(goodStages, `"g","checks":["true"]}]`, `"g","checks":[" "]}]`, 1)))
	case "second section":
		return secondSection("right after the first")
	}
	return stagesSection(fenced(goodStages))
}

func (w *world) intentProblems(text string) []string {
	_, _, err := project.CheckIntent(w.root, "one", map[string][]byte{
		project.IntentMDPath("one"): []byte(text), project.FeaturePath("one"): []byte("Feature: one\n"),
	})
	var e *sys.Error
	if !errors.As(err, &e) {
		w.t.Fatalf("the Intent check gave %v", err)
	}
	var found []string
	for _, line := range e.Lines {
		if strings.HasPrefix(line, "stages:") {
			found = append(found, line)
		}
	}
	return found
}

func init() {
	bind(`a repository without a project configuration`, func(*world, []string) {})
	bind(`the configuration is loaded`, func(w *world, _ []string) {
		w.data["config"], w.err = project.LoadConfig(w.root)
	})
	bind(`a project with checks "one" and "two"`, func(w *world, _ []string) { w.write(project.ConfigPath, projectFile) })
	bind(`a local file that runs "(.*)" for check "(.*)"`, func(w *world, a []string) {
		w.write(project.LocalChecksPath, "checks:\n  - name: "+a[1]+"\n    run: '"+a[0]+"'\n")
	})
	bind(`the checks are "(.*)"`, func(w *world, a []string) {
		w.ok(w.err)
		var got []string
		for _, c := range w.data["config"].(*project.Config).Checks {
			got = append(got, c.Name+"="+c.Run)
		}
		w.equal("checks", strings.Join(got, ","), a[0])
	})
	bind(`a team lineup giving every role (.*)`, func(w *world, a []string) {
		text := "models:\n"
		for _, role := range project.ModelRoles {
			text += "  " + role + ": " + strings.Replace(a[0], "$", role, 1) + "\n"
		}
		w.write(project.ModelsPath, text)
	})
	bind(`a local lineup giving role "(.*)" (.*)`, func(w *world, a []string) {
		w.data["role"] = a[0]
		w.write(project.LocalModelsPath, "models:\n  "+a[0]+": "+a[1]+"\n")
	})
	bind(`both loaders give that role "(.*)" "(.*)" "(.*)" "(.*)" "(.*)" and keep the others`, func(w *world, a []string) {
		value := func(i int) string { return strings.TrimPrefix(a[i], "-") }
		want := project.Role{Provider: value(0), Model: value(1), Effort: value(2), BaseURL: value(3), Executor: value(4)}
		cfg, err := project.LoadConfig(w.root)
		w.ok(err)
		lineup, err := project.LoadModels(w.root)
		w.ok(err)
		w.ok(os.Remove(filepath.Join(w.root, project.LocalModelsPath)))
		team, err := project.LoadModels(w.root)
		w.ok(err)
		for _, role := range project.ModelRoles {
			expect, source := team.Roles[role], project.ModelsPath
			if role == w.data["role"] {
				expect, source = want, project.LocalModelsPath
			}
			w.equal("configuration "+role, cfg.Models[role], expect)
			w.equal("lineup "+role, lineup.Roles[role], expect)
			w.equal("source "+role, lineup.Sources[role], source)
			w.equal("team model "+role, team.Roles[role].Model, "team-"+role)
		}
	})
	bind(`both loaders refuse the lineups`, func(w *world, _ []string) {
		_, w.err = project.LoadConfig(w.root)
		w.errorIs("environment/project_config_invalid")
		_, w.err = project.LoadModels(w.root)
		w.errorIs("environment/project_config_invalid")
	})
	bind(`a team lineup and a local lineup for role "build"`, func(w *world, _ []string) {
		w.write(project.ModelsPath, "models:\n  build:\n    provider: anthropic\n    model: team-model\n    effort: high\n")
		w.write(project.LocalModelsPath, "models:\n  build:\n    executor: claude-code\n    model: local-model\n    effort: low\n")
	})
	bind(`role "build" is exactly the local one`, func(w *world, _ []string) {
		w.ok(w.err)
		got := w.data["config"].(*project.Config).Models["build"]
		w.equal("role", got, project.Role{Executor: "claude-code", Model: "local-model", Effort: "low"})
	})
	bind(`a project file with a models key`, func(w *world, _ []string) {
		w.write(project.ConfigPath, projectFile+"models:\n  build:\n    provider: anthropic\n    model: m\n    effort: high\n")
	})

	bind(`a repository with files "(.*)"`, func(w *world, a []string) { w.files(a[0]) })
	bind(`the protect entry "(.*)" is applied`, func(w *world, a []string) {
		got, cfg := w.protect(a[0])
		var kinds []string
		for _, d := range cfg.ProtectDiagnostics {
			kinds = append(kinds, d.Severity)
		}
		w.data["protected"], w.data["diagnostics"] = strings.Join(got, ","), strings.Join(kinds, ",")
	})
	bind(`the protected files are "(.*)"`, func(w *world, a []string) { w.equal("protected", w.data["protected"], a[0]) })
	bind(`the diagnostics are "(.*)"`, func(w *world, a []string) { w.equal("diagnostics", w.data["diagnostics"], a[0]) })
	bind(`a repository with an Intent and a protected file`, func(w *world, _ []string) {
		w.files("guard.txt,other.txt")
		w.write(project.ConfigPath, projectFile+"protect:\n  - guard.txt\n")
		w.write(project.IntentMDPath("one"), "# One\n\n## Acceptance\n\n- it works\n")
		w.write(project.FeaturePath("one"), "Feature: one\n")
		w.write(project.IntentDir("one")+"/extra.json", "{}\n")
	})
	bind(`the baseline is listed`, func(w *world, _ []string) {
		cfg, err := project.LoadConfig(w.root)
		w.ok(err)
		w.data["baseline"], w.err = project.Baseline(w.root, "one", cfg)
	})
	bind(`it holds the Intent files, the project configuration and the protected file`, func(w *world, _ []string) {
		w.ok(w.err)
		got := slices.Sorted(slices.Values(w.data["baseline"].([]string)))
		want := []string{project.ConfigPath, project.IntentDir("one") + "/extra.json", project.FeaturePath("one"), project.IntentMDPath("one"), "guard.txt"}
		slices.Sort(want)
		w.equal("baseline", strings.Join(got, ","), strings.Join(want, ","))
	})
	bind(`the hash of "(.*)" is taken`, func(w *world, a []string) {
		w.data["paths"] = strings.Split(a[0], ",")
		w.data["hash"] = project.Hash(w.root, w.data["paths"].([]string))
	})
	bind(`the order does not matter`, func(w *world, _ []string) {
		reversed := slices.Clone(w.data["paths"].([]string))
		slices.Reverse(reversed)
		w.equal("hash", project.Hash(w.root, reversed), w.data["hash"])
	})
	bind(`changing or removing a file changes it`, func(w *world, _ []string) {
		paths := w.data["paths"].([]string)
		w.write(paths[0], "changed\n")
		changed := project.Hash(w.root, paths)
		w.ok(os.Remove(filepath.Join(w.root, paths[0])))
		removed := project.Hash(w.root, paths)
		w.write(paths[0], "")
		empty := project.Hash(w.root, paths)
		if changed == w.data["hash"] || removed == changed || removed == w.data["hash"] || empty == removed {
			w.t.Fatal("the hash did not follow the files")
		}
	})
	bind(`a written approval for "(.*)"`, func(w *world, a []string) {
		approval := project.Approval{Slug: a[0], SHA256: "abc", Base: "def", Approver: "someone <a&b>", ApprovedAt: "2026-01-02T03:04:05Z", ProtectedDiffSHA256: "fed"}
		w.ok(project.WriteApproval(w.root, approval))
		w.data["approval"] = approval
	})
	bind(`it is read back`, func(w *world, _ []string) {
		got, err := project.ReadApproval(w.root, "one")
		w.ok(err)
		w.data["read"] = got
	})
	bind(`it equals what was written`, func(w *world, _ []string) {
		got, want := w.data["read"].(*project.Approval), w.data["approval"].(project.Approval)
		w.equal("approval", strings.Join([]string{got.Slug, got.SHA256, got.Base, got.Approver, got.ApprovedAt, got.ProtectedDiffSHA256}, "|"),
			strings.Join([]string{want.Slug, want.SHA256, want.Base, want.Approver, want.ApprovedAt, want.ProtectedDiffSHA256}, "|"))
	})
	bind(`a file for "(.*)" that records "(.*)" is refused`, func(w *world, a []string) {
		b, err := os.ReadFile(project.ApprovalPath(w.root, a[1]))
		w.ok(err)
		w.ok(os.WriteFile(project.ApprovalPath(w.root, a[0]), b, 0o644))
		got, err := project.ReadApproval(w.root, a[0])
		if err == nil || got != nil {
			w.t.Fatalf("read %v", got)
		}
	})
	bind(`an Intent text with stages "first,second"`, func(w *world, a []string) { w.data["text"] = stagesText("") })
	bind(`the stages are read`, func(w *world, _ []string) {
		w.data["stages"], w.err = project.ParseStages(w.data["text"].(string))
	})
	bind(`they are "(.*)"`, func(w *world, a []string) {
		w.ok(w.err)
		var ids []string
		for _, s := range w.data["stages"].([]project.Stage) {
			ids = append(ids, s.ID)
		}
		w.equal("stages", strings.Join(ids, ","), a[0])
	})
	bind(`a text without a plan has no stages`, func(w *world, _ []string) {
		got, err := project.ParseStages("# Title\n\nbody\n")
		w.ok(err)
		w.equal("stages", len(got), 0)
	})
	bind(`the plan is refused`, func(w *world, _ []string) {
		if w.err == nil || !strings.HasPrefix(w.err.Error(), "stages:") || len(w.data["stages"].([]project.Stage)) != 0 {
			w.t.Fatalf("got %v %v", w.data["stages"], w.err)
		}
		w.equal("Intent check", strings.Join(w.intentProblems(w.data["text"].(string)), "|"), w.err.Error())
		w.equal("problems with a valid plan", len(w.intentProblems(stagesText(""))), 0)
	})
	bind(`an Intent text whose second stage is (.*)`, func(w *world, a []string) {
		w.data["text"] = stagesSection(fenced(`{"version":1,"stages":[{"id":"first","title":"t","goal":"g","checks":["true"]},` + a[0] + `]}`))
	})
	bind(`an Intent text whose plan is (.*)`, func(w *world, a []string) { w.data["text"] = stagesSection(fenced(a[0])) })
	bind(`an Intent text whose stages section has (.*)`, func(w *world, a []string) { w.data["text"] = stagesSection(stagesLayout(a[0])) })
	bind(`an Intent text with a second stages section (.*)`, func(w *world, a []string) {
		text := secondSection(a[0])
		if text == "" {
			w.t.Fatal("unknown place ", a[0])
		}
		w.data["text"] = text
	})
}
