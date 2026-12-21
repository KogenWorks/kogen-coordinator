//go:build ignore

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/KogenAI/kogen-coordinator/record"
)

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func writeOut(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	fmt.Println(string(b))
}

func main() {
	mode := os.Args[1]
	root := os.Args[2]

	switch mode {
	case "open":
		_, err := record.Open(root, record.Options{
			Command: "shape",
			Intent:  "demo-feature",
		})
		writeOut(map[string]any{"open_err": errText(err)})

	case "usage":
		w, err := record.Open(root, record.Options{
			Command: "build",
			Intent:  "demo-feature",
		})
		out := map[string]any{"open_err": errText(err)}
		if w != nil {
			_ = w.Event("build", "model_turn", map[string]any{
				"role":    "build",
				"round":   1,
				"model":   "test-model",
				"effort":  "medium",
				"wall_ms": 100,
				"usage": map[string]any{
					"input":     1000,
					"cached":    0,
					"write":     0,
					"output":    50,
					"reasoning": 0,
				},
			})
			_ = w.Event("build", "model_turn", map[string]any{
				"role":    "build",
				"round":   2,
				"model":   "test-model",
				"effort":  "medium",
				"wall_ms": 110,
				"usage": map[string]any{
					"input":     nil,
					"cached":    0,
					"write":     0,
					"output":    70,
					"reasoning": 0,
				},
			})
			_ = w.Event("build", "tool_use", map[string]any{
				"role":       "build",
				"round":      1,
				"name":       "edit",
				"elapsed_ms": 20,
				"status":     "ok",
			})
			_ = w.Event("build", "tool_use", map[string]any{
				"role":       "build",
				"round":      2,
				"name":       "edit",
				"elapsed_ms": 25,
				"status":     "failed",
			})
			_ = w.Event("verify", "check_run", map[string]any{
				"name":    "unit",
				"command": "echo ok",
				"wall_ms": 30,
				"exit":    1,
				"source":  "run",
			})
			_ = w.Event("verify", "check_run", map[string]any{
				"name":    "unit",
				"command": "echo ok",
				"wall_ms": 20,
				"exit":    0,
				"source":  "run",
			})
			_ = w.Event("build", "round", map[string]any{
				"n":        1,
				"wall_ms":  250,
				"gates":    []string{"unit"},
				"feedback": "",
			})
			_ = w.Event("build", "wait", map[string]any{
				"kind":    "lock",
				"wall_ms": 15,
			})
			_ = w.Event("build", "allowance", map[string]any{
				"name":     "daily",
				"fraction": 0.5,
			})
			out["close_err"] = errText(w.Close(record.Outcome{Outcome: "ok"}))
		}
		writeOut(out)

	case "concurrent":
		w, err := record.Open(root, record.Options{
			Command: "build",
			Intent:  "demo-feature",
		})
		out := map[string]any{"open_err": errText(err)}
		if w != nil {
			var wg sync.WaitGroup
			for g := 0; g < 2; g++ {
				wg.Add(1)
				go func(worker int) {
					defer wg.Done()
					for i := 0; i < 100; i++ {
						_ = w.Event("build", "note", map[string]any{
							"worker": worker,
							"index":  i,
						})
					}
				}(g)
			}
			wg.Wait()
			out["close_err"] = errText(w.Close(record.Outcome{Outcome: "ok"}))
		}
		writeOut(out)

	case "malformed":
		w, err := record.Open(root, record.Options{
			Command: "build",
			Intent:  "demo-feature",
		})
		out := map[string]any{"open_err": errText(err)}
		if w != nil {
			mtErr := w.Event("build", "model_turn", map[string]any{
				"role":    "build",
				"round":   1,
				"model":   "test-model",
				"effort":  "medium",
				"wall_ms": 50,
			})
			tuErr := w.Event("build", "tool_use", map[string]any{
				"role":       "build",
				"round":      1,
				"name":       "edit",
				"elapsed_ms": 10,
				"status":     "maybe",
			})
			out["model_turn_err"] = errText(mtErr)
			out["tool_use_err"] = errText(tuErr)
		}
		writeOut(out)

	case "large":
		w, err := record.Open(root, record.Options{
			Command: "shape",
			Intent:  "demo-feature",
		})
		out := map[string]any{"open_err": errText(err)}
		if w != nil {
			evErr := w.Event("shape", "custom_blob", map[string]any{
				"payload": strings.Repeat("x", 5000),
			})
			rel, fileErr := w.File("note.txt", []byte("sidecar text"))
			out["event_err"] = errText(evErr)
			out["file_path"] = rel
			out["file_err"] = errText(fileErr)
			_ = w.Close(record.Outcome{Outcome: "ok"})
		}
		writeOut(out)

	case "close":
		w, err := record.Open(root, record.Options{
			Command: "build",
			Intent:  "demo-feature",
		})
		out := map[string]any{"open_err": errText(err)}
		if w != nil {
			threeLines := "open " + root + "/pkg/file.go: permission denied\nsecond line detail\nthird line detail"
			c1 := w.Close(record.Outcome{
				Outcome:     "failed",
				ErrorClass:  "build/io",
				FailedStage: "build",
				FirstError:  threeLines,
			})
			c2 := w.Close(record.Outcome{Outcome: "ok"})
			pe := w.Event("build", "after_close", map[string]any{"ok": true})
			out["close1_err"] = errText(c1)
			out["close2_err"] = errText(c2)
			out["post_event_err"] = errText(pe)
		}
		writeOut(out)

	case "write_error":
		w, err := record.Open(root, record.Options{
			Command: "build",
			Intent:  "demo-feature",
		})
		out := map[string]any{
			"open_err":   errText(err),
			"writer_nil": w == nil,
		}
		if w != nil {
			evErr := w.Event("build", "note", map[string]any{"ok": true})
			clErr := w.Close(record.Outcome{Outcome: "ok"})
			out["event_err"] = errText(evErr)
			out["close_err"] = errText(clErr)
			out["writer_err"] = errText(w.Err())
		}
		writeOut(out)

	default:
		panic("unknown mode: " + mode)
	}
}
