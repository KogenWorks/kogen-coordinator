package project

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/KogenAI/kogen-loop/sys"
)

func routeCredentialFixture(name string) string {
	switch name {
	case "chatgpt":
		b, _ := json.Marshal(map[string]any{
			"provider":      "chatgpt",
			"api_key":       "fixture",
			"access_token":  "fixture-access",
			"refresh_token": "fixture-refresh",
			"expires_at":    9999999999,
			"client_id":     "oaiapp_fixture",
		})
		return string(b)
	case "supergrok":
		b, _ := json.Marshal(map[string]any{
			"provider":      "supergrok",
			"api_key":       "fixture",
			"access_token":  "fixture-access",
			"refresh_token": "fixture-refresh",
			"expires_at":    9999999999,
			"client_id":     "fixture-client",
			"referrer":      "kogen",
		})
		return string(b)
	default:
		b, _ := json.Marshal(map[string]any{
			"provider": name,
			"api_key":  "fixture",
		})
		return string(b)
	}
}

func newRouteSession(t *testing.T, root, home, pathEnv, initRoute string) (*sys.Session, *strings.Builder) {
	t.Helper()
	env := []string{"HOME=" + home, "PATH=" + pathEnv}
	if initRoute != "" {
		env = append(env, "KOGEN_INIT_ROUTE="+initRoute)
	}
	var progress strings.Builder
	s := sys.NewWith(env, root)
	s.Stderr = &progress
	return s, &progress
}

func writeFakeAgy(t *testing.T, binDir string) string {
	t.Helper()
	marker := filepath.Join(binDir, "agy-ran")
	agy := filepath.Join(binDir, "agy")
	script := "#!/bin/sh\necho ran > \"" + marker + "\"\nexit 99\n"
	if err := os.WriteFile(agy, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return marker
}

func TestLoadConfigRuntimeRouteSelection(t *testing.T) {
	cases := []struct {
		name      string
		logins    []string
		withAgy   bool
		initRoute string
		wantRoles map[string]Role
		wantProg  string
	}{
		{
			name:   "only claude-code",
			logins: []string{"claude-code"},
			wantRoles: map[string]Role{
				"shape":  {Executor: ExecutorClaudeCode, Model: "claude-sonnet-5-5", Effort: "high"},
				"build":  {Executor: ExecutorClaudeCode, Model: "claude-sonnet-5-5", Effort: "medium"},
				"review": {Executor: ExecutorClaudeCode, Model: "claude-sonnet-5-5", Effort: "high"},
			},
			wantProg: "kogen: no lineup file; using claude-code (only saved login)\n",
		},
		{
			name:      "only chatgpt",
			logins:    []string{"chatgpt"},
			wantRoles: DefaultModels(),
			wantProg:  "kogen: no lineup file; using chatgpt (only saved login)\n",
		},
		{
			name:   "only opencode-go maps build effort to default",
			logins: []string{"opencode-go"},
			wantRoles: map[string]Role{
				"shape":  {Provider: "opencode-go", Model: "kimi-k3", Effort: "high"},
				"build":  {Provider: "opencode-go", Model: "kimi-k3", Effort: "default"},
				"review": {Provider: "opencode-go", Model: "kimi-k3", Effort: "high"},
			},
			wantProg: "kogen: no lineup file; using opencode-go (only saved login)\n",
		},
		{
			name:   "multiple saved routes picks first in catalog order",
			logins: []string{"claude-code", "anthropic"},
			wantRoles: map[string]Role{
				"shape":  {Provider: "anthropic", Model: "claude-opus-5-5", Effort: "high"},
				"build":  {Provider: "anthropic", Model: "claude-opus-5-5", Effort: "medium"},
				"review": {Provider: "anthropic", Model: "claude-opus-5-5", Effort: "high"},
			},
			wantProg: "kogen: no lineup file; using anthropic (first of anthropic, claude-code saved logins; pin one in .kogen/models.yaml)\n",
		},
		{
			name:      "KOGEN_INIT_ROUTE selects second saved route",
			logins:    []string{"anthropic", "claude-code"},
			initRoute: "claude-code",
			wantRoles: map[string]Role{
				"shape":  {Executor: ExecutorClaudeCode, Model: "claude-sonnet-5-5", Effort: "high"},
				"build":  {Executor: ExecutorClaudeCode, Model: "claude-sonnet-5-5", Effort: "medium"},
				"review": {Executor: ExecutorClaudeCode, Model: "claude-sonnet-5-5", Effort: "high"},
			},
			wantProg: "kogen: no lineup file; using claude-code (KOGEN_INIT_ROUTE)\n",
		},
		{
			name:    "no saved login falls back to agy on PATH",
			withAgy: true,
			wantRoles: map[string]Role{
				"shape":  {Executor: ExecutorAntigravity, Model: "gemini-4-neon", Effort: "high"},
				"build":  {Executor: ExecutorAntigravity, Model: "gemini-4-neon", Effort: "medium"},
				"review": {Executor: ExecutorAntigravity, Model: "gemini-4-neon", Effort: "high"},
			},
			wantProg: "kogen: no lineup file; using antigravity (no saved login; agy found on PATH)\n",
		},
		{
			name:    "saved login wins over agy on PATH",
			logins:  []string{"claude-code"},
			withAgy: true,
			wantRoles: map[string]Role{
				"shape":  {Executor: ExecutorClaudeCode, Model: "claude-sonnet-5-5", Effort: "high"},
				"build":  {Executor: ExecutorClaudeCode, Model: "claude-sonnet-5-5", Effort: "medium"},
				"review": {Executor: ExecutorClaudeCode, Model: "claude-sonnet-5-5", Effort: "high"},
			},
			wantProg: "kogen: no lineup file; using claude-code (only saved login)\n",
		},
		{
			name:      "KOGEN_INIT_ROUTE antigravity selects agy when present",
			logins:    []string{"claude-code"},
			withAgy:   true,
			initRoute: "antigravity",
			wantRoles: map[string]Role{
				"shape":  {Executor: ExecutorAntigravity, Model: "gemini-4-neon", Effort: "high"},
				"build":  {Executor: ExecutorAntigravity, Model: "gemini-4-neon", Effort: "medium"},
				"review": {Executor: ExecutorAntigravity, Model: "gemini-4-neon", Effort: "high"},
			},
			wantProg: "kogen: no lineup file; using antigravity (KOGEN_INIT_ROUTE)\n",
		},
		{
			name:    "openai-compatible login is skipped",
			logins:  []string{"openai-compatible"},
			withAgy: true,
			wantRoles: map[string]Role{
				"shape":  {Executor: ExecutorAntigravity, Model: "gemini-4-neon", Effort: "high"},
				"build":  {Executor: ExecutorAntigravity, Model: "gemini-4-neon", Effort: "medium"},
				"review": {Executor: ExecutorAntigravity, Model: "gemini-4-neon", Effort: "high"},
			},
			wantProg: "kogen: no lineup file; using antigravity (no saved login; agy found on PATH)\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			home := t.TempDir()
			binDir := t.TempDir()
			writeFile(t, root, ConfigPath, "version: 1\n")
			for _, name := range tc.logins {
				writeFile(t, home, ".kogen/credentials/"+name+".json", routeCredentialFixture(name))
			}
			var marker string
			if tc.withAgy {
				marker = writeFakeAgy(t, binDir)
			}
			s, progress := newRouteSession(t, root, home, binDir, tc.initRoute)
			cfg, err := LoadConfig(root, s)
			if err != nil {
				t.Fatalf("LoadConfig error = %v, want nil", err)
			}
			if !reflect.DeepEqual(cfg.Models, tc.wantRoles) {
				t.Errorf("Models = %+v, want %+v", cfg.Models, tc.wantRoles)
			}
			if got := progress.String(); got != tc.wantProg {
				t.Errorf("progress = %q, want %q", got, tc.wantProg)
			}
			if marker != "" {
				if _, err := os.Stat(marker); err == nil {
					t.Errorf("fake agy executable was executed")
				}
			}
			for _, rel := range []string{ModelsPath, LocalModelsPath} {
				if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
					t.Errorf("%s was written", rel)
				}
			}
		})
	}
}

func TestLoadConfigRuntimeRouteErrors(t *testing.T) {
	cases := []struct {
		name      string
		logins    []string
		initRoute string
		checks    string
		wantClass string
		wantReas  string
		wantExit  int
		wantTerms []string
	}{
		{
			name:      "unsaved KOGEN_INIT_ROUTE refused",
			logins:    []string{"anthropic", "claude-code"},
			initRoute: "supergrok",
			wantClass: "provider",
			wantReas:  "selection_required",
			wantExit:  4,
			wantTerms: []string{"anthropic", "claude-code"},
		},
		{
			name:      "KOGEN_INIT_ROUTE antigravity without agy refused",
			logins:    []string{"claude-code"},
			initRoute: "antigravity",
			wantClass: "provider",
			wantReas:  "selection_required",
			wantExit:  4,
			wantTerms: []string{"agy", "PATH"},
		},
		{
			name:      "no saved login and no agy returns provider login",
			wantClass: "provider",
			wantReas:  "login",
			wantExit:  4,
			wantTerms: []string{"chatgpt", "supergrok", "opencode-go", "anthropic", "claude-code", "agy", "PATH", "kogen provider login"},
		},
		{
			name:      "invalid local checks fails before route selection",
			checks:    "bad: true\n",
			wantClass: "environment",
			wantReas:  "project_config_invalid",
			wantExit:  3,
			wantTerms: []string{LocalChecksPath},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			home := t.TempDir()
			binDir := t.TempDir()
			writeFile(t, root, ConfigPath, "version: 1\n")
			if tc.checks != "" {
				writeFile(t, root, LocalChecksPath, tc.checks)
			}
			for _, name := range tc.logins {
				writeFile(t, home, ".kogen/credentials/"+name+".json", routeCredentialFixture(name))
			}
			s, progress := newRouteSession(t, root, home, binDir, tc.initRoute)
			cfg, err := LoadConfig(root, s)
			if cfg != nil {
				t.Fatalf("cfg = %+v, want nil", cfg)
			}
			se, ok := sys.AsError(err)
			if !ok {
				t.Fatalf("err = %v, want *sys.Error", err)
			}
			if se.Class != tc.wantClass || se.Reason != tc.wantReas || se.Exit != tc.wantExit {
				t.Errorf("got (%s, %s, %d), want (%s, %s, %d)", se.Class, se.Reason, se.Exit, tc.wantClass, tc.wantReas, tc.wantExit)
			}
			combined := se.Detail + "\n" + strings.Join(se.Lines, "\n")
			for _, term := range tc.wantTerms {
				if !strings.Contains(combined, term) {
					t.Errorf("error %q missing %q", combined, term)
				}
			}
			if got := progress.String(); got != "" {
				t.Errorf("progress = %q, want empty", got)
			}
		})
	}
}

func TestLoadConfigModelsFileBypassesRuntimeRoute(t *testing.T) {
	for _, rel := range []string{ModelsPath, LocalModelsPath} {
		t.Run(rel, func(t *testing.T) {
			root := t.TempDir()
			home := t.TempDir()
			binDir := t.TempDir()
			writeFile(t, root, ConfigPath, "version: 1\n")
			writeFile(t, root, rel, "models:\n  build: {provider: anthropic, model: 'claude-opus-5-5', effort: high}\n")
			s, progress := newRouteSession(t, root, home, binDir, "")
			cfg, err := LoadConfig(root, s)
			if err != nil {
				t.Fatalf("LoadConfig error = %v, want nil", err)
			}
			want := DefaultModels()
			want["build"] = Role{Provider: "anthropic", Model: "claude-opus-5-5", Effort: "high"}
			if !reflect.DeepEqual(cfg.Models, want) {
				t.Errorf("Models = %+v, want %+v", cfg.Models, want)
			}
			if got := progress.String(); got != "" {
				t.Errorf("progress = %q, want empty", got)
			}
		})
	}
}

func TestLoadConfigWithoutSessionKeepsDefaults(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, ConfigPath, "version: 1\n")
	for _, tc := range []struct {
		name string
		load func() (*Config, error)
	}{
		{"no session arg", func() (*Config, error) { return LoadConfig(root) }},
		{"nil session", func() (*Config, error) { return LoadConfig(root, nil) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := tc.load()
			if err != nil {
				t.Fatalf("LoadConfig error = %v, want nil", err)
			}
			if !reflect.DeepEqual(cfg.Models, DefaultModels()) {
				t.Errorf("Models = %+v, want %+v", cfg.Models, DefaultModels())
			}
		})
	}
}

func TestInitRouteModels(t *testing.T) {
	cases := []struct {
		name  string
		route initRoute
		want  map[string]Role
	}{
		{
			name:  "chatgpt uses DefaultModels",
			route: initRoute{name: "chatgpt", provider: "chatgpt", model: "ignored"},
			want:  DefaultModels(),
		},
		{
			name:  "catalog provider",
			route: initRoute{name: "supergrok", provider: "supergrok", model: "grok-4"},
			want: map[string]Role{
				"shape":  {Provider: "supergrok", Model: "grok-4", Effort: "high"},
				"build":  {Provider: "supergrok", Model: "grok-4", Effort: "medium"},
				"review": {Provider: "supergrok", Model: "grok-4", Effort: "high"},
			},
		},
		{
			name:  "opencode-go build effort default",
			route: initRoute{name: "opencode-go", provider: "opencode-go", model: "kimi-k3"},
			want: map[string]Role{
				"shape":  {Provider: "opencode-go", Model: "kimi-k3", Effort: "high"},
				"build":  {Provider: "opencode-go", Model: "kimi-k3", Effort: "default"},
				"review": {Provider: "opencode-go", Model: "kimi-k3", Effort: "high"},
			},
		},
		{
			name:  "claude-code",
			route: initRoute{name: ExecutorClaudeCode, executor: ExecutorClaudeCode, model: "claude-sonnet-5-5"},
			want: map[string]Role{
				"shape":  {Executor: ExecutorClaudeCode, Model: "claude-sonnet-5-5", Effort: "high"},
				"build":  {Executor: ExecutorClaudeCode, Model: "claude-sonnet-5-5", Effort: "medium"},
				"review": {Executor: ExecutorClaudeCode, Model: "claude-sonnet-5-5", Effort: "high"},
			},
		},
		{
			name:  "antigravity",
			route: initRoute{name: ExecutorAntigravity, executor: ExecutorAntigravity, model: "gemini-4-neon"},
			want: map[string]Role{
				"shape":  {Executor: ExecutorAntigravity, Model: "gemini-4-neon", Effort: "high"},
				"build":  {Executor: ExecutorAntigravity, Model: "gemini-4-neon", Effort: "medium"},
				"review": {Executor: ExecutorAntigravity, Model: "gemini-4-neon", Effort: "high"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.route.models(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("models() = %+v, want %+v", got, tc.want)
			}
		})
	}
}
