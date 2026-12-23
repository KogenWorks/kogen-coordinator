//go:build ignore

// Command driver calls package silencing for the acceptance steps: a JSON request on stdin, a
// JSON answer on stdout. The step file builds it by name; the tag keeps it out of ./... .
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/KogenAI/kogen-coordinator/git"
	"github.com/KogenAI/kogen-coordinator/silencing"
)

type request struct {
	// Files are read one by one when Repo is empty and there is no Text.
	Files []struct{ Path, Text string }
	// Text is read for permissions.
	Text string
	// Repo is compared from Before to After; Text then holds the permissions.
	Repo, Before, After string
	Exclude             []string
	Content             map[string]string
}

type answer struct {
	Markers                       []any
	Permissions, Mistakes, Result any
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	var in request
	if err := json.NewDecoder(os.Stdin).Decode(&in); err != nil {
		return err
	}
	var out answer
	for _, f := range in.Files {
		out.Markers = append(out.Markers, silencing.Find(f.Path, f.Text))
	}
	permissions, mistakes := silencing.Permissions(in.Text)
	out.Permissions, out.Mistakes = permissions, mistakes
	if in.Repo != "" {
		result, err := silencing.Compare(git.New(in.Repo, nil), in.Before, in.After, silencing.Options{
			Exclude: in.Exclude, Content: in.Content, Permissions: permissions,
		})
		if err != nil {
			return err
		}
		out.Result = result
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}
