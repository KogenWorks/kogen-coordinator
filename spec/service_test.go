//go:build spec

package spec_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/KogenAI/kogen-coordinator/record"
)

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
