package main

import (
	"encoding/json"
	"os"

	"github.com/KogenAI/kogen-coordinator/project"
	"github.com/KogenAI/kogen-loop/sys"
)

type result struct {
	Returned bool
	Roles    map[string]project.Role
	Error    *diagnostic
}

type diagnostic struct {
	Class, Reason, Detail string
	Exit                  int
	Lines                 []string
}

func observe(returned bool, roles map[string]project.Role, err error) result {
	r := result{Returned: returned, Roles: roles}
	if err != nil {
		e, ok := sys.AsError(err)
		if !ok {
			panic(err)
		}
		r.Error = &diagnostic{e.Class, e.Reason, e.Detail, e.Exit, e.Lines}
	}
	return r
}

func main() {
	root, mode := os.Args[1], os.Args[2]
	if mode == "catalog" {
		if err := json.NewEncoder(os.Stdout).Encode(project.Providers); err != nil {
			panic(err)
		}
		return
	}
	cfg, err := project.LoadConfig(root)
	var roles map[string]project.Role
	if cfg != nil {
		roles = cfg.Models
	}
	out := map[string]result{"LoadConfig": observe(cfg != nil, roles, err)}
	if mode == "lineup" {
		lineup, err := project.LoadModels(root)
		roles = nil
		if lineup != nil {
			roles = lineup.Roles
		}
		out["LoadModels"] = observe(lineup != nil, roles, err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		panic(err)
	}
}
