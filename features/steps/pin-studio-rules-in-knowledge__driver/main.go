//go:build ignore

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"

	"github.com/KogenAI/kogen-coordinator/knowledge"
)

type object = map[string]any

const testToken = "studio-rules-test-secret-token"

func setRepo(req *knowledge.Request, repo string) bool {
	v := reflect.ValueOf(req).Elem().FieldByName("Repo")
	if !v.IsValid() || v.Kind() != reflect.String {
		return false
	}
	v.SetString(repo)
	return true
}

func initRepo(root string) error {
	if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		return fmt.Errorf("git init: %v: %s", err, out)
	}
	return os.WriteFile(filepath.Join(root, ".gitignore"), []byte("/.kogen/local/\n"), 0600)
}

func makeFakeCanon(dir string) (string, error) {
	bin := filepath.Join(dir, "canon")
	script := "#!/bin/sh\nif [ \"$1\" = check ]; then exit 0; fi\ncase \"$4\" in\nbuild) echo 'Canon build rule' ;;\nreview) echo 'Canon review rule' ;;\n*) exit 2 ;;\nesac\n"
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		return "", err
	}
	return bin, nil
}

func readFile(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return string(b)
}

func linkExists(root string) bool {
	_, err := os.Lstat(filepath.Join(root, ".kogen", "local", "knowledge"))
	return !os.IsNotExist(err)
}

func errStr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func runIntakeResumeFresh() object {
	tmp, err := os.MkdirTemp("", "pin-rules-irf-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmp)
	root1 := filepath.Join(tmp, "repo1")
	root2 := filepath.Join(tmp, "repo2")
	if err := os.MkdirAll(root1, 0700); err != nil {
		panic(err)
	}
	if err := os.MkdirAll(root2, 0700); err != nil {
		panic(err)
	}
	if err := initRepo(root1); err != nil {
		panic(err)
	}
	if err := initRepo(root2); err != nil {
		panic(err)
	}
	canonBin, err := makeFakeCanon(tmp)
	if err != nil {
		panic(err)
	}

	var rulesCalls atomic.Int32
	var flipped atomic.Bool
	r1JSON := `{"product":"kogen","repo":"kogen-coordinator","rules":[{"id":"rule-alpha","revision":1,"scope":"product","topic":"topic-a","owner":"Almir","text":"r1 alpha rule text","overrides":null},{"id":"rule-beta","revision":2,"scope":"repo","topic":"topic-b","owner":"Team","text":"r1 beta rule text","overrides":{"from":"rule-old"}}]}`
	r2JSON := `{"product":"kogen","repo":"kogen-coordinator","rules":[{"id":"rule-alpha","revision":2,"scope":"product","topic":"topic-a","owner":"Almir","text":"r2 updated rule text","overrides":null}]}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var call struct {
			ID     int
			Method string
			Params struct {
				Name      string
				Arguments object
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&call); err != nil || r.URL.Path != "/mcp" || r.Method != "POST" || r.Header.Get("Authorization") != "Bearer "+testToken || call.ID != 1 || call.Method != "tools/call" {
			w.WriteHeader(400)
			return
		}
		args := call.Params.Arguments
		op := call.Params.Name + " " + fmt.Sprint(args["action"])
		switch op {
		case "studio_products show":
			_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"structuredContent":{"result":{"product":{"id":"kogen"}}}}}`)
		case "studio_workflow rules":
			rulesCalls.Add(1)
			if args["workspace_id"] != "ws" || args["product_id"] != "kogen" || args["repo"] != "kogen-coordinator" {
				w.WriteHeader(400)
				return
			}
			body := r1JSON
			if flipped.Load() {
				body = r2JSON
			}
			_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"structuredContent":{"result":`+body+`}}}`)
		default:
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()

	req := knowledge.Request{
		Root:      root1,
		RunID:     "run1",
		Task:      "pin studio rules",
		Workspace: "ws",
		Product:   "kogen",
		Server:    srv.URL,
		Token:     testToken,
		Canon:     canonBin,
	}
	if !setRepo(&req, "kogen-coordinator") {
		return object{"has_repo_field": false}
	}

	out := object{"has_repo_field": true}
	snap, err := knowledge.Prepare(context.Background(), req)
	out["intake_err"] = errStr(err)
	out["intake_digest"] = snap.Digest
	out["intake_rules_calls"] = rulesCalls.Load()
	k1 := filepath.Join(root1, ".kogen", "local", "knowledge")
	out["intake_shape"] = readFile(filepath.Join(k1, "shape.md"))
	out["intake_build"] = readFile(filepath.Join(k1, "build.md"))
	out["intake_review"] = readFile(filepath.Join(k1, "review.md"))
	out["intake_manifest"] = readFile(filepath.Join(k1, "manifest.json"))

	if err == nil {
		rulesCalls.Store(0)
		flipped.Store(true)
		req.Resume = true
		req.ExpectedDigest = snap.Digest
		rsnap, rerr := knowledge.Prepare(context.Background(), req)
		out["resume_err"] = errStr(rerr)
		out["resume_digest"] = rsnap.Digest
		out["resume_rules_calls"] = rulesCalls.Load()
		out["resume_shape"] = readFile(filepath.Join(k1, "shape.md"))
		out["resume_build"] = readFile(filepath.Join(k1, "build.md"))
		out["resume_review"] = readFile(filepath.Join(k1, "review.md"))
		out["resume_manifest"] = readFile(filepath.Join(k1, "manifest.json"))

		rulesCalls.Store(0)
		fresh := knowledge.Request{
			Root:      root2,
			RunID:     "run2",
			Task:      "pin studio rules",
			Workspace: "ws",
			Product:   "kogen",
			Server:    srv.URL,
			Token:     testToken,
			Canon:     canonBin,
		}
		setRepo(&fresh, "kogen-coordinator")
		fsnap, ferr := knowledge.Prepare(context.Background(), fresh)
		out["fresh_err"] = errStr(ferr)
		out["fresh_digest"] = fsnap.Digest
		out["fresh_rules_calls"] = rulesCalls.Load()
		k2 := filepath.Join(root2, ".kogen", "local", "knowledge")
		out["fresh_shape"] = readFile(filepath.Join(k2, "shape.md"))
		out["fresh_build"] = readFile(filepath.Join(k2, "build.md"))
		out["fresh_review"] = readFile(filepath.Join(k2, "review.md"))
		out["fresh_manifest"] = readFile(filepath.Join(k2, "manifest.json"))
	}
	return out
}

func runEmptyAndOmitted() object {
	tmp, err := os.MkdirTemp("", "pin-rules-eo-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmp)
	root1 := filepath.Join(tmp, "repo1")
	root2 := filepath.Join(tmp, "repo2")
	if err := os.MkdirAll(root1, 0700); err != nil {
		panic(err)
	}
	if err := os.MkdirAll(root2, 0700); err != nil {
		panic(err)
	}
	if err := initRepo(root1); err != nil {
		panic(err)
	}
	if err := initRepo(root2); err != nil {
		panic(err)
	}

	var rulesCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var call struct {
			ID     int
			Method string
			Params struct {
				Name      string
				Arguments object
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&call); err != nil {
			w.WriteHeader(400)
			return
		}
		op := call.Params.Name + " " + fmt.Sprint(call.Params.Arguments["action"])
		switch op {
		case "studio_products show":
			_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"structuredContent":{"result":{"product":{"id":"kogen"}}}}}`)
		case "studio_workflow rules":
			rulesCalls.Add(1)
			_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"structuredContent":{"result":{"product":"kogen","repo":"kogen-coordinator","rules":[]}}}}`)
		default:
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()

	req := knowledge.Request{
		Root:      root1,
		RunID:     "e1",
		Task:      "empty rules",
		Workspace: "ws",
		Product:   "kogen",
		Server:    srv.URL,
		Token:     testToken,
	}
	if !setRepo(&req, "kogen-coordinator") {
		return object{"has_repo_field": false}
	}
	out := object{"has_repo_field": true}
	_, err = knowledge.Prepare(context.Background(), req)
	out["empty_err"] = errStr(err)
	k1 := filepath.Join(root1, ".kogen", "local", "knowledge")
	out["empty_manifest"] = readFile(filepath.Join(k1, "manifest.json"))
	out["empty_shape"] = readFile(filepath.Join(k1, "shape.md"))
	out["empty_build"] = readFile(filepath.Join(k1, "build.md"))
	out["empty_review"] = readFile(filepath.Join(k1, "review.md"))

	rulesCalls.Store(0)
	omitted := knowledge.Request{
		Root:      root2,
		RunID:     "e2",
		Task:      "omitted repo",
		Workspace: "ws",
		Product:   "kogen",
		Server:    srv.URL,
		Token:     testToken,
	}
	_, err = knowledge.Prepare(context.Background(), omitted)
	out["omitted_err"] = errStr(err)
	out["omitted_rules_calls"] = rulesCalls.Load()
	out["omitted_manifest"] = readFile(filepath.Join(root2, ".kogen", "local", "knowledge", "manifest.json"))
	return out
}

func runResumeFailures() object {
	tmp, err := os.MkdirTemp("", "pin-rules-rf-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmp)
	if err := initRepo(tmp); err != nil {
		panic(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var call struct {
			ID     int
			Method string
			Params struct {
				Name      string
				Arguments object
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&call); err != nil {
			w.WriteHeader(400)
			return
		}
		op := call.Params.Name + " " + fmt.Sprint(call.Params.Arguments["action"])
		switch op {
		case "studio_products show":
			_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"structuredContent":{"result":{"product":{"id":"kogen"}}}}}`)
		case "studio_workflow rules":
			_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"structuredContent":{"result":{"product":"kogen","repo":"kogen-coordinator","rules":[{"id":"rule-1","revision":1,"scope":"repo","topic":"t1","owner":"Almir","text":"r1 text","overrides":null}]}}}}`)
		default:
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()

	req := knowledge.Request{
		Root:      tmp,
		RunID:     "rf1",
		Task:      "resume failure checks",
		Workspace: "ws",
		Product:   "kogen",
		Server:    srv.URL,
		Token:     testToken,
	}
	if !setRepo(&req, "kogen-coordinator") {
		return object{"has_repo_field": false}
	}
	out := object{"has_repo_field": true}
	snap, err := knowledge.Prepare(context.Background(), req)
	out["intake_err"] = errStr(err)
	if err != nil {
		return out
	}

	changed := req
	changed.Resume = true
	changed.ExpectedDigest = snap.Digest
	setRepo(&changed, "other-repo")
	_, err = knowledge.Prepare(context.Background(), changed)
	out["changed_repo_err"] = errStr(err)

	omitted := req
	omitted.Resume = true
	omitted.ExpectedDigest = snap.Digest
	setRepo(&omitted, "")
	_, err = knowledge.Prepare(context.Background(), omitted)
	out["omitted_repo_err"] = errStr(err)

	buildFile := filepath.Join(tmp, ".kogen", "local", "knowledge", "build.md")
	_ = os.Chmod(buildFile, 0600)
	_ = os.WriteFile(buildFile, []byte("tampered"), 0400)
	tampered := req
	tampered.Resume = true
	tampered.ExpectedDigest = snap.Digest
	_, err = knowledge.Prepare(context.Background(), tampered)
	out["tampered_err"] = errStr(err)
	return out
}

func runRefusals() object {
	probe := knowledge.Request{}
	if !setRepo(&probe, "x") {
		return object{"has_repo_field": false}
	}
	type refusalCase struct {
		name     string
		repo     string
		noStudio bool
		raw      string
		trailing bool
	}
	cases := []refusalCase{
		{name: "missing-studio", repo: "kogen-coordinator", noStudio: true},
		{name: "invalid-repo-traversal", repo: "../bad"},
		{name: "invalid-repo-space", repo: "bad repo"},
		{name: "invalid-repo-control", repo: "bad\x01repo"},
		{name: "trailing-jsonrpc", repo: "kogen-coordinator", raw: `{"product":"kogen","repo":"kogen-coordinator","rules":[]}`, trailing: true},
		{name: "dup-top-key", repo: "kogen-coordinator", raw: `{"product":"kogen","product":"kogen","repo":"kogen-coordinator","rules":[]}`},
		{name: "dup-rule-key", repo: "kogen-coordinator", raw: `{"product":"kogen","repo":"kogen-coordinator","rules":[{"id":"r1","id":"r1","revision":1,"scope":"repo","topic":"t1","owner":"o","text":"x","overrides":null}]}`},
		{name: "wrong-product", repo: "kogen-coordinator", raw: `{"product":"other","repo":"kogen-coordinator","rules":[]}`},
		{name: "wrong-repo", repo: "kogen-coordinator", raw: `{"product":"kogen","repo":"other","rules":[]}`},
		{name: "null-rules", repo: "kogen-coordinator", raw: `{"product":"kogen","repo":"kogen-coordinator","rules":null}`},
		{name: "empty-id", repo: "kogen-coordinator", raw: `{"product":"kogen","repo":"kogen-coordinator","rules":[{"id":"","revision":1,"scope":"repo","topic":"t1","owner":"o","text":"x","overrides":null}]}`},
		{name: "null-revision", repo: "kogen-coordinator", raw: `{"product":"kogen","repo":"kogen-coordinator","rules":[{"id":"r1","revision":null,"scope":"repo","topic":"t1","owner":"o","text":"x","overrides":null}]}`},
		{name: "missing-overrides", repo: "kogen-coordinator", raw: `{"product":"kogen","repo":"kogen-coordinator","rules":[{"id":"r1","revision":1,"scope":"repo","topic":"t1","owner":"o","text":"x"}]}`},
		{name: "dup-rule-id", repo: "kogen-coordinator", raw: `{"product":"kogen","repo":"kogen-coordinator","rules":[{"id":"r1","revision":1,"scope":"repo","topic":"t1","owner":"o","text":"x","overrides":null},{"id":"r1","revision":2,"scope":"repo","topic":"t2","owner":"o","text":"y","overrides":null}]}`},
		{name: "dup-rule-topic", repo: "kogen-coordinator", raw: `{"product":"kogen","repo":"kogen-coordinator","rules":[{"id":"r1","revision":1,"scope":"repo","topic":"t1","owner":"o","text":"x","overrides":null},{"id":"r2","revision":2,"scope":"repo","topic":"t1","owner":"o","text":"y","overrides":null}]}`},
		{name: "token-leak", repo: "kogen-coordinator", raw: `{"product":"kogen","repo":"kogen-coordinator","rules":[{"id":"r1","revision":1,"scope":"repo","topic":"t1","owner":"o","text":"leaked ` + testToken + `","overrides":null}]}`},
	}

	results := make([]object, 0, len(cases))
	for _, tc := range cases {
		root, err := os.MkdirTemp("", "pin-rules-ref-")
		if err != nil {
			panic(err)
		}
		if err := initRepo(root); err != nil {
			os.RemoveAll(root)
			panic(err)
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var call struct {
				ID     int
				Method string
				Params struct {
					Name      string
					Arguments object
				}
			}
			if err := json.NewDecoder(r.Body).Decode(&call); err != nil {
				w.WriteHeader(400)
				return
			}
			op := call.Params.Name + " " + fmt.Sprint(call.Params.Arguments["action"])
			switch op {
			case "studio_products show":
				_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"structuredContent":{"result":{"product":{"id":"kogen"}}}}}`)
			case "studio_workflow rules":
				body := `{"jsonrpc":"2.0","id":1,"result":{"structuredContent":{"result":` + tc.raw + `}}}`
				if tc.trailing {
					body += `{}`
				}
				_, _ = io.WriteString(w, body)
			default:
				w.WriteHeader(400)
			}
		}))
		req := knowledge.Request{
			Root:      root,
			RunID:     "ref1",
			Task:      "refusal check",
			Workspace: "ws",
			Product:   "kogen",
			Server:    srv.URL,
			Token:     testToken,
		}
		if tc.noStudio {
			req.Workspace = ""
			req.Product = ""
			req.Server = ""
			req.Token = ""
		}
		setRepo(&req, tc.repo)
		_, err = knowledge.Prepare(context.Background(), req)
		msg := errStr(err)
		results = append(results, object{
			"name":         tc.name,
			"err":          msg,
			"published":    linkExists(root),
			"leaked_token": strings.Contains(msg, testToken),
		})
		srv.Close()
		os.RemoveAll(root)
	}
	return object{"has_repo_field": true, "cases": results}
}

func main() {
	var out object
	switch os.Args[1] {
	case "intake-resume-fresh":
		out = runIntakeResumeFresh()
	case "empty-and-omitted":
		out = runEmptyAndOmitted()
	case "resume-failures":
		out = runResumeFailures()
	case "refusals":
		out = runRefusals()
	default:
		panic("unknown mode: " + os.Args[1])
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		panic(err)
	}
}
