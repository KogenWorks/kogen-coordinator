package knowledge

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// A linked identity is opt-in. Never follow a URL from a decision or document.
// Require both the exact Studio asset link and the same design node as the
// accepted decision. A mention in prose alone does not select any artwork.
func (r Request) checkIdentity(ctx context.Context, a Asset, d decision, assetSources []source) error {
	pin := a.Identity
	invalid := errors.New("identity guide, decision and asset must identify the same approved artwork")
	if pin == nil || !component(pin.ID) || pin.Revision <= 0 || !component(a.AssetID) {
		return invalid
	}
	base := strings.TrimSuffix(r.Server, "/mcp") + "/workspaces/" + url.PathEscape(r.Workspace) + "/projects/" + url.PathEscape(r.Product)
	guide := fmt.Sprintf("%s/documents/%s?revision=%d", base, url.PathEscape(pin.ID), pin.Revision)
	linked, matched := false, false
	for _, s := range d.Sources {
		if s.Reference == guide {
			linked = true
		}
		u, err := url.Parse(s.Reference)
		if err != nil || u.Scheme != "https" || u.Host != "www.figma.com" || !strings.HasPrefix(u.Path, "/design/") || u.Query().Get("node-id") == "" {
			continue
		}
		for _, src := range assetSources {
			if src.Reference == s.Reference {
				matched = true
			}
		}
	}
	if !linked || !matched {
		return invalid
	}
	var v struct {
		Document struct {
			ID, Visibility string
			Workspace      string `json:"workspace_id"`
			Product        string `json:"product_id"`
			Latest         int    `json:"latest_revision"`
			Retirement     any
		}
		Revision struct {
			Revision     int
			Status, Body string
		}
	}
	if err := r.read(ctx, "studio_document", map[string]any{"action": "show", "id": pin.ID, "product_id": r.Product, "revision": pin.Revision}, &v); err != nil {
		return err
	}
	doc, rev := v.Document, v.Revision
	link := fmt.Sprintf("](%s/assets/%s?revision=%d)", base, url.PathEscape(a.AssetID), a.Revision)
	if doc.Workspace != r.Workspace || doc.Product != r.Product || doc.Visibility != "project" || doc.ID != pin.ID || doc.Latest != pin.Revision || doc.Retirement != nil || rev.Revision != pin.Revision || rev.Status != "recorded" || !strings.Contains(rev.Body, link) {
		return invalid
	}
	return nil
}
