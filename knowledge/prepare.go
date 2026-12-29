package knowledge

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

type Request struct {
	Root, RunID, Task, Workspace, Product, Repo, Server, Canon, ExpectedDigest, QueueItem string
	Token                                                                                 string `json:"-"`
	Decisions                                                                             []Pin
	Assets                                                                                []Asset
	Resume                                                                                bool
}

type Snapshot struct {
	Digest string `json:"digest"`
}

type record struct {
	Version   int               `json:"version"`
	RunID     string            `json:"run_id"`
	Workspace string            `json:"workspace,omitempty"`
	Product   string            `json:"product,omitempty"`
	Repo      string            `json:"repo,omitempty"`
	Endpoint  string            `json:"endpoint_sha256,omitempty"`
	QueueItem string            `json:"queue_item,omitempty"`
	Task      string            `json:"task_sha256"`
	Decisions []Pin             `json:"decisions,omitempty"`
	Assets    []Asset           `json:"assets,omitempty"`
	Sources   string            `json:"sources_sha256"`
	Rules     string            `json:"rules_sha256,omitempty"`
	Canon     string            `json:"canon_sha256,omitempty"`
	Files     map[string]string `json:"files"`
}

func digest(b []byte) string { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }
func component(s string) bool {
	return filepath.IsLocal(s) && s != "." && s == filepath.Base(s) && !strings.ContainsAny(s, "\\\n\r\x00")
}
func validRepo(s string) bool {
	if !component(s) {
		return false
	}
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func (r Request) checkLocal(ctx context.Context) (string, error) {
	if r.Root == "" || !component(r.RunID) {
		return "", errors.New("knowledge requires checkout and run ID")
	}
	local := filepath.Join(r.Root, ".kogen", "local")
	for _, dir := range []string{filepath.Dir(local), local, filepath.Join(local, "knowledge-snapshots")} {
		fi, e := os.Lstat(dir)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil || !fi.IsDir() {
			return "", errors.New("knowledge requires ordinary local directories")
		}
	}
	ls, e := exec.CommandContext(ctx, "git", "-C", r.Root, "ls-files", "--", ".kogen/local").Output()
	if e != nil || len(ls) > 0 {
		return "", errors.New("knowledge requires an untracked .kogen/local directory")
	}
	for _, p := range []string{".kogen/local/knowledge", ".kogen/local/knowledge-snapshots/" + r.RunID + "/"} {
		if exec.CommandContext(ctx, "git", "-C", r.Root, "check-ignore", "-q", "--", p).Run() != nil {
			return "", errors.New("ignore /.kogen/local/ before preparing knowledge")
		}
	}
	return local, nil
}

func (r Request) render(ctx context.Context) (record, map[string][]byte, error) {
	m := record{Version: 1, RunID: r.RunID, Workspace: r.Workspace, Product: r.Product, Repo: r.Repo, QueueItem: r.QueueItem, Task: digest([]byte(r.Task)), Decisions: r.Decisions, Assets: r.Assets, Files: map[string]string{}}
	if r.Product != "" {
		m.Endpoint = digest([]byte(r.Server))
	}
	inputs, e := r.decisions(ctx)
	if e != nil {
		return m, nil, e
	}
	var body strings.Builder
	if r.Product != "" {
		fmt.Fprintf(&body, "Studio %s/%s. Apply the following approved requirements within this task.\n", r.Workspace, r.Product)
	}
	for _, pin := range r.Decisions {
		d := inputs[pin]
		fmt.Fprintf(&body, "\n## %s (%s r%d)\n%s\n", d.Title, pin.ID, pin.Revision, d.Body)
	}
	files := map[string][]byte{}
	for _, a := range r.Assets {
		b, rights, err := r.asset(ctx, a, inputs)
		if err != nil {
			return m, nil, fmt.Errorf("asset %q: %w", a.Path, err)
		}
		path := filepath.Join("assets", a.SHA256, filepath.Base(a.Path))
		files[path] = b
		fmt.Fprintf(&body, "\nApproved asset under %s r%d: %s\n", a.Approval.ID, a.Approval.Revision, filepath.Join(".kogen", "local", "knowledge-snapshots", r.RunID, path))
		if rights != "" {
			fmt.Fprintf(&body, "Rights and scope: %s\n", rights)
		}
	}
	if r.QueueItem != "" {
		if err := r.renderQueueItem(ctx, &body, files, m.Files); err != nil {
			return m, nil, err
		}
	}
	m.Sources = digest([]byte(body.String()))
	if r.Resume {
		return m, files, nil
	}
	var rulesText string
	if r.Repo != "" {
		rules, err := r.rules(ctx)
		if err != nil {
			return m, nil, err
		}
		hash, err := rulesHash(rules)
		if err != nil {
			return m, nil, err
		}
		m.Rules = hash
		rulesText = formatStudioRules(rules)
	}
	phases := map[string]string{}
	if r.Canon != "" {
		bin, err := exec.LookPath(r.Canon)
		if err != nil {
			return m, nil, errors.New("kogen-canon unavailable")
		}
		data, err := os.ReadFile(bin)
		if err != nil {
			return m, nil, err
		}
		m.Canon = digest(data)
		phases, err = r.canon(ctx, bin, files)
		if err != nil {
			return m, nil, err
		}
	}
	for _, phase := range []string{"shape", "build", "review"} {
		files[filepath.Join("knowledge", phase+".md")] = []byte(body.String() + rulesText + phases[phase])
	}
	for path, b := range files {
		m.Files[path] = digest(b)
	}
	return m, files, nil
}

func (r Request) canon(ctx context.Context, bin string, files map[string][]byte) (map[string]string, error) {
	task, e := os.CreateTemp("", "canon-task-*")
	if e != nil {
		return nil, e
	}
	defer os.Remove(task.Name())
	_, e = task.WriteString(r.Task)
	closeErr := task.Close()
	if e != nil || closeErr != nil {
		return nil, errors.New("cannot stage Canon task")
	}
	phases := map[string]string{}
	for _, phase := range []string{"build", "review"} {
		cmd := exec.CommandContext(ctx, bin, "rules", r.Root, "--phase", phase, "--task", task.Name())
		cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
		out, e := cmd.Output()
		if e != nil {
			return nil, fmt.Errorf("kogen-canon %s rules failed", phase)
		}
		if len(out) > 0 {
			phases[phase] = "\n## Canon guidance\n" + string(out)
		}
	}
	var shape strings.Builder
	for line := range strings.SplitAfterSeq(phases["build"], "\n") {
		if !strings.HasPrefix(line, "Recipe ") && !strings.HasPrefix(line, "Check: ") {
			shape.WriteString(line)
		}
	}
	phases["shape"] = shape.String()
	cmd := exec.CommandContext(ctx, bin, "check", r.Root)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	checks, e := cmd.Output()
	if e != nil && (!isFinding(e) || len(checks) == 0) {
		return nil, errors.New("kogen-canon check failed")
	}
	files[baselinePath] = checks
	summary := baselineSummary(checks)
	for _, phase := range []string{"build", "review"} {
		phases[phase] += summary
	}
	return phases, nil
}

const baselinePath = "knowledge/canon-baseline.txt"

var checkCount = regexp.MustCompile(`^([a-zA-Z0-9_.-]+): ([0-9]+)$`)

func baselineSummary(raw []byte) string {
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	i, total := len(lines), 0
	for i > 0 {
		match := checkCount.FindStringSubmatch(lines[i-1])
		if match == nil {
			break
		}
		n, err := strconv.Atoi(match[2])
		if err != nil {
			break
		}
		total += n
		i--
	}
	status := fmt.Sprintf("Checks run: %d. Findings: %d.", len(lines)-i, total)
	switch {
	case len(raw) == 0:
		status = "No applicable checks ran."
	case i == len(lines) || i != total:
		status = "Counts unavailable. Inspect the full output."
	default:
		status += "\n" + strings.Join(lines[i:], "\n")
	}
	return fmt.Sprintf("\n## Canon baseline before changes\n%s\nFull output: .kogen/local/%s (SHA-256 %s)\n", status, baselinePath, digest(raw))
}

func isFinding(err error) bool { var e *exec.ExitError; return errors.As(err, &e) && e.ExitCode() == 1 }

func Prepare(ctx context.Context, r Request) (Snapshot, error) {
	if r.Resume && r.ExpectedDigest == "" {
		return Snapshot{}, errors.New("resume requires the original knowledge digest")
	}
	if r.Product == "" && r.Workspace == "" {
		if r.Repo != "" || r.QueueItem != "" || len(r.Decisions) > 0 || len(r.Assets) > 0 || r.Server != "" || r.Token != "" {
			return Snapshot{}, errors.New("Studio workspace and product required")
		}
		if r.Canon == "" && !r.Resume && r.ExpectedDigest == "" {
			return Snapshot{}, nil
		}
	} else {
		if r.Product == "" || r.Workspace == "" || strings.TrimSpace(r.Token) == "" {
			return Snapshot{}, errors.New("Studio workspace, product and authentication required")
		}
		if r.Repo != "" && !validRepo(r.Repo) {
			return Snapshot{}, errors.New("invalid Studio repo")
		}
		var err error
		if r.Server, err = endpoint(r.Server); err != nil {
			return Snapshot{}, err
		}
	}
	local, e := r.checkLocal(ctx)
	if e != nil {
		return Snapshot{}, e
	}
	run := filepath.Join(local, "knowledge-snapshots", r.RunID)
	target := filepath.Join("knowledge-snapshots", r.RunID, "knowledge")
	active := filepath.Join(local, "knowledge")
	current, e := os.Readlink(active)
	if e != nil && !os.IsNotExist(e) {
		return Snapshot{}, errors.New("existing knowledge directory is unmanaged")
	}
	if e == nil && current != target {
		return Snapshot{}, errors.New("another knowledge run is active in this checkout")
	}
	if !r.Resume && current != "" {
		return Snapshot{}, errors.New("knowledge run exists, resume with the original request")
	}
	m, files, e := r.render(ctx)
	if e != nil {
		return Snapshot{}, e
	}
	if r.Resume {
		return verify(run, current, target, r, m)
	}
	if _, e = os.Lstat(run); !os.IsNotExist(e) {
		return Snapshot{}, errors.New("knowledge run exists, resume with the original request")
	}
	encoded, e := json.Marshal(m)
	if e != nil {
		return Snapshot{}, e
	}
	snap := Snapshot{Digest: digest(encoded)}
	if r.ExpectedDigest != "" && snap.Digest != r.ExpectedDigest {
		return Snapshot{}, errors.New("knowledge differs from approved digest")
	}
	files["knowledge/manifest.json"] = encoded
	if r.Token != "" {
		for _, b := range files {
			if bytes.Contains(b, []byte(r.Token)) {
				return Snapshot{}, errors.New("Studio credential detected in knowledge")
			}
		}
	}
	if err := os.MkdirAll(filepath.Dir(run), 0700); err != nil {
		return Snapshot{}, err
	}
	stage, e := os.MkdirTemp(filepath.Dir(run), ".knowledge-")
	if e != nil {
		return Snapshot{}, e
	}
	defer os.RemoveAll(stage)
	for name, data := range files {
		path := filepath.Join(stage, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return Snapshot{}, err
		}
		if err := os.WriteFile(path, data, 0400); err != nil {
			return Snapshot{}, err
		}
	}
	if e = os.Rename(stage, run); e != nil {
		return Snapshot{}, e
	}
	if e = os.Symlink(target, active); e != nil {
		return Snapshot{}, e
	}
	return snap, nil
}

func verify(run, current, target string, r Request, want record) (Snapshot, error) {
	if current != target {
		return Snapshot{}, errors.New("knowledge run is not active")
	}
	b, e := plainFile(run, "knowledge/manifest.json")
	if e != nil {
		return Snapshot{}, e
	}
	snap := Snapshot{Digest: digest(b)}
	if r.ExpectedDigest != "" && snap.Digest != r.ExpectedDigest {
		return Snapshot{}, errors.New("knowledge digest changed")
	}
	var stored record
	if json.Unmarshal(b, &stored) != nil {
		return Snapshot{}, errors.New("invalid knowledge manifest")
	}
	if r.Repo != "" {
		if stored.Rules == "" {
			return Snapshot{}, errors.New("knowledge manifest missing rules_sha256")
		}
		want.Rules = stored.Rules
	}
	want.Canon = stored.Canon
	if sum, ok := stored.Files[baselinePath]; ok {
		want.Files[baselinePath] = sum
	}
	for _, phase := range []string{"shape", "build", "review"} {
		name := "knowledge/" + phase + ".md"
		want.Files[name] = stored.Files[name]
	}
	for _, a := range r.Assets {
		want.Files[filepath.Join("assets", a.SHA256, filepath.Base(a.Path))] = a.SHA256
	}
	encoded, _ := json.Marshal(want)
	if !bytes.Equal(encoded, b) {
		return Snapshot{}, errors.New("knowledge inputs changed since intake")
	}
	for path, sum := range want.Files {
		contents, e := plainFile(run, path)
		if e != nil || digest(contents) != sum {
			return Snapshot{}, fmt.Errorf("knowledge file %s missing or changed", path)
		}
	}
	return snap, nil
}

func plainFile(run, name string) ([]byte, error) {
	path := filepath.Join(run, name)
	for p := filepath.Dir(path); p != filepath.Dir(run); p = filepath.Dir(p) {
		fi, e := os.Lstat(p)
		if e != nil || !fi.IsDir() {
			return nil, errors.New("invalid knowledge directory")
		}
	}
	fi, e := os.Lstat(path)
	if e != nil || !fi.Mode().IsRegular() {
		return nil, errors.New("expected regular knowledge file")
	}
	return os.ReadFile(path)
}
