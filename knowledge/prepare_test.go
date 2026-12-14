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
