//go:build ignore

package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/KogenAI/kogen-coordinator/git"
)

type output struct {
	Paths []string `json:"paths"`
	Error string   `json:"error"`
}

func main() {
	dir := os.Args[1]
	env := append(git.CleanEnv(os.Environ()),
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_CEILING_DIRECTORIES="+filepath.Dir(dir),
	)
	paths, err := git.New(dir, env).Unignored()
	if paths == nil {
		paths = []string{}
	}
	out := output{Paths: paths}
	if err != nil {
		out.Error = err.Error()
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		panic(err)
	}
}
