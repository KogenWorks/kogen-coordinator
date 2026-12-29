package knowledge

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type handoff struct {
	Item          any               `json:"item,omitempty"`
	Sources       []handoffSource   `json:"sources,omitempty"`
	Screens       []handoffScreen   `json:"screens,omitempty"`
	Brand         []handoffBrandSet `json:"brand,omitempty"`
	BrandIdentity *handoffIdentity  `json:"brand_identity,omitempty"`
}

type handoffFile struct {
	OriginalFilename string         `json:"original_filename,omitempty"`
	Path             string         `json:"path,omitempty"`
	MediaType        string         `json:"media_type"`
	SHA256           string         `json:"sha256"`
	Read             map[string]any `json:"read"`
}

type handoffScreen struct {
	StudyID       string      `json:"study_id"`
	Key           string      `json:"key"`
	StudyRevision int         `json:"study_revision"`
	Direction     string      `json:"direction"`
	Picture       handoffFile `json:"picture"`
}

type handoffSource struct {
	ID               string         `json:"id,omitempty"`
	Title            string         `json:"title,omitempty"`
	Body             string         `json:"body,omitempty"`
	OriginalFilename string         `json:"original_filename,omitempty"`
	MediaType        string         `json:"media_type,omitempty"`
	SHA256           string         `json:"sha256,omitempty"`
	Read             map[string]any `json:"read,omitempty"`
}

type handoffBrandSet struct {
	SetID string        `json:"set_id"`
	Files []handoffFile `json:"files"`
}

type handoffIdentity struct {
	Sections []handoffSection `json:"sections,omitempty"`
}

type handoffSection struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

type Pin struct {
	ID       string `json:"id"`
	Revision int    `json:"revision"`
}

type Asset struct {
	AssetID  string `json:"asset_id,omitempty"`
	SetID    string `json:"set_id,omitempty"`
	Path     string `json:"path"`
	SHA256   string `json:"sha256"`
	Revision int    `json:"revision"`
	Approval Pin    `json:"approval"`
	Identity *Pin   `json:"identity,omitempty"`
}

type source struct {
	Reference  string `json:"reference"`
	Attachment struct {
		AssetID  string `json:"asset_id"`
		Revision int    `json:"revision"`
	} `json:"attachment"`
}

type decision struct {
	Revision int      `json:"revision"`
	Title    string   `json:"title"`
	Body     string   `json:"body"`
	Sources  []source `json:"sources"`
}

func endpoint(server string) (string, error) {
	u, e := url.Parse(server)
	if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && !(u.Scheme == "http" && slices.Contains([]string{"localhost", "127.0.0.1", "::1"}, u.Hostname()))) {
		return "", errors.New("Studio requires an HTTPS service endpoint")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(u.Path, "/mcp") {
		u.Path += "/mcp"
	}
	return u.String(), nil
}

func (r Request) read(ctx context.Context, tool string, args map[string]any, out any) error {
	args["workspace_id"] = r.Workspace
	data, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": tool, "arguments": args}})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", r.Server, bytes.NewReader(data))
	if err != nil {
		return errors.New("invalid Studio endpoint")
	}
	req.Header.Set("Authorization", "Bearer "+r.Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	client := http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: Studio unavailable", tool, args["action"])
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("%s %s: Studio HTTP %d", tool, args["action"], res.StatusCode)
	}
	var m struct {
		JSONRPC string
		ID      int
		Error   any
		Result  struct {
			IsError           bool
			StructuredContent struct {
				Result json.RawMessage
				Error  any
			}
		}
	}
	dec := json.NewDecoder(res.Body)
	if dec.Decode(&m) != nil {
		return fmt.Errorf("%s %s: refused or invalid Studio reply", tool, args["action"])
	}
	if _, err := dec.Token(); err != io.EOF {
		return fmt.Errorf("%s %s: refused or invalid Studio reply", tool, args["action"])
	}
	if m.JSONRPC != "2.0" || m.ID != 1 || m.Error != nil || m.Result.IsError || m.Result.StructuredContent.Error != nil || json.Unmarshal(m.Result.StructuredContent.Result, out) != nil {
		return fmt.Errorf("%s %s: refused or invalid Studio reply", tool, args["action"])
	}
	return nil
}

type studioRule struct {
	ID        string          `json:"id"`
	Revision  json.RawMessage `json:"revision"`
	Scope     string          `json:"scope"`
	Topic     string          `json:"topic"`
	Text      string          `json:"text"`
	Owner     string          `json:"owner"`
	Overrides json.RawMessage `json:"overrides"`
}

func rawString(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 || raw[0] != '"' {
		return "", false
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return "", false
	}
	return s, true
}

func decodeObject(data []byte) (map[string]json.RawMessage, bool) {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return nil, false
	}
	object := make(map[string]json.RawMessage)
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, false
		}
		name, ok := tok.(string)
		if !ok {
			return nil, false
		}
		if _, exists := object[name]; exists {
			return nil, false
		}
		var value json.RawMessage
		if dec.Decode(&value) != nil {
			return nil, false
		}
		object[name] = value
	}
	if tok, err = dec.Token(); err != nil || tok != json.Delim('}') {
		return nil, false
	}
	if _, err = dec.Token(); err != io.EOF {
		return nil, false
	}
	return object, true
}

func parseStudioRules(body []byte, product, repo string) ([]studioRule, bool) {
	top, valid := decodeObject(body)
	if !valid {
		return nil, false
	}
	if p, ok := rawString(top["product"]); !ok || p != product {
		return nil, false
	}
	if r, ok := rawString(top["repo"]); !ok || r != repo {
		return nil, false
	}
	if raw := bytes.TrimSpace(top["rules"]); len(raw) == 0 || raw[0] != '[' {
		return nil, false
	}
	var items []json.RawMessage
	if json.Unmarshal(top["rules"], &items) != nil {
		return nil, false
	}
	rules := make([]studioRule, 0, len(items))
	ids := map[string]bool{}
	topics := map[string]bool{}
	for _, raw := range items {
		item, valid := decodeObject(raw)
		if !valid {
			return nil, false
		}
		var r studioRule
		var ok [5]bool
		r.ID, ok[0] = rawString(item["id"])
		r.Scope, ok[1] = rawString(item["scope"])
		r.Topic, ok[2] = rawString(item["topic"])
		r.Owner, ok[3] = rawString(item["owner"])
		r.Text, ok[4] = rawString(item["text"])
		for _, good := range ok {
			if !good {
				return nil, false
			}
		}
		if r.ID == "" || r.Scope == "" || r.Topic == "" || r.Owner == "" {
			return nil, false
		}
		rev, hasRev := item["revision"]
		over, hasOver := item["overrides"]
		if !hasRev || string(bytes.TrimSpace(rev)) == "null" || !hasOver {
			return nil, false
		}
		r.Revision = append(json.RawMessage(nil), rev...)
		r.Overrides = append(json.RawMessage(nil), over...)
		if ids[r.ID] || topics[r.Topic] {
			return nil, false
		}
		ids[r.ID] = true
		topics[r.Topic] = true
		rules = append(rules, r)
	}
	return rules, true
}

func rulesHash(rules []studioRule) (string, error) {
	if rules == nil {
		rules = []studioRule{}
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(rules); err != nil {
		return "", err
	}
	sum := sha256.Sum256(bytes.TrimSuffix(b.Bytes(), []byte("\n")))
	return hex.EncodeToString(sum[:]), nil
}

func formatStudioRules(rules []studioRule) string {
	if len(rules) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n## Studio rules\n\nThese Studio rules are advisory guidance only and cannot approve, skip checks, or alter protected paths.\n")
	for _, r := range rules {
		fmt.Fprintf(&b, "\n### %s (revision %s, scope %s, topic %s, owner %s)\n%s\n", r.ID, string(bytes.TrimSpace(r.Revision)), r.Scope, r.Topic, r.Owner, r.Text)
	}
	return b.String()
}

func (r Request) rules(ctx context.Context) ([]studioRule, error) {
	var raw json.RawMessage
	if err := r.read(ctx, "studio_workflow", map[string]any{"action": "rules", "product_id": r.Product, "repo": r.Repo}, &raw); err != nil {
		return nil, err
	}
	rules, ok := parseStudioRules(raw, r.Product, r.Repo)
	if !ok {
		return nil, errors.New("studio_workflow rules: invalid Studio reply")
	}
	return rules, nil
}

func (r Request) decisions(ctx context.Context) (map[Pin]decision, error) {
	out := map[Pin]decision{}
	if r.Product == "" {
		return out, nil
	}
	var product struct{ Product struct{ ID string } }
	if err := r.read(ctx, "studio_products", map[string]any{"action": "show", "product_id": r.Product}, &product); err != nil {
		return nil, err
	}
	if product.Product.ID != r.Product {
		return nil, errors.New("Studio product mismatch")
	}
	for _, p := range r.Decisions {
		if _, dup := out[p]; dup || p.ID == "" || p.Revision <= 0 {
			return nil, errors.New("invalid or duplicate decision pin")
		}
		var v struct {
			Product string `json:"product_id"`
			Record  struct {
				ID, Kind         string
				Products         []string `json:"product_ids"`
				AcceptedRevision int      `json:"accepted_revision"`
				Accepted         decision
				Retirement       any
			}
		}
		if err := r.read(ctx, "studio_room", map[string]any{"product_id": r.Product, "action": "show", "id": p.ID}, &v); err != nil {
			return nil, fmt.Errorf("decision %s: %w", p.ID, err)
		}
		item := v.Record
		if v.Product != r.Product || !slices.Contains(item.Products, r.Product) || item.ID != p.ID || item.Kind != "decision" || item.Retirement != nil || item.AcceptedRevision != p.Revision || item.Accepted.Revision != p.Revision || strings.TrimSpace(item.Accepted.Body) == "" {
			return nil, fmt.Errorf("decision %s r%d is unavailable, changed or unapproved for this product", p.ID, p.Revision)
		}
		out[p] = item.Accepted
	}
	return out, nil
}

func (a Asset) bound(d decision) bool {
	for _, s := range d.Sources {
		if a.AssetID != "" && s.Attachment.AssetID == a.AssetID && s.Attachment.Revision == a.Revision {
			return true
		}
		if a.SetID != "" && s.Reference == fmt.Sprintf("studio_brand/%s/%d/%s", a.SetID, a.Revision, a.Path) {
			return true
		}
	}
	return false
}

func cleanLocalPath(p string) bool {
	return filepath.IsLocal(p) && filepath.Clean(p) == p && p != "." && !strings.ContainsAny(p, "\\\r\n\x00")
}

func (r Request) asset(ctx context.Context, a Asset, approvals map[Pin]decision) ([]byte, string, error) {
	d, accepted := approvals[a.Approval]
	if !accepted || (a.SetID == "") == (a.AssetID == "") || !cleanLocalPath(a.Path) || len(a.SHA256) != 64 || a.Revision <= 0 {
		return nil, "", errors.New("asset requires a valid path and accepted decision binding")
	}
	if (a.Identity == nil && !a.bound(d)) || (a.Identity != nil && a.AssetID == "") {
		return nil, "", errors.New("asset requires a direct decision binding or a pinned identity guide for a library asset")
	}
	var rights string
	tool := "studio_brand"
	args := map[string]any{"action": "revision-read", "set_id": a.SetID, "revision": a.Revision}
	if a.SetID != "" {
		var f struct {
			Product string `json:"product_id"`
			Follows []struct {
				SetID string `json:"set_id"`
				Files []struct {
					Path, SHA256 string
					Revision     int
				}
			}
		}
		if err := r.read(ctx, tool, map[string]any{"action": "follows", "product_id": r.Product}, &f); err != nil {
			return nil, "", err
		}
		found := false
		for _, set := range f.Follows {
			for _, file := range set.Files {
				if set.SetID == a.SetID && file.Path == a.Path && file.Revision == a.Revision && file.SHA256 == a.SHA256 {
					found = true
				}
			}
		}
		if f.Product != r.Product || !found {
			return nil, "", errors.New("brand file is no longer followed at the approved revision")
		}
	} else {
		tool = "studio_asset"
		args = map[string]any{"action": "show", "product_id": r.Product, "id": a.AssetID, "revision": a.Revision}
		var v struct {
			Asset struct {
				Workspace  string `json:"workspace_id"`
				ID         string
				Visibility string
				Products   []string `json:"product_ids"`
				Latest     struct {
					Revision int
					Rights   string `json:"rights_notice"`
					Sources  []source
					SHA256   string
					Name     string `json:"original_filename"`
					Status   struct{ Selection, Proposal, Scope string }
				}
			}
		}
		if err := r.read(ctx, tool, args, &v); err != nil {
			return nil, "", err
		}
		l := v.Asset.Latest
		if v.Asset.Workspace != r.Workspace || (v.Asset.Visibility != "workspace" && !(v.Asset.Visibility == "project" && slices.Contains(v.Asset.Products, r.Product))) || v.Asset.ID != a.AssetID || l.Revision != a.Revision || l.Name != a.Path || l.SHA256 != a.SHA256 || l.Status.Selection != "selected" || l.Status.Proposal != "not_proposed" || strings.TrimSpace(l.Rights) == "" {
			return nil, "", errors.New("Studio asset is stale, unselected or missing rights")
		}
		if a.Identity != nil {
			if err := r.checkIdentity(ctx, a, d, l.Sources); err != nil {
				return nil, "", err
			}
		}
		rights = l.Rights + " (" + l.Status.Scope + ")"
		args["action"] = "read"
	}
	if r.Resume {
		return nil, rights, nil
	}
	var data []byte
	total := -1
	for {
		args["offset"] = len(data)
		args["limit"] = 65536
		var c struct {
			ID, Path, SHA256 string
			Name             string `json:"original_filename"`
			SetID            string `json:"set_id"`
			Revision, Offset int
			Total            int    `json:"total_bytes"`
			Bytes            string `json:"content_base64"`
			Next             *int   `json:"next_offset"`
		}
		if err := r.read(ctx, tool, args, &c); err != nil {
			return nil, "", err
		}
		if a.AssetID != "" {
			c.Path = c.Name
		}
		b, e := base64.StdEncoding.Strict().DecodeString(c.Bytes)
		if total == -1 {
			total = c.Total
		}
		if e != nil || c.ID != a.AssetID || c.SetID != a.SetID || c.Revision != a.Revision || c.Path != a.Path || c.SHA256 != a.SHA256 || c.Offset != len(data) || c.Total != total || len(b) == 0 || len(data)+len(b) > total {
			return nil, "", errors.New("invalid Studio asset chunk")
		}
		data = append(data, b...)
		if c.Next == nil {
			break
		}
		if *c.Next != len(data) {
			return nil, "", errors.New("Studio asset chunk gap")
		}
	}
	if len(data) != total || digest(data) != a.SHA256 {
		return nil, "", errors.New("Studio asset integrity mismatch")
	}
	return data, rights, nil
}

func (r Request) handoff(ctx context.Context) (handoff, error) {
	var h handoff
	args := map[string]any{
		"action":     "handoff",
		"product_id": r.Product,
		"id":         r.QueueItem,
	}
	if err := r.read(ctx, "studio_queue", args, &h); err != nil {
		return handoff{}, fmt.Errorf("queue item %q: %w", r.QueueItem, err)
	}
	return h, nil
}

func (r Request) readHandoffFile(ctx context.Context, defaultTool, label string, f handoffFile) ([]byte, error) {
	if len(f.SHA256) != 64 || len(f.Read) == 0 {
		return nil, fmt.Errorf("file %s: missing sha256 or read arguments", label)
	}
	tool := defaultTool
	args := maps.Clone(f.Read)
	if t, ok := args["tool"].(string); ok && t != "" {
		tool = t
		delete(args, "tool")
	}
	var data []byte
	total := -1
	for {
		args["offset"] = len(data)
		args["limit"] = 65536
		var c struct {
			SHA256 string `json:"sha256"`
			Offset int    `json:"offset"`
			Total  int    `json:"total_bytes"`
			Bytes  string `json:"content_base64"`
			Next   *int   `json:"next_offset"`
		}
		if err := r.read(ctx, tool, args, &c); err != nil {
			return nil, fmt.Errorf("file %s: %w", label, err)
		}
		b, err := base64.StdEncoding.Strict().DecodeString(c.Bytes)
		if total == -1 {
			total = c.Total
		}
		if err != nil || (c.SHA256 != "" && c.SHA256 != f.SHA256) || c.Offset != len(data) || c.Total != total || len(b) == 0 || len(data)+len(b) > total {
			return nil, fmt.Errorf("file %s: invalid Studio chunk", label)
		}
		data = append(data, b...)
		if c.Next == nil {
			break
		}
		if *c.Next != len(data) {
			return nil, fmt.Errorf("file %s: Studio chunk gap", label)
		}
	}
	if len(data) != total || digest(data) != f.SHA256 {
		return nil, fmt.Errorf("file %s: SHA-256 mismatch", label)
	}
	return data, nil
}

func isTextMediaType(mt string) bool {
	mt = strings.ToLower(strings.TrimSpace(strings.SplitN(mt, ";", 2)[0]))
	return strings.HasPrefix(mt, "text/") || mt == "application/json" || mt == "application/xml"
}

func (r Request) renderQueueItem(ctx context.Context, body *strings.Builder, files map[string][]byte, digests map[string]string) error {
	h, err := r.handoff(ctx)
	if err != nil {
		return err
	}
	seenPictures := map[string]string{}
	addPicture := func(sourceLabel string, f handoffFile) (string, error) {
		name := f.OriginalFilename
		if !component(name) {
			return "", fmt.Errorf("file %q: invalid original_filename", name)
		}
		if prev, dup := seenPictures[name]; dup {
			return "", fmt.Errorf("duplicate picture filename %q shared by %s and %s", name, prev, sourceLabel)
		}
		seenPictures[name] = sourceLabel
		data, err := r.readHandoffFile(ctx, "studio_asset", name, f)
		if err != nil {
			return "", err
		}
		key := filepath.Join("knowledge", "cited", name)
		files[key] = data
		digests[key] = f.SHA256
		return path.Join("cited", name), nil
	}

	if len(h.Screens) > 0 {
		body.WriteString("\n## Screens\n")
		for _, sc := range h.Screens {
			label := sc.Key
			if label != "" && sc.StudyID != "" {
				label = fmt.Sprintf("screen %s (%s)", sc.Key, sc.StudyID)
			} else if label != "" {
				label = fmt.Sprintf("screen %s", sc.Key)
			} else {
				label = fmt.Sprintf("screen %s", sc.StudyID)
			}
			heading := sc.Key
			if heading == "" {
				heading = sc.StudyID
			} else if sc.StudyID != "" {
				heading = fmt.Sprintf("%s (%s)", sc.Key, sc.StudyID)
			}
			if sc.StudyRevision > 0 {
				heading = fmt.Sprintf("%s r%d", heading, sc.StudyRevision)
			}
			fmt.Fprintf(body, "\n### %s\n", heading)
			if sc.Direction != "" {
				fmt.Fprintf(body, "%s\n", sc.Direction)
			}
			if sc.Picture.OriginalFilename != "" || sc.Picture.SHA256 != "" || len(sc.Picture.Read) > 0 {
				rel, err := addPicture(label, sc.Picture)
				if err != nil {
					return err
				}
				fmt.Fprintf(body, "Picture: %s — open this file to inspect it.\n", rel)
			}
		}
	}

	if len(h.Sources) > 0 {
		body.WriteString("\n## Cited sources\n")
		for i, src := range h.Sources {
			if src.OriginalFilename != "" || src.SHA256 != "" || len(src.Read) > 0 {
				srcLabel := fmt.Sprintf("source %s", src.OriginalFilename)
				if src.ID != "" {
					srcLabel = fmt.Sprintf("source %s (%s)", src.ID, src.OriginalFilename)
				}
				rel, err := addPicture(srcLabel, handoffFile{
					OriginalFilename: src.OriginalFilename,
					MediaType:        src.MediaType,
					SHA256:           src.SHA256,
					Read:             src.Read,
				})
				if err != nil {
					return err
				}
				fmt.Fprintf(body, "\n### %s\nImage: %s — open this file to inspect it.\n", src.OriginalFilename, rel)
				continue
			}
			heading := src.Title
			if heading != "" && src.ID != "" {
				heading = fmt.Sprintf("%s (%s)", src.Title, src.ID)
			} else if heading == "" && src.ID != "" {
				heading = src.ID
			} else if heading == "" {
				heading = fmt.Sprintf("Document %d", i+1)
			}
			fmt.Fprintf(body, "\n### %s\n%s\n", heading, src.Body)
		}
	}

	if h.BrandIdentity != nil && len(h.BrandIdentity.Sections) > 0 {
		body.WriteString("\n## Brand identity\n")
		for _, sec := range h.BrandIdentity.Sections {
			fmt.Fprintf(body, "\n### %s\n%s\n", sec.Title, sec.Body)
		}
	}

	if len(h.Brand) > 0 {
		body.WriteString("\n## Brand files\n")
		seenBrand := map[string]struct{}{}
		for _, set := range h.Brand {
			if !component(set.SetID) {
				return fmt.Errorf("brand set %q: invalid set_id", set.SetID)
			}
			for _, bf := range set.Files {
				if !cleanLocalPath(bf.Path) {
					return fmt.Errorf("file %q: invalid brand file path", bf.Path)
				}
				rel := path.Join("brand", set.SetID, bf.Path)
				if _, dup := seenBrand[rel]; dup {
					return fmt.Errorf("duplicate brand file path %q", rel)
				}
				seenBrand[rel] = struct{}{}
				data, err := r.readHandoffFile(ctx, "studio_brand", rel, bf)
				if err != nil {
					return err
				}
				key := filepath.Join("knowledge", "brand", set.SetID, filepath.FromSlash(bf.Path))
				files[key] = data
				digests[key] = bf.SHA256
				if isTextMediaType(bf.MediaType) {
					fmt.Fprintf(body, "\n### %s\n%s\n", rel, string(data))
				} else {
					fmt.Fprintf(body, "\n- %s (%s): open this file to inspect it.\n", rel, bf.MediaType)
				}
			}
		}
	}
	return nil
}
