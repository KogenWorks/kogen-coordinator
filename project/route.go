package project

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/KogenAI/kogen-loop/provider"
	"github.com/KogenAI/kogen-loop/sys"
)

const (
	claudeCodeDefaultModel  = "claude-sonnet-5-5"
	antigravityDefaultModel = "gemini-4-neon"
)

type initRoute struct {
	name     string
	provider string
	executor string
	model    string
}

func (r initRoute) models() map[string]Role {
	if r.provider == DefaultProvider {
		return DefaultModels()
	}
	if r.executor != "" {
		buildEffort := "medium"
		if r.executor == ExecutorClaudeCode {
			buildEffort = "low"
		}
		return map[string]Role{
			"shape":  {Executor: r.executor, Model: r.model, Effort: "high"},
			"build":  {Executor: r.executor, Model: r.model, Effort: buildEffort},
			"review": {Executor: r.executor, Model: r.model, Effort: "high"},
		}
	}
	buildEffort := "medium"
	if r.provider == "opencode-go" {
		buildEffort = "default"
	}
	return map[string]Role{
		"shape":  {Provider: r.provider, Model: r.model, Effort: "high"},
		"build":  {Provider: r.provider, Model: r.model, Effort: buildEffort},
		"review": {Provider: r.provider, Model: r.model, Effort: "high"},
	}
}

func selectRuntimeRoute(s *sys.Session) (initRoute, string, error) {
	home, ok := s.LookupEnv("HOME")
	if !ok {
		home, _ = os.UserHomeDir()
	}
	pathEnv := s.Getenv("PATH")
	requested := strings.TrimSpace(s.Getenv("KOGEN_INIT_ROUTE"))

	if requested == ExecutorAntigravity {
		if findExecutableOnPath(pathEnv, "agy") {
			return initRoute{
				name:     ExecutorAntigravity,
				executor: ExecutorAntigravity,
				model:    antigravityDefaultModel,
			}, "KOGEN_INIT_ROUTE", nil
		}
		return initRoute{}, "", sys.Fail("provider", "selection_required", "KOGEN_INIT_ROUTE=antigravity requested, but agy was not found on PATH", 4)
	}

	saved := savedLoginRoutes(home)
	names := make([]string, len(saved))
	for i, r := range saved {
		names[i] = r.name
	}

	if requested != "" {
		for _, r := range saved {
			if r.name == requested {
				return r, "KOGEN_INIT_ROUTE", nil
			}
		}
		available := "none"
		if len(names) > 0 {
			available = strings.Join(names, ", ")
		}
		return initRoute{}, "", sys.Fail("provider", "selection_required", fmt.Sprintf("KOGEN_INIT_ROUTE=%s is not available; saved routes: %s", requested, available), 4)
	}

	switch len(saved) {
	case 1:
		return saved[0], "only saved login", nil
	case 0:
		if findExecutableOnPath(pathEnv, "agy") {
			return initRoute{
				name:     ExecutorAntigravity,
				executor: ExecutorAntigravity,
				model:    antigravityDefaultModel,
			}, "no saved login; agy found on PATH", nil
		}
		err := sys.Fail("provider", "login", "no saved login or agy found on PATH", 4)
		err.Lines = loginRouteLines()
		return initRoute{}, "", err
	default:
		why := fmt.Sprintf("first of %s saved logins; pin one in %s", strings.Join(names, ", "), ModelsPath)
		return saved[0], why, nil
	}
}

func savedLoginRoutes(home string) []initRoute {
	var routes []initRoute
	for _, info := range provider.Catalog() {
		if info.Name == "openai-compatible" {
			continue
		}
		if provider.RequireLogin(home, []provider.Role{{Provider: info.Name}}) != nil {
			continue
		}
		model := ""
		if len(info.Models) > 0 {
			model = info.Models[0]
		}
		routes = append(routes, initRoute{
			name:     info.Name,
			provider: info.Name,
			model:    model,
		})
	}
	if _, ok := provider.ClaudeCodeToken(home); ok {
		routes = append(routes, initRoute{
			name:     ExecutorClaudeCode,
			executor: ExecutorClaudeCode,
			model:    claudeCodeDefaultModel,
		})
	}
	return routes
}

func findExecutableOnPath(pathEnv, name string) bool {
	for _, dir := range filepath.SplitList(pathEnv) {
		if dir == "" {
			continue
		}
		info, err := os.Stat(filepath.Join(dir, name))
		if err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return true
		}
	}
	return false
}

func loginRouteLines() []string {
	var lines []string
	for _, info := range provider.Catalog() {
		if info.Name == "openai-compatible" {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s: not signed in (run: kogen provider login %s)", info.Name, info.Name))
	}
	lines = append(lines, "claude-code: no saved claude-code token")
	lines = append(lines, "antigravity: agy not found on PATH")
	return lines
}
