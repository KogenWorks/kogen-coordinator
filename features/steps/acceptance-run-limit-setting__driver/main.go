package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"time"

	"github.com/KogenAI/kogen-coordinator/project"
	"github.com/KogenAI/kogen-loop/sys"
)

type roleOut struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Effort   string `json:"effort"`
	BaseURL  string `json:"base_url"`
	Executor string `json:"executor"`
}

func rolesOut(m map[string]project.Role) map[string]roleOut {
	out := map[string]roleOut{}
	for _, k := range project.ModelRoles {
		r := m[k]
		out[k] = roleOut{
			Provider: r.Provider,
			Model:    r.Model,
			Effort:   r.Effort,
			BaseURL:  r.BaseURL,
			Executor: r.Executor,
		}
	}
	return out
}

func extractLimit(v reflect.Value) (dur int64, hasDur bool, explicit bool, hasExplicit bool) {
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return 0, false, false, false
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return 0, false, false, false
	}
	durType := reflect.TypeOf(time.Duration(0))
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		fv := v.Field(i)
		switch {
		case sf.Type == durType && !hasDur:
			dur = fv.Int()
			hasDur = true
		case sf.Type.Kind() == reflect.Bool && !hasExplicit:
			explicit = fv.Bool()
			hasExplicit = true
		case sf.Type.Kind() == reflect.Struct && (!hasDur || !hasExplicit):
			d, hd, e, he := extractLimit(fv)
			if hd && !hasDur {
				dur, hasDur = d, true
			}
			if he && !hasExplicit {
				explicit, hasExplicit = e, true
			}
		}
	}
	return dur, hasDur, explicit, hasExplicit
}

func acceptanceOut(a *project.Acceptance) map[string]any {
	if a == nil {
		return nil
	}
	dur, hasDur, explicit, hasExplicit := extractLimit(reflect.ValueOf(*a))
	out := map[string]any{
		"run":          a.Run,
		"steps_dir":    a.StepsDir,
		"has_duration": hasDur,
		"has_explicit": hasExplicit,
	}
	if hasDur {
		out["duration_ns"] = dur
	}
	if hasExplicit {
		out["explicit"] = explicit
	}
	return out
}

func listOut(ss []string) []string {
	if ss == nil {
		return []string{}
	}
	return ss
}

func configOut(cfg *project.Config) map[string]any {
	if cfg == nil {
		return nil
	}
	checks := []map[string]string{}
	for _, c := range cfg.Checks {
		checks = append(checks, map[string]string{"name": c.Name, "run": c.Run})
	}
	return map[string]any{
		"setup":                 listOut(cfg.Setup),
		"fix":                   listOut(cfg.Fix),
		"checks":                checks,
		"acceptance":            acceptanceOut(cfg.Acceptance),
		"acceptance_configured": cfg.AcceptanceConfigured(),
		"protect":               listOut(cfg.Protect),
		"models":                rolesOut(cfg.Models),
	}
}

func errOut(err error) map[string]any {
	if err == nil {
		return nil
	}
	se, ok := sys.AsError(err)
	if !ok {
		return map[string]any{"text": err.Error()}
	}
	lines := se.Lines
	if lines == nil {
		lines = []string{}
	}
	return map[string]any{
		"class":  se.Class,
		"reason": se.Reason,
		"exit":   se.Exit,
		"detail": se.Detail,
		"lines":  lines,
	}
}

func main() {
	root := os.Args[1]
	file := filepath.Join(root, project.ConfigPath)
	raw, err := os.ReadFile(file)
	if err != nil {
		panic(err)
	}
	parsed, parseErr := project.ParseConfig(string(raw), file)
	loaded, loadErr := project.LoadConfig(root)
	defCfg, defErr := project.ParseConfig("version: 1\ncommands:\n  acceptance:\n    run: echo ok\n    steps_dir: features/steps\n", "default.yaml")
	out := map[string]any{
		"parse":          map[string]any{"config": configOut(parsed), "error": errOut(parseErr)},
		"load":           map[string]any{"config": configOut(loaded), "error": errOut(loadErr)},
		"default_models": rolesOut(project.DefaultModels()),
	}
	if defErr == nil && defCfg != nil {
		out["default_acceptance"] = acceptanceOut(defCfg.Acceptance)
	}
	b, err := json.Marshal(out)
	if err != nil {
		panic(err)
	}
	fmt.Println(string(b))
}
