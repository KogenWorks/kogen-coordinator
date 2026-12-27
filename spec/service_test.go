//go:build spec

package spec_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/KogenAI/kogen-coordinator/record"
	"github.com/KogenAI/kogen-coordinator/rules"
)

const token = "spec-token-value"

type studio struct {
	status, requests, version int
	failure, defect           string
	empty                     bool
	cancel                    context.CancelFunc
}

type cutReply struct{ then func() }

func (c cutReply) Read([]byte) (int, error) {
	c.then()
	return 0, io.ErrUnexpectedEOF
}

func (s *studio) RoundTrip(r *http.Request) (*http.Response, error) {
	s.requests++
	reply := func(status int, body io.Reader) (*http.Response, error) {
		return &http.Response{StatusCode: status, Body: io.NopCloser(body), Header: http.Header{}}, nil
	}
	q := r.URL.Query()
	if r.Header.Get("Authorization") != "Bearer "+token || q.Get("workspace_id") == "" {
		return reply(401, strings.NewReader(""))
	}
	body := s.body(q.Get("workspace_id"), q.Get("product_id"), q.Get("repo"))
	switch s.failure {
	case "no connection":
		return nil, errors.New("connection refused")
	case "a reply cut off":
		return reply(200, io.MultiReader(strings.NewReader(body[:10]), cutReply{func() {}}))
	case "a reply over 16 MiB":
		return reply(200, strings.NewReader(body+strings.Repeat(" ", 16<<20)))
	case "during the request":
		s.cancel()
		return nil, context.Canceled
	case "during the reply":
		return reply(200, cutReply{s.cancel})
	}
	return reply(s.status, strings.NewReader(body))
}

func (s *studio) body(workspace, product, repo string) string {
	rule := map[string]any{"id": "a", "revision": "<1>", "scope": "s", "topic": "t", "text": "be <brief>", "owner": "o", "overrides": map[string]any{"why": "<a&b>"}}
	other := map[string]any{"id": "b", "revision": 2, "scope": "s", "topic": "u", "text": "x", "owner": "o", "overrides": nil}
	if scope := workspace + "/" + product + "/" + repo; scope != "w/p/r" {
		rule["text"] = "rule of " + scope
	}
	if s.version > 0 {
		rule["text"] = "newer " + strconv.Itoa(s.version)
	}
	list := []any{rule}
	answer := map[string]any{"product": product, "repo": repo}
	field, without := strings.CutPrefix(s.defect, "no ")
	empty, emptied := strings.CutPrefix(s.defect, "an empty ")
	switch {
	case s.defect == "another product":
		answer["product"] = "other"
	case s.defect == "another repo":
		answer["repo"] = "other"
	case without && (field == "product" || field == "repo"):
		delete(answer, field)
	case without && field != "rules":
		delete(rule, field)
	case emptied:
		rule[empty] = ""
	case s.defect == "a numeric text":
		rule["text"] = 1
	case s.defect == "a null revision":
		rule["revision"] = nil
	case s.defect == "a repeated id":
		other["id"] = "a"
		list = append(list, other)
	case s.defect == "a repeated topic":
		other["topic"] = "t"
		list = append(list, other)
	case s.defect == "a rule that is no object":
		list = append(list, "b")
	}
	if s.empty {
		list = []any{}
	}
	switch s.defect {
	case "no rules":
	case "null rules":
		answer["rules"] = nil
	case "rules that are an object":
		answer["rules"] = map[string]any{}
	default:
		answer["rules"] = list
	}
	b, err := json.Marshal(answer)
	if err != nil {
		panic(err)
	}
	text := string(b)
	switch s.defect {
	case "no JSON":
		text = "{"
	case "an array":
		text = "[]"
	case "trailing data":
		text += "{}"
	case "a duplicate key":
		text = `{"repo":"r",` + text[1:]
	case "a rule with a duplicate key":
		text = strings.Replace(text, `"id":"a"`, `"id":"a","id":"a"`, 1)
	}
	return text
}

func rulesFile(scope, policy string) string {
	part := strings.Split(scope, "/")
	return "version: 1\nurl: http://studio.invalid\nworkspace_id: " + part[0] + "\nproduct_id: " + part[1] + "\nrepo: " + part[2] + "\ntoken_env: SPEC_TOKEN\non_unavailable: " + policy + "\n"
}

func (w *world) studio() *studio {
	if _, ok := w.data["studio"]; !ok {
		w.data["studio"] = &studio{status: 200}
	}
	return w.data["studio"].(*studio)
}

func (w *world) configureRules(policy string) {
	w.write(rules.ConfigPath, rulesFile("w/p/r", policy))
	w.studio()
	w.data["token"] = token
}

func (w *world) load() {
	s := w.studio()
	value, _ := w.data["token"].(string)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.cancel = cancel
	w.data["loads"] = w.number("loads") + 1
	at := time.Date(2026, 1, 1, 0, 0, w.number("loads"), 0, time.UTC)
	w.data["snapshot"], w.err = rules.Load(ctx, w.root, rules.Options{
		Getenv: func(name string) string {
			if name == "SPEC_TOKEN" || name == "OTHER_TOKEN" {
				return value
			}
			return ""
		},
		Now:    func() time.Time { return at },
		Log:    func(line string) { w.data["log"] = w.log() + line + "\n" },
		Client: &http.Client{Transport: s},
	})
}

func (w *world) number(key string) int {
	n, _ := w.data[key].(int)
	return n
}

func (w *world) remember() {
	w.load()
	w.ok(w.err)
	w.data["live"], w.data["cache"] = w.data["snapshot"], w.cacheText()
}

func (w *world) cacheLive(scope string) {
	w.write(rules.ConfigPath, rulesFile(scope, "hold"))
	w.data["token"] = token
	before := w.cacheFiles()
	w.remember()
	snap := w.data["snapshot"].(*rules.Snapshot)
	w.equal("origin", snap.Origin, rules.Live)
	w.equal("scope", snap.Scope.WorkspaceID+"/"+snap.Scope.ProductID+"/"+snap.Scope.Repo, scope)
	w.data["live "+scope] = snap
	for _, file := range w.cacheFiles() {
		if !slices.Contains(before, file) {
			w.data["file "+scope] = file
		}
	}
}

func (w *world) cacheText() string {
	var all strings.Builder
	for _, file := range w.cacheFiles() {
		b, err := os.ReadFile(file)
		w.ok(err)
		all.Write(b)
	}
	return all.String()
}

func (w *world) cachedIs(live *rules.Snapshot, reason string) {
	w.ok(w.err)
	got := w.data["snapshot"].(*rules.Snapshot)
	want := *live
	want.Origin, want.FallbackReason = rules.Cached, reason
	shown := func(s rules.Snapshot) string {
		b, err := json.Marshal(s)
		w.ok(err)
		return string(b)
	}
	w.equal("cached snapshot", shown(*got), shown(want))
	w.equal("rules are a list", got.Rules != nil, true)
}

func (w *world) log() string {
	s, _ := w.data["log"].(string)
	return s
}

func (w *world) cacheFiles() []string {
	files, err := filepath.Glob(filepath.Join(w.root, ".kogen/local/studio-rules/*.json"))
	w.ok(err)
	return files
}

func (w *world) record() *record.Writer { return w.data["record"].(*record.Writer) }

func (w *world) lines() []map[string]any {
	b, err := os.ReadFile(filepath.Join(w.root, ".kogen/local/records/spec.ndjson"))
	w.ok(err)
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var m map[string]any
		w.ok(json.Unmarshal([]byte(line), &m))
		out = append(out, m)
	}
	return out
}

func standardEvent(name string) map[string]any {
	switch name {
	case "model_turn":
		return map[string]any{"role": "build", "round": 1, "model": "m", "effort": "low", "wall_ms": 1, "usage": map[string]any{"input": 1}}
	case "tool_use":
		return map[string]any{"role": "build", "round": 1, "name": "read", "elapsed_ms": 1, "status": "ok"}
	case "check_run":
		return map[string]any{"name": "test", "command": "go test", "wall_ms": 1, "exit": 0, "source": "run"}
	case "round":
		return map[string]any{"n": 1, "wall_ms": 1, "gates": []any{}, "feedback": "f"}
	case "wait":
		return map[string]any{"kind": "limit", "wall_ms": 1}
	case "allowance":
		return map[string]any{"name": "weekly", "fraction": 0.5}
	}
	return map[string]any{}
}

func (w *world) fieldValue(text string) any {
	switch text {
	case "NaN":
		return math.NaN()
	case "+Inf":
		return math.Inf(1)
	case "-Inf":
		return math.Inf(-1)
	case "huge float":
		return 1e19
	case "float32 NaN":
		return float32(math.NaN())
	case "float32 +Inf":
		return float32(math.Inf(1))
	case "float32 0.5":
		return float32(0.5)
	case "float32 1.5":
		return float32(1.5)
	case "float32 huge":
		return float32(1e19)
	case "number 1.5":
		return json.Number("1.5")
	case "huge uint":
		return uint(math.MaxUint64)
	case "huge uint64":
		return uint64(math.MaxUint64)
	}
	var v any
	w.ok(json.Unmarshal([]byte(text), &v))
	return v
}

func (w *world) recordText() string {
	b, err := os.ReadFile(filepath.Join(w.root, ".kogen/local/records/spec.ndjson"))
	w.ok(err)
	return string(b)
}

func init() {
	bind(`a "([a-z_]+)" event with "(.*)" set to (.*) is written`, func(w *world, a []string) {
		fields := standardEvent(a[0])
		target, key := fields, a[1]
		if outer, inner, ok := strings.Cut(key, "."); ok {
			target, key = fields[outer].(map[string]any), inner
		}
		if a[2] == "missing" {
			delete(target, key)
		} else {
			target[key] = w.fieldValue(a[2])
		}
		w.data["before"] = w.recordText()
		w.err = w.record().Event("build", a[0], fields)
	})
	bind(`a well-formed event named "(.*)" is written`, func(w *world, a []string) {
		w.data["before"] = w.recordText()
		w.err = w.record().Event("build", a[0], standardEvent("wait"))
	})
	bind(`the event is written`, func(w *world, _ []string) {
		w.ok(w.err)
		w.equal("lines", len(w.lines()), 2)
	})
	bind(`the event is refused and nothing is written`, func(w *world, _ []string) {
		if w.err == nil {
			w.t.Fatal("the event was accepted")
		}
		w.equal("record", w.recordText(), w.data["before"])
		w.ok(w.record().Event("build", "note", nil))
		w.ok(w.record().Close(record.Outcome{}))
		lines := w.lines()
		w.equal("lines", len(lines), 3)
		w.equal("seq", lines[1]["seq"], float64(2))
		end := lines[2]
		for _, key := range []string{"usage", "tool_calls", "checks", "waits"} {
			total, ok := end[key].(map[string]any)
			w.equal("summary "+key, ok && len(total) == 0, true)
		}
		w.equal("summary rounds", end["rounds"], float64(0))
	})
	bind(`a project configured to "([a-z]+)" with a cached snapshot`, func(w *world, a []string) {
		w.configureRules(a[0])
		w.remember()
	})
	bind(`a configured project with a cached snapshot of no rules`, func(w *world, _ []string) {
		w.studio().empty = true
		w.cacheLive("w/p/r")
	})
	bind(`Studio fails by "(.*)" and the rules are loaded`, func(w *world, a []string) {
		if code, ok := strings.CutPrefix(a[0], "status "); ok {
			n, err := strconv.Atoi(code)
			w.ok(err)
			w.studio().status = n
		} else {
			w.studio().failure = a[0]
		}
		w.load()
	})
	bind(`Studio replies with (.*) and the rules are loaded`, func(w *world, a []string) {
		w.studio().defect = a[0]
		w.load()
	})
	bind(`the cached snapshot is used for the reason "(.*)"`, func(w *world, a []string) {
		w.cachedIs(w.data["live"].(*rules.Snapshot), a[0])
		w.equal("cache unchanged", w.cacheText(), w.data["cache"])
	})
	bind(`a cached snapshot of scope "(.*)"`, func(w *world, a []string) { w.cacheLive(a[0]) })
	bind(`scope "(.*)" meets an outage`, func(w *world, a []string) {
		w.write(rules.ConfigPath, rulesFile(a[0], "hold"))
		w.studio().status = 503
		w.load()
	})
	bind(`the snapshot cached for scope "(.*)" is used`, func(w *world, a []string) {
		w.cachedIs(w.data["live "+a[0]].(*rules.Snapshot), "http_503")
	})
	bind(`the cache file of scope "(.*)" takes the place of the one of scope "(.*)"`, func(w *world, a []string) {
		b, err := os.ReadFile(w.data["file "+a[0]].(string))
		w.ok(err)
		w.ok(os.WriteFile(w.data["file "+a[1]].(string), b, 0o644))
	})
	bind(`Studio now has a newer rule which is loaded`, func(w *world, _ []string) {
		w.studio().version = 2
		w.remember()
	})
	bind(`the rules file is rewritten with quotes, comments and another address, token variable and policy`, func(w *world, _ []string) {
		w.write(rules.ConfigPath, "# scope\nversion: 1 # one\r\nurl: https://elsewhere.invalid/base/\nworkspace_id: \"w\"\nproduct_id: 'p' # p\nrepo: r # r\ntoken_env: OTHER_TOKEN\non_unavailable: unavailable\n")
	})
	bind(`the cache file claims another authority`, func(w *world, _ []string) {
		b, err := os.ReadFile(w.cacheFiles()[0])
		w.ok(err)
		w.ok(os.WriteFile(w.cacheFiles()[0], []byte(strings.Replace(string(b), "advisory", "binding", 1)), 0o644))
		w.data["cache"] = w.cacheText()
	})
	bind(`the context ends (during the request|during the reply) and the rules are loaded`, func(w *world, a []string) {
		w.studio().failure = a[0]
		w.load()
	})
	bind(`loading returns the context error and no snapshot`, func(w *world, _ []string) {
		w.equal("error", w.err, context.Canceled)
		w.equal("no snapshot", w.data["snapshot"].(*rules.Snapshot) == nil, true)
	})

	bind(`a configured project and Studio answering with one rule`, func(w *world, _ []string) { w.configureRules("hold") })
	bind(`a project configured to "(.*)" and Studio answering with one rule`, func(w *world, a []string) { w.configureRules(a[0]) })
	bind(`a configured project with a cached snapshot`, func(w *world, _ []string) {
		w.configureRules("hold")
		w.remember()
	})
	bind(`the token is unset`, func(w *world, _ []string) {
		w.data["token"] = ""
		w.data["studio"].(*studio).requests = 0
	})
	bind(`the cached rule text is edited`, func(w *world, _ []string) {
		path := w.cacheFiles()[0]
		b, err := os.ReadFile(path)
		w.ok(err)
		w.ok(os.WriteFile(path, []byte(strings.Replace(string(b), "brief", "loud", 1)), 0o644))
	})
	bind(`a project without the rules file`, func(w *world, _ []string) { w.data["token"] = token })
	bind(`the rules are loaded`, func(w *world, _ []string) { w.load() })
	bind(`Studio answers (\d+) and the rules are loaded`, func(w *world, a []string) {
		n, err := strconv.Atoi(a[0])
		w.ok(err)
		w.data["studio"].(*studio).status = n
		w.load()
	})
	bind(`the snapshot is "(.*)" and "(.*)" with one rule`, func(w *world, a []string) {
		w.ok(w.err)
		s := w.data["snapshot"].(*rules.Snapshot)
		w.equal("authority", s.Authority, a[0])
		w.equal("origin", string(s.Origin), a[1])
		w.equal("rules", len(s.Rules), 1)
		w.equal("text", s.Rules[0].Text, "be <brief>")
	})
	bind(`the cache file exists`, func(w *world, _ []string) { w.equal("cache files", len(w.cacheFiles()), 1) })
	bind(`the fallback reason is "(.*)"`, func(w *world, a []string) {
		w.equal("reason", w.data["snapshot"].(*rules.Snapshot).FallbackReason, a[0])
	})
	bind(`loading fails with class "(.*)"`, func(w *world, a []string) {
		var e *rules.Error
		if !errors.As(w.err, &e) {
			w.t.Fatalf("got %v", w.err)
		}
		w.equal("class", e.Class, a[0])
	})
	bind(`no request was made`, func(w *world, _ []string) { w.equal("requests", w.data["studio"].(*studio).requests, 0) })
	bind(`loading reports that rules are not configured`, func(w *world, _ []string) {
		w.equal("not configured", errors.Is(w.err, rules.ErrNotConfigured), true)
	})
	bind(`the project folder is empty`, func(w *world, _ []string) {
		entries, err := os.ReadDir(w.root)
		w.ok(err)
		w.equal("entries", len(entries), 0)
	})
	bind(`no log line or cache file holds the token`, func(w *world, _ []string) {
		if w.log() == "" || w.err == nil {
			w.t.Fatal("nothing was logged or refused")
		}
		all := w.log() + w.err.Error()
		w.ok(filepath.WalkDir(w.root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := os.ReadFile(p)
			all += string(b)
			return err
		}))
		w.equal("token present", strings.Contains(all, token), false)
	})

	bind(`an open record`, func(w *world, _ []string) {
		r, err := record.Open(w.root, record.Options{Run: "spec", Command: "build"})
		w.ok(err)
		w.ok(r.Err())
		w.t.Cleanup(func() { r.Close(record.Outcome{}) })
		w.data["record"] = r
	})
	bind(`a "note" event is written and the record is closed`, func(w *world, _ []string) {
		w.ok(w.record().Event("build", "note", map[string]any{"a": "b"}))
		w.ok(w.record().Close(record.Outcome{Outcome: "landed"}))
	})
	bind(`the lines are "(.*)" numbered from 1`, func(w *world, a []string) {
		var names []string
		for i, l := range w.lines() {
			names = append(names, l["event"].(string))
			w.equal("seq", l["seq"], float64(i+1))
			w.equal("run", l["run"], "spec")
		}
		w.equal("events", strings.Join(names, ","), a[0])
	})
	bind(`a "(.*)" event is written with no fields`, func(w *world, a []string) {
		w.err = w.record().Event("build", a[0], map[string]any{})
	})
	bind(`the event is refused and the record has (\d+) lines?`, func(w *world, a []string) {
		if w.err == nil {
			w.t.Fatal("the event was accepted")
		}
		w.equal("lines", strconv.Itoa(len(w.lines())), a[0])
	})
	bind(`a "note" event is written with a text of (\d+) bytes`, func(w *world, a []string) {
		n, err := strconv.Atoi(a[0])
		w.ok(err)
		w.data["text"] = strings.Repeat("x", n)
		w.ok(w.record().Event("build", "note", map[string]any{"text": w.data["text"], "small": strings.Repeat("y", n-1)}))
	})
	bind(`the line holds the hash and the size (\d+) instead of the text`, func(w *world, a []string) {
		line := w.lines()[1]
		sum := sha256.Sum256([]byte(w.data["text"].(string)))
		w.equal("text", line["text"], nil)
		w.equal("hash", line["text_sha256"], hex.EncodeToString(sum[:]))
		w.equal("size", strconv.Itoa(int(line["text_bytes"].(float64))), a[0])
		w.equal("4096 bytes kept", len(line["small"].(string)), 4096)
	})
	bind(`a sidecar file "(.*)" is written`, func(w *world, a []string) {
		_, w.err = w.record().File(a[0], []byte("x"))
	})
	bind(`it is refused`, func(w *world, _ []string) {
		if w.err == nil {
			w.t.Fatal("the file was written")
		}
	})
	bind(`the record is closed and a "note" event is written`, func(w *world, _ []string) {
		w.ok(w.record().Close(record.Outcome{}))
		w.err = w.record().Event("build", "note", nil)
	})
}
