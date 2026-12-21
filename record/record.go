// Package record is the single writer of Kogen's run record: one NDJSON file per run under
// .kogen/local/records, with a fixed line envelope, validated standard events, hashed oversized
// strings, sidecar files and a folded run_end summary.
package record

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// maxString is the largest string value stored inline in an event.
const maxString = 4096

// LineupEntry is one model role of the lineup.
type LineupEntry struct {
	Tool        string `json:"tool"`
	ToolVersion string `json:"tool_version"`
	Model       string `json:"model"`
	Effort      string `json:"effort"`
}

// Options describe the run.
type Options struct {
	Run          string
	Command      string
	Intent       string
	Parent       string
	Root         string
	KogenVersion string
	Lineup       map[string]LineupEntry
	HEAD         string
}

// Outcome is the end of a run.
type Outcome struct {
	Outcome     string
	ErrorClass  string
	FailedStage string
	FirstError  string
}

type toolTotal struct {
	Count     int   `json:"count"`
	Refused   int   `json:"refused"`
	Failed    int   `json:"failed"`
	ElapsedMS int64 `json:"elapsed_ms"`
}

type usageTotal struct {
	Input           int64 `json:"input"`
	Cached          int64 `json:"cached"`
	Write           int64 `json:"write"`
	Output          int64 `json:"output"`
	Reasoning       int64 `json:"reasoning"`
	UnknownRequests int64 `json:"unknown_requests"`
}

type checkTotal struct {
	Command string `json:"command"`
	WallMS  int64  `json:"wall_ms"`
	Exit    int64  `json:"exit"`
	Source  string `json:"source"`
}

type waitTotal struct {
	Count  int   `json:"count"`
	WallMS int64 `json:"wall_ms"`
}

// Writer appends lines to one run record.
type Writer struct {
	mu     sync.Mutex
	root   string
	run    string
	dir    string
	file   *os.File
	seq    int
	closed bool
	start  time.Time
	err    error

	usage  map[string]*usageTotal
	tools  map[string]map[string]*toolTotal
	checks map[string]checkTotal
	rounds int
	waits  map[string]*waitTotal
}

var commands = map[string]bool{
	"shape": true, "refine": true, "revise": true, "approve": true,
	"build": true, "resume": true, "recheck": true, "init": true,
}

// Open creates the record file and writes the run_start line. An I/O error never fails the run:
// the returned Writer stays usable and Err reports the first error.
func Open(root string, options Options) (*Writer, error) {
	if !commands[options.Command] {
		return nil, fmt.Errorf("record: invalid command %q", options.Command)
	}
	run := options.Run
	if run != "" {
		if run == "." || run == ".." || strings.ContainsAny(run, `/\`) || strings.ContainsRune(run, 0) {
			return nil, fmt.Errorf("record: invalid run id %q", run)
		}
	} else {
		var b [4]byte
		if _, err := rand.Read(b[:]); err != nil {
			return nil, err
		}
		run = hex.EncodeToString(b[:])
	}
	w := &Writer{
		root:   root,
		run:    run,
		dir:    filepath.Join(root, ".kogen", "local", "records"),
		start:  time.Now(),
		usage:  map[string]*usageTotal{},
		tools:  map[string]map[string]*toolTotal{},
		checks: map[string]checkTotal{},
		waits:  map[string]*waitTotal{},
	}
	if err := os.MkdirAll(w.dir, 0o700); err != nil {
		w.fail(err)
	} else if f, err := os.OpenFile(filepath.Join(w.dir, run+".ndjson"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err != nil {
		w.fail(err)
	} else {
		w.file = f
	}
	lineup := options.Lineup
	if lineup == nil {
		lineup = map[string]LineupEntry{}
	}
	w.mu.Lock()
	w.append("", "run_start", map[string]any{
		"command":       options.Command,
		"intent":        options.Intent,
		"parent":        options.Parent,
		"root":          options.Root,
		"kogen_version": options.KogenVersion,
		"lineup":        lineup,
		"head":          options.HEAD,
		"os":            runtime.GOOS,
		"arch":          runtime.GOARCH,
	})
	w.mu.Unlock()
	return w, nil
}

// Err reports the first write error, if any.
func (w *Writer) Err() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.err
}

func (w *Writer) fail(err error) {
	if w.err == nil {
		w.err = err
	}
}

var envelope = map[string]bool{"v": true, "run": true, "seq": true, "at": true, "stage": true, "event": true}

// append writes one line; the caller holds w.mu.
func (w *Writer) append(stage, name string, fields map[string]any) {
	w.seq++
	var buf bytes.Buffer
	put := func(key string, val any) {
		b, err := json.Marshal(val)
		if err != nil {
			w.fail(err)
			b = []byte("null")
		}
		k, _ := json.Marshal(key)
		buf.Write(k)
		buf.WriteByte(':')
		buf.Write(b)
	}
	buf.WriteByte('{')
	put("v", 1)
	buf.WriteByte(',')
	put("run", w.run)
	buf.WriteByte(',')
	put("seq", w.seq)
	buf.WriteByte(',')
	put("at", time.Now().UTC().Format("2006-01-02T15:04:05.000000Z"))
	buf.WriteByte(',')
	put("stage", stage)
	buf.WriteByte(',')
	put("event", name)

	sanitized := sanitizeMap(fields, envelope)
	keys := make([]string, 0, len(sanitized))
	for k := range sanitized {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		buf.WriteByte(',')
		put(k, sanitized[k])
	}
	buf.WriteString("}\n")
	if w.file == nil {
		return
	}
	if _, err := w.file.Write(buf.Bytes()); err != nil {
		w.fail(err)
	}
}

func sanitizeMap(m map[string]any, skip map[string]bool) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	var hashed map[string]any
	for k, v := range m {
		if skip[k] {
			continue
		}
		switch tv := v.(type) {
		case string:
			if len(tv) > maxString {
				sum := sha256.Sum256([]byte(tv))
				if hashed == nil {
					hashed = map[string]any{}
				}
				hashed[k+"_sha256"] = hex.EncodeToString(sum[:])
				hashed[k+"_bytes"] = len(tv)
			} else {
				out[k] = tv
			}
		case map[string]any:
			out[k] = sanitizeMap(tv, nil)
		default:
			out[k] = v
		}
	}
	for k, v := range hashed {
		out[k] = v
	}
	return out
}

// Event appends one event line. Malformed standard events and reserved names are refused.
func (w *Writer) Event(stage, name string, fields map[string]any) error {
	if name == "" || name == "run_start" || name == "run_end" {
		return fmt.Errorf("record: event name %q is not allowed", name)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return errors.New("record: writer is closed")
	}
	fold, err := validate(name, fields)
	if err != nil {
		return err
	}
	fold(w)
	w.append(stage, name, fields)
	return nil
}

func asInt(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int8:
		return int64(n), true
	case int16:
		return int64(n), true
	case int32:
		return int64(n), true
	case int64:
		return n, true
	case uint:
		return int64(n), n <= math.MaxInt64
	case uint8:
		return int64(n), true
	case uint16:
		return int64(n), true
	case uint32:
		return int64(n), true
	case uint64:
		return int64(n), n <= math.MaxInt64
	case float64:
		return int64(n), n == math.Trunc(n) && math.Abs(n) < 1<<62
	case float32:
		f := float64(n)
		return int64(f), f == math.Trunc(f) && math.Abs(f) < 1<<62
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	}
	return 0, false
}

func nonNeg(f map[string]any, key string) (int64, error) {
	n, ok := asInt(f[key])
	if !ok || n < 0 {
		return 0, fmt.Errorf("record: %s must be an integer >= 0", key)
	}
	return n, nil
}

func nonEmpty(f map[string]any, key string) (string, error) {
	s, ok := f[key].(string)
	if !ok || s == "" {
		return "", fmt.Errorf("record: %s must be a non-empty string", key)
	}
	return s, nil
}

func oneOf(f map[string]any, key string, set ...string) (string, error) {
	s, ok := f[key].(string)
	if ok {
		for _, c := range set {
			if s == c {
				return s, nil
			}
		}
	}
	return "", fmt.Errorf("record: %s must be one of %v", key, set)
}

var usageKeys = []string{"input", "cached", "write", "output", "reasoning"}

func validate(name string, f map[string]any) (func(*Writer), error) {
	noop := func(*Writer) {}
	switch name {
	case "model_turn":
		role, err := nonEmpty(f, "role")
		if err != nil {
			return nil, err
		}
		if _, err := nonNeg(f, "round"); err != nil {
			return nil, err
		}
		if _, err := nonEmpty(f, "model"); err != nil {
			return nil, err
		}
		if _, ok := f["effort"].(string); !ok {
			return nil, errors.New("record: effort must be a string")
		}
		if _, err := nonNeg(f, "wall_ms"); err != nil {
			return nil, err
		}
		um, ok := f["usage"].(map[string]any)
		if !ok || len(um) == 0 {
			return nil, errors.New("record: usage must be a non-empty map")
		}
		vals := map[string]int64{}
		unknown := false
		for k, v := range um {
			valid := false
			for _, uk := range usageKeys {
				if k == uk {
					valid = true
				}
			}
			if !valid {
				return nil, fmt.Errorf("record: unknown usage key %q", k)
			}
			if v == nil {
				unknown = true
				continue
			}
			n, ok := asInt(v)
			if !ok || n < 0 {
				return nil, fmt.Errorf("record: usage %s must be an integer >= 0 or nil", k)
			}
			vals[k] = n
		}
		return func(w *Writer) {
			t := w.usage[role]
			if t == nil {
				t = &usageTotal{}
				w.usage[role] = t
			}
			t.Input += vals["input"]
			t.Cached += vals["cached"]
			t.Write += vals["write"]
			t.Output += vals["output"]
			t.Reasoning += vals["reasoning"]
			if unknown {
				t.UnknownRequests++
			}
		}, nil
	case "tool_use":
		role, err := nonEmpty(f, "role")
		if err != nil {
			return nil, err
		}
		if _, err := nonNeg(f, "round"); err != nil {
			return nil, err
		}
		tool, err := nonEmpty(f, "name")
		if err != nil {
			return nil, err
		}
		el, err := nonNeg(f, "elapsed_ms")
		if err != nil {
			return nil, err
		}
		status, err := oneOf(f, "status", "ok", "refused", "failed")
		if err != nil {
			return nil, err
		}
		return func(w *Writer) {
			m := w.tools[role]
			if m == nil {
				m = map[string]*toolTotal{}
				w.tools[role] = m
			}
			t := m[tool]
			if t == nil {
				t = &toolTotal{}
				m[tool] = t
			}
			t.Count++
			t.ElapsedMS += el
			switch status {
			case "refused":
				t.Refused++
			case "failed":
				t.Failed++
			}
		}, nil
	case "check_run":
		cname, err := nonEmpty(f, "name")
		if err != nil {
			return nil, err
		}
		cmd, ok := f["command"].(string)
		if !ok {
			return nil, errors.New("record: command must be a string")
		}
		wall, err := nonNeg(f, "wall_ms")
		if err != nil {
			return nil, err
		}
		exit, ok := asInt(f["exit"])
		if !ok {
			return nil, errors.New("record: exit must be an integer")
		}
		src, err := oneOf(f, "source", "run", "reused", "skipped")
		if err != nil {
			return nil, err
		}
		return func(w *Writer) {
			w.checks[cname] = checkTotal{Command: cmd, WallMS: wall, Exit: exit, Source: src}
		}, nil
	case "round":
		if _, err := nonNeg(f, "n"); err != nil {
			return nil, err
		}
		if _, err := nonNeg(f, "wall_ms"); err != nil {
			return nil, err
		}
		if g, ok := f["gates"]; !ok || g == nil {
			return nil, errors.New("record: gates is required")
		}
		if _, ok := f["feedback"]; !ok {
			return nil, errors.New("record: feedback is required")
		}
		return func(w *Writer) { w.rounds++ }, nil
	case "wait":
		kind, err := oneOf(f, "kind", "lock", "limit", "backoff", "person", "parked")
		if err != nil {
			return nil, err
		}
		wall, err := nonNeg(f, "wall_ms")
		if err != nil {
			return nil, err
		}
		return func(w *Writer) {
			t := w.waits[kind]
			if t == nil {
				t = &waitTotal{}
				w.waits[kind] = t
			}
			t.Count++
			t.WallMS += wall
		}, nil
	case "allowance":
		if _, err := nonEmpty(f, "name"); err != nil {
			return nil, err
		}
		v, ok := f["fraction"]
		if !ok {
			return nil, errors.New("record: fraction is required")
		}
		if v != nil {
			var x float64
			switch n := v.(type) {
			case float64:
				x = n
			case float32:
				x = float64(n)
			default:
				i, isInt := asInt(v)
				if !isInt {
					return nil, errors.New("record: fraction must be a number or nil")
				}
				x = float64(i)
			}
			if math.IsNaN(x) || math.IsInf(x, 0) {
				return nil, errors.New("record: fraction must be finite")
			}
		}
		return noop, nil
	}
	return noop, nil
}

// File writes data to <name> in the run's sidecar directory and returns its checkout-relative path.
func (w *Writer) File(name string, data []byte) (string, error) {
	if name == "" || strings.ContainsRune(name, 0) || filepath.IsAbs(name) || strings.HasPrefix(name, "/") || strings.HasPrefix(name, `\`) {
		return "", fmt.Errorf("record: invalid file name %q", name)
	}
	clean := path.Clean(strings.ReplaceAll(name, `\`, "/"))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("record: invalid file name %q", name)
	}
	dir := filepath.Join(w.dir, w.run)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	target := filepath.Join(dir, filepath.FromSlash(clean))
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(target, data, 0o600); err != nil {
		return "", err
	}
	return ".kogen/local/records/" + w.run + "/" + clean, nil
}

// Close appends the run_end line and stops further lines. A second Close does nothing.
func (w *Writer) Close(outcome Outcome) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil
	}
	w.closed = true
	first := outcome.FirstError
	if i := strings.IndexAny(first, "\r\n"); i >= 0 {
		first = first[:i]
	}
	cleanRoot := filepath.Clean(w.root)
	if w.root != "" && cleanRoot != "." {
		first = strings.ReplaceAll(first, cleanRoot, ".")
	}
	if w.root != "" && w.root != cleanRoot && w.root != "." {
		first = strings.ReplaceAll(first, w.root, ".")
	}
	if r := []rune(first); len(r) > 240 {
		first = string(r[:240])
	}
	w.append("", "run_end", map[string]any{
		"outcome":      outcome.Outcome,
		"error_class":  outcome.ErrorClass,
		"failed_stage": outcome.FailedStage,
		"first_error":  first,
		"wall_ms":      time.Since(w.start).Milliseconds(),
		"usage":        w.usage,
		"tool_calls":   w.tools,
		"checks":       w.checks,
		"rounds":       w.rounds,
		"waits":        w.waits,
	})
	if w.file != nil {
		if err := w.file.Close(); err != nil {
			w.fail(err)
		}
		w.file = nil
	}
	return nil
}
