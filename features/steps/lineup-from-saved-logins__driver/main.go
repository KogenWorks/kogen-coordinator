package main

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"

	"github.com/KogenAI/kogen-coordinator/project"
	"github.com/KogenAI/kogen-loop/sys"
)

type result struct {
	Returned bool
	Roles    map[string]project.Role
	Progress []string
	Error    *diagnostic
}

type diagnostic struct {
	Class, Reason, Detail string
	Exit                  int
	Lines                 []string
}

func main() {
	root, home, pathEnv, initRoute := os.Args[1], os.Args[2], os.Args[3], os.Args[4]
	env := []string{"HOME=" + home, "PATH=" + pathEnv}
	if initRoute != "" {
		env = append(env, "KOGEN_INIT_ROUTE="+initRoute)
	}
	var progress strings.Builder
	s := sys.NewWith(env, root)
	s.Stderr = &progress

	fn := reflect.ValueOf(project.LoadConfig)
	var out []reflect.Value
	if fn.Type().NumIn() == 1 {
		out = fn.Call([]reflect.Value{reflect.ValueOf(root)})
	} else {
		out = fn.Call([]reflect.Value{reflect.ValueOf(root), reflect.ValueOf(s)})
	}

	var cfg *project.Config
	if !out[0].IsNil() {
		cfg = out[0].Interface().(*project.Config)
	}
	var err error
	if !out[1].IsNil() {
		err = out[1].Interface().(error)
	}

	var lines []string
	if raw := strings.TrimSuffix(progress.String(), "\n"); raw != "" {
		lines = strings.Split(raw, "\n")
	}

	res := result{Returned: cfg != nil, Progress: lines}
	if cfg != nil {
		res.Roles = cfg.Models
	}
	if err != nil {
		e, ok := sys.AsError(err)
		if !ok {
			panic(err)
		}
		res.Error = &diagnostic{e.Class, e.Reason, e.Detail, e.Exit, e.Lines}
	}
	if err := json.NewEncoder(os.Stdout).Encode(res); err != nil {
		panic(err)
	}
}
