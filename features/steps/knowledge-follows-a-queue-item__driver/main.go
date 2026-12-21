//go:build ignore

package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"sync/atomic"

	"github.com/KogenAI/kogen-coordinator/knowledge"
)

type object = map[string]any

const testToken = "queue-test-credential"

func shaHex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func setQueueItem(req *knowledge.Request, item string) bool {
	v := reflect.ValueOf(req).Elem().FieldByName("QueueItem")
	if !v.IsValid() || v.Kind() != reflect.String {
		return false
	}
	v.SetString(item)
	return true
}

func initRepo(root string) error {
	if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		return fmt.Errorf("git init: %v: %s", err, out)
	}
	return os.WriteFile(filepath.Join(root, ".gitignore"), []byte("/.kogen/local/\n"), 0600)
}

func listSnapshotFiles(root, runID string) []string {
	base := filepath.Join(root, ".kogen", "local", "knowledge-snapshots", runID)
	var out []string
	_ = filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(base, p)
		if err == nil {
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	slices.Sort(out)
	return out
}

func main() {
	mode := os.Args[1]
	root := os.Args[2]
	if err := initRepo(root); err != nil {
		panic(err)
	}

	homeBytes := []byte("PNG-HOME-ORIGINAL-BYTES")
	homeChangedBytes := []byte("PNG-HOME-CHANGED-BYTES")
	markBytes := []byte("PNG-MARK-KIT-BYTES")
	identityBytes := []byte("Primary mark sits on light surfaces.")
	logoBytes := []byte("approved pin logo bytes")

	var changed atomic.Bool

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
		result := object{}

		switch op {
		case "studio_products show":
			result["product"] = object{"id": args["product_id"]}
		case "studio_queue handoff":
			if mode == "refuse-handoff" {
				_ = json.NewEncoder(w).Encode(object{
					"jsonrpc": "2.0",
					"id":      1,
					"result":  object{"isError": true, "structuredContent": object{"error": "handoff refused"}},
				})
				return
			}
			curHome := homeBytes
			if changed.Load() {
				curHome = homeChangedBytes
			}
			screens := []object{
				{
					"study_id":       "study-home",
					"key":            "home",
					"study_revision": 1,
					"direction":      "Keep navigation minimal and clear",
					"picture": object{
						"original_filename": "home.png",
						"media_type":        "image/png",
						"sha256":            shaHex(curHome),
						"read": object{
							"action":     "read",
							"product_id": "alpha",
							"id":         "pic-home",
							"revision":   1,
						},
					},
				},
			}
			if mode == "duplicate-picture" {
				screens = append(screens, object{
					"study_id":       "study-detail",
					"key":            "detail",
					"study_revision": 1,
					"direction":      "Show full record details",
					"picture": object{
						"original_filename": "home.png",
						"media_type":        "image/png",
						"sha256":            shaHex(curHome),
						"read": object{
							"action":     "read",
							"product_id": "alpha",
							"id":         "pic-detail",
							"revision":   1,
						},
					},
				})
			}
			result = object{
				"item": object{"id": "item-7", "title": "Home refresh"},
				"sources": []object{
					{
						"id":    "doc-1",
						"title": "Navigation guide",
						"body":  "Users open the dashboard from the top bar.",
					},
				},
				"screens": screens,
				"brand": []object{
					{
						"set_id": "kit",
						"files": []object{
							{
								"path":       "mark.png",
								"media_type": "image/png",
								"sha256":     shaHex(markBytes),
								"read": object{
									"action":   "revision-read",
									"set_id":   "kit",
									"path":     "mark.png",
									"revision": 1,
								},
							},
							{
								"path":       "identity.md",
								"media_type": "text/markdown",
								"sha256":     shaHex(identityBytes),
								"read": object{
									"action":   "revision-read",
									"set_id":   "kit",
									"path":     "identity.md",
									"revision": 1,
								},
							},
						},
					},
				},
				"brand_identity": object{
					"sections": []object{
						{
							"title": "Tone",
							"body":  "Direct and plain language.",
						},
					},
				},
			}
		case "studio_asset read":
			curHome := homeBytes
			if changed.Load() {
				curHome = homeChangedBytes
			}
			served := curHome
			if mode == "bad-sha256" && args["id"] == "pic-home" {
				served = []byte("CORRUPTED-HOME-BYTES")
			}
			off := int(args["offset"].(float64))
			end := len(served)
			var next any
			if off == 0 && len(served) > 8 {
				end = 8
				next = 8
			}
			chunk := served[off:end]
			result = object{
				"id":                args["id"],
				"original_filename": "home.png",
				"revision":          1,
				"sha256":            shaHex(curHome),
				"offset":            off,
				"next_offset":       next,
				"total_bytes":       len(served),
				"content_base64":    base64.StdEncoding.EncodeToString(chunk),
			}
		case "studio_brand revision-read":
			var data []byte
			var p string
			var rev int
			if args["set_id"] == "brand" {
				data = logoBytes
				p = "art/logo.png"
				rev = 5
			} else if args["path"] == "mark.png" {
				data = markBytes
				p = "mark.png"
				rev = 1
			} else {
				data = identityBytes
				p = "identity.md"
				rev = 1
			}
			off := int(args["offset"].(float64))
			end := len(data)
			var next any
			if off == 0 && len(data) > 6 {
				end = 6
				next = 6
			}
			chunk := data[off:end]
			result = object{
				"set_id":         args["set_id"],
				"path":           p,
				"revision":       rev,
				"sha256":         shaHex(data),
				"offset":         off,
				"next_offset":    next,
				"total_bytes":    len(data),
				"content_base64": base64.StdEncoding.EncodeToString(chunk),
			}
		case "studio_room show":
			result = object{
				"product_id": "shop",
				"record": object{
					"kind":              "decision",
					"id":                "brand-logo",
					"product_ids":       []string{"shop"},
					"accepted_revision": 3,
					"accepted": object{
						"revision": 3,
						"title":    "Logo",
						"body":     "Transparent logo on dark surfaces only",
						"sources":  []object{{"reference": "studio_brand/brand/5/art/logo.png"}},
					},
				},
			}
		case "studio_brand follows":
			result = object{
				"product_id": "shop",
				"follows": []object{
					{
						"set_id": "brand",
						"files": []object{
							{"path": "art/logo.png", "sha256": shaHex(logoBytes), "revision": 5},
						},
					},
				},
			}
		default:
			w.WriteHeader(400)
			return
		}
		_ = json.NewEncoder(w).Encode(object{
			"jsonrpc": "2.0",
			"id":      1,
			"result":  object{"structuredContent": object{"result": result}},
		})
	}))
	defer srv.Close()

	out := object{
		"home_bytes":     string(homeBytes),
		"mark_bytes":     string(markBytes),
		"identity_bytes": string(identityBytes),
		"logo_sha256":    shaHex(logoBytes),
	}

	if mode == "pin-only" {
		pin := knowledge.Pin{ID: "brand-logo", Revision: 3}
		req := knowledge.Request{
			Root:      root,
			RunID:     "r1",
			Task:      "logo for header",
			Workspace: "ws",
			Product:   "shop",
			Server:    srv.URL,
			Token:     testToken,
			Decisions: []knowledge.Pin{pin},
			Assets: []knowledge.Asset{
				{SetID: "brand", Path: "art/logo.png", Revision: 5, SHA256: shaHex(logoBytes), Approval: pin},
			},
		}
		snap, err := knowledge.Prepare(context.Background(), req)
		out["has_queue_item_field"] = true
		out["digest"] = snap.Digest
		if err != nil {
			out["err"] = err.Error()
		} else {
			out["err"] = ""
		}
		out["files"] = listSnapshotFiles(root, "r1")
		_ = json.NewEncoder(os.Stdout).Encode(out)
		return
	}

	req := knowledge.Request{
		Root:      root,
		RunID:     "r1",
		Task:      "refresh home screen",
		Workspace: "ws",
		Product:   "alpha",
		Server:    srv.URL,
		Token:     testToken,
	}
	if mode == "missing-studio" {
		req.Workspace = ""
		req.Product = ""
		req.Server = ""
		req.Token = ""
	}
	if !setQueueItem(&req, "item-7") {
		out["has_queue_item_field"] = false
		out["err"] = "knowledge.Request has no QueueItem field"
		_ = json.NewEncoder(os.Stdout).Encode(out)
		return
	}
	out["has_queue_item_field"] = true

	snap, err := knowledge.Prepare(context.Background(), req)
	out["digest"] = snap.Digest
	if err != nil {
		out["err"] = err.Error()
	} else {
		out["err"] = ""
	}
	out["files"] = listSnapshotFiles(root, "r1")

	if mode == "resume-changed" && err == nil {
		changed.Store(true)
		req.Resume = true
		req.ExpectedDigest = snap.Digest
		_, rerr := knowledge.Prepare(context.Background(), req)
		if rerr != nil {
			out["resume_err"] = rerr.Error()
		} else {
			out["resume_err"] = ""
		}
	}

	_ = json.NewEncoder(os.Stdout).Encode(out)
}
