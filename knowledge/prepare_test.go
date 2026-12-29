package knowledge

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

type object = map[string]any

const token = "test-service-credential"

var logo = []byte("approved logo bytes")
var approval = Pin{"brand-logo", 3}

func setup(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if out, e := exec.Command("git", "init", "-q", root).CombinedOutput(); e != nil {
		t.Fatalf("%v %s", e, out)
	}
	if e := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("/.kogen/local/\n"), 0600); e != nil {
		t.Fatal(e)
	}
	return root
}

func fake(t *testing.T, fault string) Request {
	t.Helper()
	root := setup(t)
	a := Asset{SetID: "brand", Path: "art/logo.png", Revision: 5, SHA256: digest(logo), Approval: approval}
	if strings.HasPrefix(fault, "identity") {
		a.Identity = &Pin{"identity-guide", 2}
	}
	if a.Identity != nil || fault == "library" || fault == "unselected" || fault == "rights" {
		a.SetID = ""
		a.AssetID = "library-logo"
		a.Path = "logo.png"
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var call struct {
			ID     int
			Method string
			Params struct {
				Name      string
				Arguments object
			}
		}
		if json.NewDecoder(r.Body).Decode(&call) != nil || r.URL.Path != "/mcp" || r.Method != "POST" || r.Header.Get("Authorization") != "Bearer "+token || call.ID != 1 || call.Method != "tools/call" {
			t.Error("invalid call")
			w.WriteHeader(400)
			return
		}
		args := call.Params.Arguments
		if args["workspace_id"] != "ws" {
			t.Error("wrong workspace")
		}
		if args["action"] != "revision-read" && args["product_id"] != "shop" {
			t.Error("wrong product")
		}
		if fault == "unauthorized" {
			w.WriteHeader(401)
			fmt.Fprintln(w, token)
			return
		}
		result := object{}
		switch call.Params.Name + " " + fmt.Sprint(args["action"]) {
		case "studio_products show":
			result["product"] = object{"id": "shop"}
		case "studio_room show":
			src := object{"reference": "studio_brand/brand/5/art/logo.png"}
			if a.AssetID != "" {
				src = object{"attachment": object{"asset_id": "library-logo", "revision": 5}}
			}
			if a.Identity != nil {
				src = object{"reference": "http://" + r.Host + "/workspaces/ws/projects/shop/documents/identity-guide?revision=2"}
				if fault == "identity-wrong-ref" {
					src["reference"] = "unrelated"
				}
			}
			if fault == "unapproved" {
				src = object{"reference": "design notes"}
			}
			d := object{"revision": 3, "body": "Transparent logo on dark surfaces only", "title": "Logo", "sources": []object{src}}
			if a.Identity != nil {
				d["sources"] = []object{src, {"reference": "https://www.figma.com/design/abc/project?node-id=1-2"}}
			}
			item := object{"kind": "decision", "id": "brand-logo", "product_ids": []string{"shop"}, "accepted_revision": 3, "accepted": d, "latest": object{"revision": 4, "body": "draft must not be used"}}
			if fault == "retired" {
				item["retirement"] = object{}
			}
			if fault == "scope" {
				item["product_ids"] = []string{"other"}
			}
			if fault == "stale" {
				item["accepted_revision"] = 4
			}
			if fault == "proposed" {
				item["accepted"] = nil
			}
			if fault == "secret" {
				d["body"] = token
			}
			result = object{"product_id": "shop", "record": item}
		case "studio_brand follows":
			revision := 5
			if fault == "changed" {
				revision++
			}
			file := object{"path": a.Path, "sha256": a.SHA256, "revision": revision}
			result = object{"product_id": "shop", "follows": []object{{"set_id": "brand", "files": []object{file}}}}
		case "studio_document show":
			if args["id"] != "identity-guide" || args["revision"] != float64(2) || args["product_id"] != "shop" {
				t.Error("wrong identity request")
			}
			doc := object{"workspace_id": "ws", "product_id": "shop", "id": "identity-guide", "visibility": "project", "latest_revision": 2}
			rev := object{"revision": 2, "status": "recorded", "body": "- [Logo](http://" + r.Host + "/workspaces/ws/projects/shop/assets/library-logo?revision=5)"}
			switch fault {
			case "identity-other-product":
				doc["product_id"] = "other"
			case "identity-stale":
				doc["latest_revision"] = 3
			case "identity-draft":
				rev["status"] = "draft"
			case "identity-retired":
				doc["retirement"] = object{}
			case "identity-wrong-asset":
				rev["body"] = "[Logo](http://" + r.Host + "/workspaces/ws/projects/shop/assets/library-logo?revision=51)"
			}
			result = object{"document": doc, "revision": rev}
		case "studio_asset show":
			selected, rights := "selected", "owned by product"
			if fault == "unselected" {
				selected = "unselected"
			}
			if fault == "rights" {
				rights = ""
			}
			latest := object{"revision": 5, "original_filename": a.Path, "sha256": a.SHA256, "rights_notice": rights, "status": object{"selection": selected, "proposal": "not_proposed", "scope": "dark header"}}
			if fault == "identity-old-asset" {
				latest["revision"] = 6
			}
			if fault == "identity-proposal" {
				latest["status"].(object)["proposal"] = "exploratory"
			}
			if a.Identity != nil && fault != "identity-other-source" {
				latest["sources"] = []object{{"reference": "https://www.figma.com/design/abc/project?node-id=1-2"}}
			}
			result = object{"asset": object{"id": "library-logo", "workspace_id": "ws", "visibility": "project", "product_ids": []string{"shop"}, "latest": latest}}
		case "studio_brand revision-read", "studio_asset read":
			off := int(args["offset"].(float64))
			if off != 0 && off != 5 {
				t.Error("wrong offset")
				w.WriteHeader(400)
				return
			}
			var next any
			end := len(logo)
			if off == 0 {
				end = 5
				next = 5
			}
			if fault == "gap" {
				next = 1
			}
			data := logo[off:end]
			if fault == "corrupt" {
				data = []byte("bad!!")
			}
			result = object{"revision": 5, "sha256": a.SHA256, "offset": off, "next_offset": next, "total_bytes": len(logo), "content_base64": base64.StdEncoding.EncodeToString(data)}
			if a.SetID != "" {
				result["set_id"] = a.SetID
				result["path"] = a.Path
			} else {
				result["id"] = a.AssetID
				result["original_filename"] = a.Path
			}
		default:
			t.Errorf("bad operation: %v", call)
			w.WriteHeader(400)
			return
		}
		json.NewEncoder(w).Encode(object{"jsonrpc": "2.0", "id": 1, "result": object{"structuredContent": object{"result": result}}})
	}))
	t.Cleanup(s.Close)
	return Request{Root: root, RunID: "r1", Task: "logo for header", Workspace: "ws", Product: "shop", Server: s.URL, Token: token, Decisions: []Pin{approval}, Assets: []Asset{a}}
}

func file(t *testing.T, path string) string {
	t.Helper()
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}

func TestApprovedSnapshot(t *testing.T) {
	for _, mode := range []string{"brand", "library", "identity"} {
		t.Run(mode, func(t *testing.T) {
			r := fake(t, mode)
			snap, e := Prepare(t.Context(), r)
			if e != nil || len(snap.Digest) != 64 {
				t.Fatalf("snapshot=%v error=%v", snap, e)
			}
			local := filepath.Join(r.Root, ".kogen/local")
			path := ".kogen/local/knowledge-snapshots/r1/assets/" + digest(logo) + "/logo.png"
			if file(t, filepath.Join(r.Root, path)) != string(logo) {
				t.Fatal("wrong logo")
			}
			for _, name := range []string{"shape.md", "build.md", "review.md"} {
				body := file(t, filepath.Join(local, "knowledge", name))
				if !strings.Contains(body, path) || !strings.Contains(body, "Transparent logo") || strings.Contains(body, "draft") || strings.Contains(body, token) {
					t.Fatal(body)
				}
				if mode == "library" && !strings.Contains(body, "owned by product") {
					t.Fatal("missing rights")
				}
			}
			if text := file(t, filepath.Join(local, "knowledge/manifest.json")); digest([]byte(text)) != snap.Digest || strings.Contains(text, token) {
				t.Fatal("wrong manifest")
			}
			if _, e := Prepare(t.Context(), r); e == nil {
				t.Fatal("reused run ID")
			}
			r.Resume = true
			r.ExpectedDigest = snap.Digest
			if got, e := Prepare(t.Context(), r); e != nil || got != snap {
				t.Fatalf("resume: %v %v", got, e)
			}
			r.Task += " swapped"
			if _, e := Prepare(t.Context(), r); e == nil {
				t.Fatal("accepted changed request")
			}
			r.Task = "logo for header"
			if e := os.Remove(filepath.Join(local, "knowledge/build.md")); e != nil {
				t.Fatal(e)
			}
			if _, e := Prepare(t.Context(), r); e == nil {
				t.Fatal("missing phase")
			}
		})
	}
}

func TestRefusals(t *testing.T) {
	for _, fault := range []string{"identity-old-asset", "identity-proposal", "identity-wrong-ref", "identity-other-product", "identity-stale", "identity-draft", "identity-retired", "identity-wrong-asset", "identity-other-source", "unauthorized", "unapproved", "unselected", "rights", "scope", "stale", "retired", "proposed", "gap", "changed", "corrupt", "secret", "bad-path", "bad-id", "ignored", "tracked", "symlink", "digest"} {
		t.Run(fault, func(t *testing.T) {
			r := fake(t, fault)
			local := filepath.Join(r.Root, ".kogen/local")
			switch fault {
			case "bad-path":
				r.Assets[0].Path = "../logo"
			case "bad-id":
				r.RunID = ".."
			case "ignored":
				if e := os.Remove(filepath.Join(r.Root, ".gitignore")); e != nil {
					t.Fatal(e)
				}
			case "tracked":
				if e := os.MkdirAll(local, 0700); e != nil {
					t.Fatal(e)
				}
				if e := os.WriteFile(filepath.Join(local, "secret"), nil, 0600); e != nil {
					t.Fatal(e)
				}
				if e := exec.Command("git", "-C", r.Root, "add", "-f", ".kogen/local/secret").Run(); e != nil {
					t.Fatal(e)
				}
			case "symlink":
				if e := os.Mkdir(filepath.Dir(local), 0700); e != nil {
					t.Fatal(e)
				}
				if e := os.Symlink(t.TempDir(), local); e != nil {
					t.Fatal(e)
				}
			case "digest":
				r.ExpectedDigest = "mismatch"
			}
			if _, e := Prepare(t.Context(), r); e == nil || strings.Contains(e.Error(), token) {
				t.Fatalf("expected redacted refusal: %v", e)
			}
			if _, e := os.Lstat(filepath.Join(local, "knowledge")); !os.IsNotExist(e) {
				t.Fatal("published partial knowledge")
			}
		})
	}
}

func TestStandalone(t *testing.T) {
	root := setup(t)
	if got, e := Prepare(context.Background(), Request{Root: root}); got.Digest != "" || e != nil {
		t.Fatal(got, e)
	}
	if _, e := os.Stat(filepath.Join(root, ".kogen")); !os.IsNotExist(e) {
		t.Fatal("modified standalone checkout")
	}
	bin := filepath.Join(t.TempDir(), "canon")
	if e := os.WriteFile(bin, []byte(`#!/bin/sh
test -z "$STUDIO_TOKEN" || exit 2
if [ "$1" = check ]; then echo 'warning app.go:2 bad check'; echo 'warning: 1'; exit 1; fi
test "$(cat "$6")" = 'cache fixes' || exit 2
case "$4" in
build) echo 'Rule text'; echo 'Recipe react: use cache' ;;
review) echo 'Breach: dispose' ;;
*) exit 2 ;;
esac`), 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("STUDIO_TOKEN", token)
	r := Request{Root: root, RunID: "c1", Task: "cache fixes", Canon: bin}
	snap, e := Prepare(t.Context(), r)
	if e != nil {
		t.Fatal(e)
	}
	for _, p := range []string{"shape", "build", "review"} {
		data := file(t, filepath.Join(root, ".kogen/local/knowledge", p+".md"))
		if strings.Contains(data, "app.go:2") || (p != "shape" && !strings.Contains(data, "warning: 1")) {
			t.Fatal("wrong check summary", data)
		}
		if strings.Contains(data, "Recipe") != (p == "build") || strings.Contains(data, "Breach") != (p == "review") || strings.Contains(data, "baseline") != (p != "shape") {
			t.Fatal(p, data)
		}
	}
	if e = os.Remove(bin); e != nil {
		t.Fatal(e)
	}
	r.Resume = true
	r.ExpectedDigest = snap.Digest
	if _, e = Prepare(t.Context(), r); e != nil {
		t.Fatal(e)
	}
	baseline := filepath.Join(root, ".kogen/local/knowledge/canon-baseline.txt")
	if !strings.Contains(file(t, baseline), "app.go:2") {
		t.Fatal("baseline missing detail")
	}
	if e := os.Remove(baseline); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(baseline, []byte("warning: 0"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = Prepare(t.Context(), r); e == nil {
		t.Fatal("tampered baseline accepted")
	}
}

func TestBaselineSummary(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"", "No applicable checks ran."},
		{"check-a: 0\ncheck-b: 0\n", "Checks run: 2. Findings: 0.\ncheck-a: 0\ncheck-b: 0"},
		{"check-a src.go:9 warning\ncheck-a: 1\ncheck-b: 0\n", "Checks run: 2. Findings: 1.\ncheck-a: 1\ncheck-b: 0"},
		{"check-a src.go:9 warning\ncheck-a: 0\n", "Counts unavailable"},
	} {
		in := []byte(tc.in)
		got := baselineSummary(in)
		if !strings.Contains(got, tc.want) || !strings.Contains(got, ".kogen/local/knowledge/canon-baseline.txt") || !strings.Contains(got, digest(in)) || strings.Contains(got, "src.go") {
			t.Fatal(got)
		}
	}
}

func TestKnowledgeNeverCreatesBuildRecords(t *testing.T) {
	r := fake(t, "")
	local := filepath.Join(r.Root, ".kogen", "local")
	snap, err := Prepare(t.Context(), r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(local, "runs")); !os.IsNotExist(err) {
		t.Fatalf("knowledge created a native Build record directory: %v", err)
	}
	r.Resume = true
	r.ExpectedDigest = snap.Digest
	if _, err := Prepare(t.Context(), r); err != nil {
		t.Fatal(err)
	}
}

func TestRejectLinkedSnapshotParent(t *testing.T) {
	r := fake(t, "")
	local := filepath.Join(r.Root, ".kogen", "local")
	if err := os.MkdirAll(local, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(local, "knowledge-snapshots")); err != nil {
		t.Fatal(err)
	}
	if _, err := Prepare(t.Context(), r); err == nil {
		t.Fatal("accepted linked snapshot parent")
	}
}

func fakeQueueServer(t *testing.T, fault string, changed *bool) Request {
	t.Helper()
	root := setup(t)
	homeBytes := []byte("home screen png bytes")
	homeChanged := []byte("changed home png bytes")
	refBytes := []byte("cited ref png bytes")
	markBytes := []byte("brand mark png bytes")
	svgBytes := []byte("<svg xmlns=\"http://www.w3.org/2000/svg\"/>")
	identityBytes := []byte("Use plain wording and clear hierarchy.")

	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var call struct {
			ID     int
			Method string
			Params struct {
				Name      string
				Arguments object
			}
		}
		if json.NewDecoder(r.Body).Decode(&call) != nil || r.URL.Path != "/mcp" || r.Method != "POST" || r.Header.Get("Authorization") != "Bearer "+token || call.ID != 1 || call.Method != "tools/call" {
			t.Error("invalid queue call")
			w.WriteHeader(400)
			return
		}
		args := call.Params.Arguments
		if args["workspace_id"] != "ws" {
			t.Errorf("got workspace_id=%v, want ws", args["workspace_id"])
		}
		op := call.Params.Name + " " + fmt.Sprint(args["action"])
		result := object{}
		switch op {
		case "studio_products show":
			result["product"] = object{"id": args["product_id"]}
		case "studio_queue handoff":
			if args["product_id"] != "alpha" || args["id"] != "item-7" {
				t.Errorf("got handoff args=%v, want product_id=alpha id=item-7", args)
			}
			if fault == "refuse-handoff" {
				_ = json.NewEncoder(w).Encode(object{
					"jsonrpc": "2.0",
					"id":      1,
					"result":  object{"isError": true, "structuredContent": object{"error": "handoff refused"}},
				})
				return
			}
			curHome := homeBytes
			if changed != nil && *changed {
				curHome = homeChanged
			}
			screens := []object{
				{
					"study_id":       "study-home",
					"key":            "home",
					"study_revision": 2,
					"direction":      "Keep navigation minimal and clear",
					"picture": object{
						"original_filename": "home.png",
						"media_type":        "image/png",
						"sha256":            digest(curHome),
						"read":              object{"action": "read", "product_id": "alpha", "id": "pic-home", "revision": 1},
					},
				},
			}
			sources := []object{
				{"id": "doc-1", "title": "Nav guide", "body": "Open the dashboard from the top bar."},
				{
					"original_filename": "ref.png",
					"media_type":        "image/png",
					"sha256":            digest(refBytes),
					"read":              object{"action": "read", "product_id": "alpha", "id": "pic-ref", "revision": 1},
				},
			}
			brandSetID := "kit"
			brandPath := "mark.png"
			switch fault {
			case "dup-screens":
				screens = append(screens, object{
					"study_id":       "study-detail",
					"key":            "detail",
					"study_revision": 1,
					"direction":      "Show full details",
					"picture": object{
						"original_filename": "home.png",
						"media_type":        "image/png",
						"sha256":            digest(curHome),
						"read":              object{"action": "read", "product_id": "alpha", "id": "pic-detail", "revision": 1},
					},
				})
			case "dup-screen-source":
				sources[1]["original_filename"] = "home.png"
			case "missing-source-filename":
				sources[1]["original_filename"] = ""
			case "bad-picture-name":
				screens[0]["picture"].(object)["original_filename"] = "../home.png"
			case "bad-set-id":
				brandSetID = "../kit"
			case "bad-brand-path":
				brandPath = "../mark.png"
			}
			result = object{
				"item":    object{"id": "item-7"},
				"sources": sources,
				"screens": screens,
				"brand": []object{
					{
						"set_id": brandSetID,
						"files": []object{
							{
								"path":       brandPath,
								"media_type": "image/png",
								"sha256":     digest(markBytes),
								"read":       object{"action": "revision-read", "set_id": "kit", "path": "mark.png", "revision": 1},
							},
							{
								"path":       "logo.svg",
								"media_type": "image/svg+xml",
								"sha256":     digest(svgBytes),
								"read":       object{"action": "revision-read", "set_id": "kit", "path": "logo.svg", "revision": 1},
							},
							{
								"path":       "identity.md",
								"media_type": "text/markdown",
								"sha256":     digest(identityBytes),
								"read":       object{"action": "revision-read", "set_id": "kit", "path": "identity.md", "revision": 1},
							},
						},
					},
				},
				"brand_identity": object{
					"sections": []object{{"title": "Tone", "body": "Direct and plain language."}},
				},
			}
		case "studio_asset read":
			curHome := homeBytes
			if changed != nil && *changed {
				curHome = homeChanged
			}
			data := curHome
			expected := digest(curHome)
			if args["id"] == "pic-ref" {
				data = refBytes
				expected = digest(refBytes)
			}
			if fault == "unreadable-file" && args["id"] == "pic-home" {
				_ = json.NewEncoder(w).Encode(object{
					"jsonrpc": "2.0",
					"id":      1,
					"result":  object{"isError": true, "structuredContent": object{"error": "missing file"}},
				})
				return
			}
			if fault == "bad-sha256" && args["id"] == "pic-home" {
				data = []byte("corrupted bytes")
			}
			off := int(args["offset"].(float64))
			end := len(data)
			var next any
			if off == 0 && len(data) > 6 {
				end = 6
				next = 6
			}
			if fault == "chunk-gap" && args["id"] == "pic-home" {
				next = 2
			}
			result = object{
				"sha256":         expected,
				"offset":         off,
				"next_offset":    next,
				"total_bytes":    len(data),
				"content_base64": base64.StdEncoding.EncodeToString(data[off:end]),
			}
		case "studio_brand revision-read":
			data := identityBytes
			switch args["path"] {
			case "mark.png":
				data = markBytes
			case "logo.svg":
				data = svgBytes
			}
			off := int(args["offset"].(float64))
			end := len(data)
			var next any
			if off == 0 && len(data) > 6 {
				end = 6
				next = 6
			}
			result = object{
				"sha256":         digest(data),
				"offset":         off,
				"next_offset":    next,
				"total_bytes":    len(data),
				"content_base64": base64.StdEncoding.EncodeToString(data[off:end]),
			}
		default:
			t.Errorf("unexpected op: %s", op)
			w.WriteHeader(400)
			return
		}
		_ = json.NewEncoder(w).Encode(object{"jsonrpc": "2.0", "id": 1, "result": object{"structuredContent": object{"result": result}}})
	}))
	t.Cleanup(s.Close)
	return Request{
		Root:      root,
		RunID:     "q1",
		Task:      "refresh home screen",
		Workspace: "ws",
		Product:   "alpha",
		Server:    s.URL,
		Token:     token,
		QueueItem: "item-7",
	}
}

func TestQueueItemSnapshotAndResume(t *testing.T) {
	changed := false
	r := fakeQueueServer(t, "", &changed)
	snap, err := Prepare(t.Context(), r)
	if err != nil || len(snap.Digest) != 64 {
		t.Fatalf("got snap=%v err=%v, want 64-char digest and nil err", snap, err)
	}
	local := filepath.Join(r.Root, ".kogen", "local")
	for rel, want := range map[string]string{
		"knowledge/cited/home.png":        "home screen png bytes",
		"knowledge/cited/ref.png":         "cited ref png bytes",
		"knowledge/brand/kit/mark.png":    "brand mark png bytes",
		"knowledge/brand/kit/logo.svg":    "<svg xmlns=\"http://www.w3.org/2000/svg\"/>",
		"knowledge/brand/kit/identity.md": "Use plain wording and clear hierarchy.",
	} {
		got := file(t, filepath.Join(local, rel))
		if got != want {
			t.Fatalf("%s: got %q, want %q", rel, got, want)
		}
	}
	var bodies []string
	for _, name := range []string{"shape.md", "build.md", "review.md"} {
		body := file(t, filepath.Join(local, "knowledge", name))
		bodies = append(bodies, body)
		for _, want := range []string{
			"study-home",
			"Keep navigation minimal and clear",
			"cited/home.png",
			"cited/ref.png",
			"Open the dashboard from the top bar.",
			"Tone",
			"Direct and plain language.",
			"Use plain wording and clear hierarchy.",
			"brand/kit/mark.png",
			"brand/kit/logo.svg",
			"open",
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("%s missing %q:\n%s", name, want, body)
			}
		}
		if strings.Contains(body, "<svg ") {
			t.Fatalf("%s unexpectedly inlined image/svg+xml brand file:\n%s", name, body)
		}
	}
	if bodies[0] != bodies[1] || bodies[1] != bodies[2] {
		t.Fatal("phase markdown bodies differ")
	}
	manifest := file(t, filepath.Join(local, "knowledge/manifest.json"))
	if !strings.Contains(manifest, `"queue_item":"item-7"`) {
		t.Fatalf("manifest missing queue_item: %s", manifest)
	}
	var m record
	if err := json.Unmarshal([]byte(manifest), &m); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"knowledge/cited/home.png",
		"knowledge/cited/ref.png",
		"knowledge/brand/kit/mark.png",
		"knowledge/brand/kit/logo.svg",
		"knowledge/brand/kit/identity.md",
	} {
		if len(m.Files[key]) != 64 {
			t.Fatalf("manifest missing digest for %s: %v", key, m.Files)
		}
	}

	r.Resume = true
	r.ExpectedDigest = snap.Digest
	if got, err := Prepare(t.Context(), r); err != nil || got != snap {
		t.Fatalf("resume unchanged: got (%v, %v), want (%v, nil)", got, err, snap)
	}

	changed = true
	if _, err := Prepare(t.Context(), r); err == nil {
		t.Fatal("resume succeeded after stand-in picture bytes changed")
	}
	changed = false

	cited := filepath.Join(local, "knowledge/cited/home.png")
	if err := os.Chmod(cited, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cited, []byte("tampered"), 0400); err != nil {
		t.Fatal(err)
	}
	if _, err := Prepare(t.Context(), r); err == nil || !strings.Contains(err.Error(), "home.png") {
		t.Fatalf("resume tampered file: got err=%v, want error naming home.png", err)
	}
}

func TestQueueItemRefusals(t *testing.T) {
	cases := []struct {
		name  string
		fault string
		mut   func(*Request)
		wants []string
	}{
		{name: "missing workspace", mut: func(r *Request) { r.Workspace = "" }},
		{name: "missing product", mut: func(r *Request) { r.Product = "" }},
		{name: "missing server", mut: func(r *Request) { r.Server = "" }},
		{name: "missing token", mut: func(r *Request) { r.Token = "" }},
		{name: "missing all studio fields", mut: func(r *Request) { r.Workspace, r.Product, r.Server, r.Token = "", "", "", "" }},
		{name: "handoff refused", fault: "refuse-handoff", wants: []string{"item-7"}},
		{name: "unreadable file", fault: "unreadable-file", wants: []string{"home.png"}},
		{name: "chunk gap", fault: "chunk-gap", wants: []string{"home.png"}},
		{name: "sha256 mismatch", fault: "bad-sha256", wants: []string{"home.png"}},
		{name: "duplicate screen pictures", fault: "dup-screens", wants: []string{"home", "detail", "home.png"}},
		{name: "duplicate screen and source", fault: "dup-screen-source", wants: []string{"home", "source", "home.png"}},
		{name: "missing source filename", fault: "missing-source-filename", wants: []string{"original_filename"}},
		{name: "bad picture filename", fault: "bad-picture-name", wants: []string{"home.png"}},
		{name: "bad set id", fault: "bad-set-id", wants: []string{"../kit"}},
		{name: "bad brand path", fault: "bad-brand-path", wants: []string{"../mark.png"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := fakeQueueServer(t, tc.fault, nil)
			if tc.mut != nil {
				tc.mut(&r)
			}
			_, err := Prepare(t.Context(), r)
			if err == nil {
				t.Fatalf("got nil error, want refusal for %s", tc.name)
			}
			for _, want := range tc.wants {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("got error %q, want substring %q", err.Error(), want)
				}
			}
			local := filepath.Join(r.Root, ".kogen", "local")
			for _, p := range []string{filepath.Join(local, "knowledge"), filepath.Join(local, "knowledge-snapshots", r.RunID)} {
				if _, e := os.Lstat(p); !os.IsNotExist(e) {
					t.Fatalf("published %s after refusal", p)
				}
			}
		})
	}
}

func TestPinOnlyManifestOmitsQueueItem(t *testing.T) {
	r := fake(t, "brand")
	if _, err := Prepare(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	manifest := file(t, filepath.Join(r.Root, ".kogen", "local", "knowledge", "manifest.json"))
	if strings.Contains(manifest, "queue_item") {
		t.Fatalf("pin-only manifest unexpectedly contained queue_item: %s", manifest)
	}
}

func makeRulesCanon(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "canon")
	script := "#!/bin/sh\nif [ \"$1\" = check ]; then exit 0; fi\ncase \"$4\" in\nbuild) echo 'Canon build rule' ;;\nreview) echo 'Canon review rule' ;;\n*) exit 2 ;;\nesac\n"
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	return bin
}

func TestStudioRulesIntakeResumeAndFresh(t *testing.T) {
	root1 := setup(t)
	root2 := setup(t)
	canonBin := makeRulesCanon(t)
	var rulesCalls atomic.Int32
	var flipped atomic.Bool
	r1Raw := `{"product":"kogen","repo":"kogen-coordinator","rules":[{"id":"rule-alpha","revision":1,"scope":"product","topic":"topic-a","owner":"Almir","text":"r1 alpha <rule>","overrides":null},{"id":"rule-beta","revision":2,"scope":"repo","topic":"topic-b","owner":"Team","text":"r1 beta rule","overrides":{"from":"rule-old"}}]}`
	r2Raw := `{"product":"kogen","repo":"kogen-coordinator","rules":[{"id":"rule-alpha","revision":2,"scope":"product","topic":"topic-a","owner":"Almir","text":"r2 updated rule","overrides":null}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var call struct {
			ID     int
			Method string
			Params struct {
				Name      string
				Arguments object
			}
		}
		if json.NewDecoder(r.Body).Decode(&call) != nil || r.URL.Path != "/mcp" || r.Method != "POST" || r.Header.Get("Authorization") != "Bearer "+token || call.ID != 1 || call.Method != "tools/call" {
			t.Error("invalid call")
			w.WriteHeader(400)
			return
		}
		args := call.Params.Arguments
		switch call.Params.Name + " " + fmt.Sprint(args["action"]) {
		case "studio_products show":
			_, _ = fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"result":{"structuredContent":{"result":{"product":{"id":"kogen"}}}}}`)
		case "studio_workflow rules":
			rulesCalls.Add(1)
			if args["workspace_id"] != "ws" || args["product_id"] != "kogen" || args["repo"] != "kogen-coordinator" {
				t.Errorf("got args=%v", args)
				w.WriteHeader(400)
				return
			}
			body := r1Raw
			if flipped.Load() {
				body = r2Raw
			}
			_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":1,"result":{"structuredContent":{"result":%s}}}`, body)
		default:
			t.Errorf("unexpected op: %v", call)
			w.WriteHeader(400)
		}
	}))
	t.Cleanup(srv.Close)

	req := Request{
		Root:      root1,
		RunID:     "rules-1",
		Task:      "pin studio rules",
		Workspace: "ws",
		Product:   "kogen",
		Repo:      "kogen-coordinator",
		Server:    srv.URL,
		Token:     token,
		Canon:     canonBin,
	}
	snap, err := Prepare(t.Context(), req)
	if err != nil {
		t.Fatalf("got err=%v, want nil", err)
	}
	if got := rulesCalls.Load(); got != 1 {
		t.Fatalf("got rules calls=%d, want 1", got)
	}
	wantR1Hash := digest([]byte(`[{"id":"rule-alpha","revision":1,"scope":"product","topic":"topic-a","text":"r1 alpha <rule>","owner":"Almir","overrides":null},{"id":"rule-beta","revision":2,"scope":"repo","topic":"topic-b","text":"r1 beta rule","owner":"Team","overrides":{"from":"rule-old"}}]`))
	k1 := filepath.Join(root1, ".kogen", "local", "knowledge")
	for _, phase := range []string{"shape.md", "build.md", "review.md"} {
		body := file(t, filepath.Join(k1, phase))
		rIdx := strings.Index(body, "## Studio rules")
		cIdx := strings.Index(body, "## Canon guidance")
		if rIdx < 0 || cIdx <= rIdx {
			t.Fatalf("%s: got rIdx=%d cIdx=%d, want Studio rules before Canon guidance:\n%s", phase, rIdx, cIdx, body)
		}
		if !strings.Contains(body[rIdx:cIdx], "advisory") {
			t.Fatalf("%s: missing advisory note:\n%s", phase, body)
		}
		aIdx := strings.Index(body, "rule-alpha")
		bIdx := strings.Index(body, "rule-beta")
		if aIdx <= rIdx || bIdx <= aIdx {
			t.Fatalf("%s: rules out of order:\n%s", phase, body)
		}
	}
	manifest1 := file(t, filepath.Join(k1, "manifest.json"))
	var m1 record
	if err := json.Unmarshal([]byte(manifest1), &m1); err != nil {
		t.Fatal(err)
	}
	if m1.Repo != "kogen-coordinator" || m1.Rules != wantR1Hash {
		t.Fatalf("got repo=%q rules=%q, want repo=kogen-coordinator rules=%q", m1.Repo, m1.Rules, wantR1Hash)
	}

	rulesCalls.Store(0)
	flipped.Store(true)
	req.Resume = true
	req.ExpectedDigest = snap.Digest
	rsnap, err := Prepare(t.Context(), req)
	if err != nil || rsnap != snap {
		t.Fatalf("got resume=(%v, %v), want (%v, nil)", rsnap, err, snap)
	}
	if got := rulesCalls.Load(); got != 0 {
		t.Fatalf("got resume rules calls=%d, want 0", got)
	}
	if got := file(t, filepath.Join(k1, "manifest.json")); got != manifest1 {
		t.Fatalf("manifest changed on resume")
	}

	changed := req
	changed.Repo = "other-repo"
	if _, err := Prepare(t.Context(), changed); err == nil {
		t.Fatal("got nil error for changed Repo on Resume")
	}
	omitted := req
	omitted.Repo = ""
	if _, err := Prepare(t.Context(), omitted); err == nil {
		t.Fatal("got nil error for omitted Repo on Resume")
	}
	tamperedPath := filepath.Join(k1, "build.md")
	if err := os.Chmod(tamperedPath, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tamperedPath, []byte("tampered"), 0400); err != nil {
		t.Fatal(err)
	}
	if _, err := Prepare(t.Context(), req); err == nil {
		t.Fatal("got nil error for tampered build.md on Resume")
	}

	rulesCalls.Store(0)
	fresh := Request{
		Root:      root2,
		RunID:     "rules-2",
		Task:      "pin studio rules",
		Workspace: "ws",
		Product:   "kogen",
		Repo:      "kogen-coordinator",
		Server:    srv.URL,
		Token:     token,
		Canon:     canonBin,
	}
	if _, err := Prepare(t.Context(), fresh); err != nil {
		t.Fatalf("got fresh err=%v, want nil", err)
	}
	if got := rulesCalls.Load(); got != 1 {
		t.Fatalf("got fresh rules calls=%d, want 1", got)
	}
	k2 := filepath.Join(root2, ".kogen", "local", "knowledge")
	if body := file(t, filepath.Join(k2, "build.md")); !strings.Contains(body, "r2 updated rule") || strings.Contains(body, "r1 alpha") {
		t.Fatalf("fresh build.md did not pin r2:\n%s", body)
	}
}

func TestStudioRulesEmptyAndOmittedRepo(t *testing.T) {
	root1 := setup(t)
	root2 := setup(t)
	var rulesCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var call struct {
			Params struct {
				Name      string
				Arguments object
			}
		}
		if json.NewDecoder(r.Body).Decode(&call) != nil {
			w.WriteHeader(400)
			return
		}
		switch call.Params.Name + " " + fmt.Sprint(call.Params.Arguments["action"]) {
		case "studio_products show":
			_, _ = fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"result":{"structuredContent":{"result":{"product":{"id":"kogen"}}}}}`)
		case "studio_workflow rules":
			rulesCalls.Add(1)
			_, _ = fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"result":{"structuredContent":{"result":{"product":"kogen","repo":"kogen-coordinator","rules":[]}}}}`)
		default:
			w.WriteHeader(400)
		}
	}))
	t.Cleanup(srv.Close)

	snap, err := Prepare(t.Context(), Request{
		Root:      root1,
		RunID:     "empty-1",
		Task:      "empty rules",
		Workspace: "ws",
		Product:   "kogen",
		Repo:      "kogen-coordinator",
		Server:    srv.URL,
		Token:     token,
	})
	if err != nil {
		t.Fatalf("got err=%v, want nil", err)
	}
	wantEmpty := digest([]byte("[]"))
	k1 := filepath.Join(root1, ".kogen", "local", "knowledge")
	var m record
	if err := json.Unmarshal([]byte(file(t, filepath.Join(k1, "manifest.json"))), &m); err != nil {
		t.Fatal(err)
	}
	if m.Repo != "kogen-coordinator" || m.Rules != wantEmpty {
		t.Fatalf("got repo=%q rules=%q, want repo=kogen-coordinator rules=%q", m.Repo, m.Rules, wantEmpty)
	}
	for _, phase := range []string{"shape.md", "build.md", "review.md"} {
		if strings.Contains(file(t, filepath.Join(k1, phase)), "## Studio rules") {
			t.Fatalf("%s unexpectedly contained ## Studio rules", phase)
		}
	}
	if _, err := Prepare(t.Context(), Request{
		Root:           root1,
		RunID:          "empty-1",
		Task:           "empty rules",
		Workspace:      "ws",
		Product:        "kogen",
		Repo:           "kogen-coordinator",
		Server:         srv.URL,
		Token:          token,
		Resume:         true,
		ExpectedDigest: snap.Digest,
	}); err != nil {
		t.Fatalf("empty rules resume failed: %v", err)
	}

	rulesCalls.Store(0)
	if _, err := Prepare(t.Context(), Request{
		Root:      root2,
		RunID:     "omit-1",
		Task:      "omitted repo",
		Workspace: "ws",
		Product:   "kogen",
		Server:    srv.URL,
		Token:     token,
	}); err != nil {
		t.Fatalf("got err=%v, want nil", err)
	}
	if got := rulesCalls.Load(); got != 0 {
		t.Fatalf("got omitted rules calls=%d, want 0", got)
	}
	manifest2 := file(t, filepath.Join(root2, ".kogen", "local", "knowledge", "manifest.json"))
	if strings.Contains(manifest2, `"repo"`) || strings.Contains(manifest2, `"rules_sha256"`) {
		t.Fatalf("omitted Repo manifest contained repo/rules_sha256: %s", manifest2)
	}
}

func TestStudioRulesRefusals(t *testing.T) {
	cases := []struct {
		name     string
		repo     string
		noStudio bool
		raw      string
		trailing bool
		wantErr  string
	}{
		{name: "missing studio", repo: "kogen-coordinator", noStudio: true, wantErr: "Studio workspace and product required"},
		{name: "traversal repo", repo: "../bad"},
		{name: "space repo", repo: "bad repo"},
		{name: "control repo", repo: "bad\x01repo"},
		{name: "trailing jsonrpc", repo: "kogen-coordinator", raw: `{"product":"kogen","repo":"kogen-coordinator","rules":[]}`, trailing: true},
		{name: "duplicate top key", repo: "kogen-coordinator", raw: `{"product":"kogen","product":"kogen","repo":"kogen-coordinator","rules":[]}`},
		{name: "duplicate rule key", repo: "kogen-coordinator", raw: `{"product":"kogen","repo":"kogen-coordinator","rules":[{"id":"r1","id":"r1","revision":1,"scope":"repo","topic":"t1","owner":"o","text":"x","overrides":null}]}`},
		{name: "wrong product", repo: "kogen-coordinator", raw: `{"product":"other","repo":"kogen-coordinator","rules":[]}`},
		{name: "wrong repo", repo: "kogen-coordinator", raw: `{"product":"kogen","repo":"other","rules":[]}`},
		{name: "null rules", repo: "kogen-coordinator", raw: `{"product":"kogen","repo":"kogen-coordinator","rules":null}`},
		{name: "empty id", repo: "kogen-coordinator", raw: `{"product":"kogen","repo":"kogen-coordinator","rules":[{"id":"","revision":1,"scope":"repo","topic":"t1","owner":"o","text":"x","overrides":null}]}`},
		{name: "null revision", repo: "kogen-coordinator", raw: `{"product":"kogen","repo":"kogen-coordinator","rules":[{"id":"r1","revision":null,"scope":"repo","topic":"t1","owner":"o","text":"x","overrides":null}]}`},
		{name: "missing overrides", repo: "kogen-coordinator", raw: `{"product":"kogen","repo":"kogen-coordinator","rules":[{"id":"r1","revision":1,"scope":"repo","topic":"t1","owner":"o","text":"x"}]}`},
		{name: "duplicate id", repo: "kogen-coordinator", raw: `{"product":"kogen","repo":"kogen-coordinator","rules":[{"id":"r1","revision":1,"scope":"repo","topic":"t1","owner":"o","text":"x","overrides":null},{"id":"r1","revision":2,"scope":"repo","topic":"t2","owner":"o","text":"y","overrides":null}]}`},
		{name: "duplicate topic", repo: "kogen-coordinator", raw: `{"product":"kogen","repo":"kogen-coordinator","rules":[{"id":"r1","revision":1,"scope":"repo","topic":"t1","owner":"o","text":"x","overrides":null},{"id":"r2","revision":2,"scope":"repo","topic":"t1","owner":"o","text":"y","overrides":null}]}`},
		{name: "token leak", repo: "kogen-coordinator", raw: `{"product":"kogen","repo":"kogen-coordinator","rules":[{"id":"r1","revision":1,"scope":"repo","topic":"t1","owner":"o","text":"` + token + `","overrides":null}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := setup(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var call struct {
					Params struct {
						Name      string
						Arguments object
					}
				}
				if json.NewDecoder(r.Body).Decode(&call) != nil {
					w.WriteHeader(400)
					return
				}
				switch call.Params.Name + " " + fmt.Sprint(call.Params.Arguments["action"]) {
				case "studio_products show":
					_, _ = fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"result":{"structuredContent":{"result":{"product":{"id":"kogen"}}}}}`)
				case "studio_workflow rules":
					body := `{"jsonrpc":"2.0","id":1,"result":{"structuredContent":{"result":` + tc.raw + `}}}`
					if tc.trailing {
						body += `{}`
					}
					_, _ = fmt.Fprint(w, body)
				default:
					w.WriteHeader(400)
				}
			}))
			t.Cleanup(srv.Close)

			req := Request{
				Root:      root,
				RunID:     "ref-1",
				Task:      "refusal test",
				Workspace: "ws",
				Product:   "kogen",
				Repo:      tc.repo,
				Server:    srv.URL,
				Token:     token,
			}
			if tc.noStudio {
				req.Workspace, req.Product, req.Server, req.Token = "", "", "", ""
			}
			_, err := Prepare(t.Context(), req)
			if err == nil {
				t.Fatalf("got nil error, want refusal")
			}
			if strings.Contains(err.Error(), token) {
				t.Fatalf("error leaked token: %v", err)
			}
			if tc.wantErr != "" && !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("got error %q, want substring %q", err.Error(), tc.wantErr)
			}
			if _, statErr := os.Lstat(filepath.Join(root, ".kogen", "local", "knowledge")); !os.IsNotExist(statErr) {
				t.Fatal("published partial knowledge after refusal")
			}
		})
	}
}
