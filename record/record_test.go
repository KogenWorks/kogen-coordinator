package record

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func readLines(t *testing.T, root, run string) []map[string]any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, ".kogen/local/records", run+".ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("got invalid line %q: %v", l, err)
		}
		out = append(out, m)
	}
	return out
}

func TestLifecycleAndFolding(t *testing.T) {
	root := t.TempDir()
	w, err := Open(root, Options{Run: "r1", Command: "build", Intent: "x"})
	if err != nil {
		t.Fatal(err)
	}
	turn := func(in any) map[string]any {
		return map[string]any{"role": "build", "round": 0, "model": "m", "effort": "", "wall_ms": 1,
			"usage": map[string]any{"input": in, "output": 5}}
	}
	if err := w.Event("build", "model_turn", turn(1000)); err != nil {
		t.Fatal(err)
	}
	if err := w.Event("build", "model_turn", turn(nil)); err != nil {
		t.Fatal(err)
	}
	if err := w.Event("build", "model_turn", map[string]any{"role": "build"}); err == nil {
		t.Fatal("want malformed model_turn refused")
	}
	if err := w.Event("", "run_end", nil); err == nil {
		t.Fatal("want reserved name refused")
	}
	if err := w.Event("build", "big", map[string]any{"p": strings.Repeat("x", 4097), "q": strings.Repeat("y", 4096)}); err != nil {
		t.Fatal(err)
	}
	w.Close(Outcome{Outcome: "failed", FirstError: root + "/a\nb"})
	w.Close(Outcome{})
	if err := w.Event("build", "late", nil); err == nil {
		t.Fatal("want error after close")
	}
	lines := readLines(t, root, "r1")
	if len(lines) != 5 {
		t.Fatalf("got %d lines, want 5", len(lines))
	}
	if lines[3]["p_bytes"] != float64(4097) || lines[3]["p"] != nil || lines[3]["q"] == nil {
		t.Fatalf("got %v, want p hashed and q kept", lines[3])
	}
	end := lines[4]
	if end["first_error"] != "./a" || end["seq"] != float64(5) {
		t.Fatalf("got %v", end)
	}
	u := end["usage"].(map[string]any)["build"].(map[string]any)
	if u["input"] != float64(1000) || u["output"] != float64(10) || u["unknown_requests"] != float64(1) {
		t.Fatalf("got usage %v", u)
	}
}

func TestConcurrentSeq(t *testing.T) {
	root := t.TempDir()
	w, _ := Open(root, Options{Run: "c", Command: "init"})
	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				_ = w.Event("", "note", map[string]any{"i": i})
			}
		}()
	}
	wg.Wait()
	lines := readLines(t, root, "c")
	if len(lines) != 201 {
		t.Fatalf("got %d lines, want 201", len(lines))
	}
	for i, l := range lines {
		if l["seq"] != float64(i+1) {
			t.Fatalf("got seq %v, want %d", l["seq"], i+1)
		}
	}
}

func TestOpenValidation(t *testing.T) {
	cases := []struct {
		name    string
		opts    Options
		wantErr bool
	}{
		{name: "empty command", opts: Options{Command: ""}, wantErr: true},
		{name: "unknown command", opts: Options{Command: "deploy"}, wantErr: true},
		{name: "run dot", opts: Options{Command: "shape", Run: "."}, wantErr: true},
		{name: "run dotdot", opts: Options{Command: "shape", Run: ".."}, wantErr: true},
		{name: "run slash", opts: Options{Command: "shape", Run: "a/b"}, wantErr: true},
		{name: "run backslash", opts: Options{Command: "shape", Run: `a\b`}, wantErr: true},
		{name: "run nul", opts: Options{Command: "shape", Run: "a\x00b"}, wantErr: true},
		{name: "valid shape", opts: Options{Command: "shape", Run: "ok-1"}},
		{name: "valid refine", opts: Options{Command: "refine", Run: "ok-2"}},
		{name: "valid revise", opts: Options{Command: "revise", Run: "ok-3"}},
		{name: "valid approve", opts: Options{Command: "approve", Run: "ok-4"}},
		{name: "valid build", opts: Options{Command: "build", Run: "ok-5"}},
		{name: "valid resume", opts: Options{Command: "resume", Run: "ok-6"}},
		{name: "valid recheck", opts: Options{Command: "recheck", Run: "ok-7"}},
		{name: "valid init", opts: Options{Command: "init", Run: "ok-8"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, err := Open(t.TempDir(), tc.opts)
			if tc.wantErr {
				if err == nil || w != nil {
					t.Fatalf("got (%v, %v), want (nil, error)", w, err)
				}
				return
			}
			if err != nil || w == nil {
				t.Fatalf("got (%v, %v), want (writer, nil)", w, err)
			}
			_ = w.Close(Outcome{Outcome: "ok"})
		})
	}
}

func TestStandardEventValidation(t *testing.T) {
	cases := []struct {
		name    string
		event   string
		fields  map[string]any
		wantErr bool
	}{
		{name: "empty name", event: "", fields: map[string]any{}, wantErr: true},
		{name: "run_start reserved", event: "run_start", fields: map[string]any{}, wantErr: true},
		{name: "run_end reserved", event: "run_end", fields: map[string]any{}, wantErr: true},
		{name: "model_turn negative round", event: "model_turn", fields: map[string]any{"role": "b", "round": -1, "model": "m", "effort": "", "wall_ms": 0, "usage": map[string]any{"input": 1}}, wantErr: true},
		{name: "model_turn empty usage", event: "model_turn", fields: map[string]any{"role": "b", "round": 0, "model": "m", "effort": "", "wall_ms": 0, "usage": map[string]any{}}, wantErr: true},
		{name: "model_turn unknown usage key", event: "model_turn", fields: map[string]any{"role": "b", "round": 0, "model": "m", "effort": "", "wall_ms": 0, "usage": map[string]any{"total": 1}}, wantErr: true},
		{name: "model_turn negative usage", event: "model_turn", fields: map[string]any{"role": "b", "round": 0, "model": "m", "effort": "", "wall_ms": 0, "usage": map[string]any{"input": -1}}, wantErr: true},
		{name: "tool_use bad status", event: "tool_use", fields: map[string]any{"role": "b", "round": 0, "name": "edit", "elapsed_ms": 1, "status": "maybe"}, wantErr: true},
		{name: "check_run bad source", event: "check_run", fields: map[string]any{"name": "unit", "command": "", "wall_ms": 0, "exit": 0, "source": "cached"}, wantErr: true},
		{name: "check_run negative exit allowed", event: "check_run", fields: map[string]any{"name": "unit", "command": "", "wall_ms": 0, "exit": -1, "source": "reused"}},
		{name: "round nil gates", event: "round", fields: map[string]any{"n": 0, "wall_ms": 0, "gates": nil, "feedback": ""}, wantErr: true},
		{name: "round missing feedback", event: "round", fields: map[string]any{"n": 0, "wall_ms": 0, "gates": map[string]any{}}, wantErr: true},
		{name: "round empty map gates and nil feedback", event: "round", fields: map[string]any{"n": 0, "wall_ms": 0, "gates": map[string]any{}, "feedback": nil}},
		{name: "wait bad kind", event: "wait", fields: map[string]any{"kind": "sleep", "wall_ms": 0}, wantErr: true},
		{name: "allowance missing fraction", event: "allowance", fields: map[string]any{"name": "daily"}, wantErr: true},
		{name: "allowance nan fraction", event: "allowance", fields: map[string]any{"name": "daily", "fraction": math.NaN()}, wantErr: true},
		{name: "allowance inf fraction", event: "allowance", fields: map[string]any{"name": "daily", "fraction": math.Inf(1)}, wantErr: true},
		{name: "allowance nil fraction", event: "allowance", fields: map[string]any{"name": "daily", "fraction": nil}},
		{name: "custom event passthrough", event: "my_custom", fields: map[string]any{"v": 99, "seq": 99, "k": "v"}},
	}
	root := t.TempDir()
	w, err := Open(root, Options{Run: "val", Command: "build"})
	if err != nil {
		t.Fatal(err)
	}
	wantLines := 1
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := w.Event("s", tc.event, tc.fields)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("got nil error, want refusal for %s", tc.name)
				}
				return
			}
			if err != nil {
				t.Fatalf("got unexpected error %v", err)
			}
			wantLines++
		})
	}
	lines := readLines(t, root, "val")
	if len(lines) != wantLines {
		t.Fatalf("got %d lines, want %d", len(lines), wantLines)
	}
	custom := lines[len(lines)-1]
	if custom["v"] != float64(1) || custom["seq"] != float64(wantLines) || custom["k"] != "v" {
		t.Fatalf("got custom line %v, want protected envelope and k=v", custom)
	}
	roundLine := lines[2]
	if _, ok := roundLine["gates"].(map[string]any); !ok {
		t.Fatalf("got gates %T (%v), want empty JSON object", roundLine["gates"], roundLine["gates"])
	}
}

func TestNestedOversizedStringAndFileTraversal(t *testing.T) {
	root := t.TempDir()
	w, err := Open(root, Options{Run: "nest", Command: "shape"})
	if err != nil {
		t.Fatal(err)
	}
	body := strings.Repeat("z", 5000)
	sum := sha256.Sum256([]byte(body))
	wantHash := hex.EncodeToString(sum[:])

	if err := w.Event("shape", "nested_blob", map[string]any{
		"p":        body,
		"p_sha256": "spoofed",
		"meta":     map[string]any{"body": body, "v": 1},
	}); err != nil {
		t.Fatal(err)
	}
	badNames := []struct {
		name string
		file string
	}{
		{name: "empty", file: ""},
		{name: "dot", file: "."},
		{name: "dotdot", file: ".."},
		{name: "parent slash", file: "../escape.txt"},
		{name: "parent backslash", file: `..\escape.txt`},
		{name: "absolute", file: "/etc/passwd"},
		{name: "leading backslash", file: `\escape.txt`},
		{name: "nul byte", file: "a\x00b"},
	}
	for _, tc := range badNames {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := w.File(tc.file, []byte("x")); err == nil {
				t.Fatalf("got nil error for File(%q), want refusal", tc.file)
			}
		})
	}
	rel, err := w.File("sub/note.txt", []byte("ok"))
	if err != nil || rel != ".kogen/local/records/nest/sub/note.txt" {
		t.Fatalf("got (%q, %v), want (.kogen/local/records/nest/sub/note.txt, nil)", rel, err)
	}
	_ = w.Close(Outcome{Outcome: "ok"})

	lines := readLines(t, root, "nest")
	ev := lines[1]
	if ev["p"] != nil || ev["p_sha256"] != wantHash || ev["p_bytes"] != float64(5000) {
		t.Fatalf("got top-level %v, want real hash and bytes", ev)
	}
	meta := ev["meta"].(map[string]any)
	if meta["body"] != nil || meta["body_sha256"] != wantHash || meta["body_bytes"] != float64(5000) || meta["v"] != float64(1) {
		t.Fatalf("got nested meta %v, want hashed body and preserved v=1", meta)
	}
}

func TestCloseNormalizesTrailingSlashRootAndTruncatesRunes(t *testing.T) {
	root := t.TempDir()
	w, err := Open(root+string(filepath.Separator), Options{Run: "trail", Command: "build"})
	if err != nil {
		t.Fatal(err)
	}
	_ = w.Close(Outcome{
		Outcome:    "failed",
		FirstError: "open " + filepath.Join(root, "pkg", "a.go") + ": denied\nsecond",
	})
	lines := readLines(t, root, "trail")
	if got := lines[1]["first_error"]; got != "open ./pkg/a.go: denied" {
		t.Fatalf("got first_error %q, want %q", got, "open ./pkg/a.go: denied")
	}

	w2, err := Open(root, Options{Run: "trunc", Command: "build"})
	if err != nil {
		t.Fatal(err)
	}
	_ = w2.Close(Outcome{Outcome: "failed", FirstError: strings.Repeat("é", 300) + "\nsecond"})
	lines2 := readLines(t, root, "trunc")
	if got := len([]rune(lines2[1]["first_error"].(string))); got != 240 {
		t.Fatalf("got %d runes, want 240", got)
	}
}
