package contract

import (
	"strings"
	"testing"

	"github.com/KogenAI/kogen-coordinator/git"
	"github.com/KogenAI/kogen-coordinator/silencing"
)

// TestSilencingAPI pins the exported interface of package silencing that kogen-build and
// kogen-shaping call.
func TestSilencingAPI(t *testing.T) {
	var _ func(string, string) []silencing.Marker = silencing.Find
	var _ func(*git.Repo, string, string, silencing.Options) (silencing.Result, error) = silencing.Compare
	var _ func(string) ([]silencing.Permission, []silencing.Mistake) = silencing.Permissions
	_ = silencing.Marker{Line: 0, Tool: "", Rule: "", WholeFile: false, Text: ""}
	_ = silencing.Options{Exclude: []string(nil), Content: map[string]string(nil), Permissions: []silencing.Permission(nil)}
	_ = silencing.Result{Rises: []silencing.Rise(nil), Configs: []silencing.ConfigChange(nil)}
	_ = silencing.Rise{Tool: "", Rule: "", WholeFile: false, Added: 0, Files: []silencing.FileRise(nil)}
	_ = silencing.FileRise{Path: "", Markers: []silencing.Marker(nil)}
	_ = silencing.ConfigChange{Path: "", Change: ""}
	_ = silencing.Permission{Line: 0, Rule: "", Path: "", Reason: ""}
	_ = silencing.Mistake{Line: 0, Text: ""}

	got := silencing.Find("a.ex", "x = 1\n# credo:disable-for-next-line Sample.Check.SampleOne\n")
	if len(got) != 1 || got[0].Line != 2 || got[0].Tool != "credo" || got[0].Rule != "SampleOne" || got[0].WholeFile {
		t.Errorf("Find: got %+v", got)
	}
	perms, mistakes := silencing.Permissions("This change silences SampleOne in lib/a.ex: why.\nThis change silences * in lib/a.ex: all.\n")
	if len(perms) != 1 || perms[0].Rule != "SampleOne" || perms[0].Path != "lib/a.ex" || perms[0].Reason != "why" ||
		len(mistakes) != 1 || mistakes[0].Line != 2 {
		t.Errorf("Permissions: got %+v and %+v", perms, mistakes)
	}
	f := newRepoFx(t)
	f.write(t, "lib/a.ex", "x = 1\n")
	f.git(t, "add", "-A")
	first := strings.TrimSpace(f.git(t, "write-tree"))
	f.write(t, "lib/a.ex", "x = 1\n# credo:disable-for-next-line Sample.Check.SampleOne\n")
	f.git(t, "add", "-A")
	second := strings.TrimSpace(f.git(t, "write-tree"))
	res, err := silencing.Compare(f.Repo, first, second, silencing.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Rises) != 1 || res.Rises[0].Added != 1 || res.Rises[0].Files[0].Path != "lib/a.ex" || res.Rises[0].Files[0].Markers[0].Line != 2 {
		t.Errorf("Compare: got %+v", res)
	}
}
