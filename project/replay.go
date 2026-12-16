package project

import (
	"encoding/hex"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KogenAI/kogen-coordinator/durable"
)

// ReplayVersion is the only version of the versioned repository replay contract: the companion
// spec document in the owning Intent directory and the portable evidence manifest both carry it.
// An unknown version is refused, never guessed.
const ReplayVersion = 1

// ReplayManifestName is the evidence manifest's file name inside the retained evidence directory.
const ReplayManifestName = "manifest.json"

// ReplaySpecPath is the version-1 companion document of an Intent, relative to the repository
// root. It is keyed by its repository (the root it lives under) and the Intent slug (its folder).
// Its presence is the sole enrollment signal of a versioned Intent; its absence leaves the legacy
// baseline, approval hash and layout untouched.
func ReplaySpecPath(slug string) string { return IntentDir(slug) + "/replay.json" }

// ReplayObligation is one deliberate replay obligation: a named path (a Quint test) paired with
// the check whose effective command replays it against the candidate.
type ReplayObligation struct {
	Path  string `json:"path"`
	Check string `json:"check"`
}

// ReplaySpec is the versioned declaration: the registered additional inputs and the required
// named paths, independent of what the generator happens to emit.
type ReplaySpec struct {
	Version     int                `json:"version"`
	Slug        string             `json:"slug"`
	Inputs      []string           `json:"inputs"`
	Obligations []ReplayObligation `json:"obligations"`
}

// ReplayRefusal is an ordinary refusal of the replay contract, not a process failure. Subject
// names what the refusal concerns: "Intent", "candidate", "evidence", an offending repository
// path, an obligation's named path, or a check name. Details lists the checks a named-path
// refusal concerns; it is empty for the identity and evidence refusals.
type ReplayRefusal struct {
	Subject string
	Details []string
	Reason  string
}

func (r *ReplayRefusal) Error() string {
	if len(r.Details) > 0 {
		return fmt.Sprintf("replay refused at %s (%s): %s", r.Subject, strings.Join(r.Details, ", "), r.Reason)
	}
	return fmt.Sprintf("replay refused at %s: %s", r.Subject, r.Reason)
}

func replayRefuse(subject, reason string) *ReplayRefusal {
	return &ReplayRefusal{Subject: subject, Reason: reason}
}

func replayRefusePath(path, check, reason string) *ReplayRefusal {
	return &ReplayRefusal{Subject: path, Details: []string{check}, Reason: reason}
}

var sha256HexRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

func isSHA256Hex(s string) bool { return sha256HexRe.MatchString(s) }

// validateReplaySpec checks the declaration's schema and identities. Registered inputs must be
// exact repository-relative slash paths (no traversal, Git metadata or symlink components is
// checked here by path shape; readability is checked at resolution). Obligation paths are named
// tests, not file paths. Duplicate identities and unknown check-name shapes are refused.
func validateReplaySpec(s *ReplaySpec, slug string) error {
	switch {
	case s.Version != ReplayVersion:
		return fmt.Errorf("replay spec: unknown version %d, want %d", s.Version, ReplayVersion)
	case !intentSlugPath(slug) || s.Slug != slug:
		return fmt.Errorf("replay spec: slug %q does not identify the Intent %q", s.Slug, slug)
	case len(s.Obligations) == 0:
		return errors.New("replay spec: at least one named replay obligation is required")
	}
	seenInput := map[string]bool{}
	for _, p := range s.Inputs {
		if !protectedPath(p) {
			return fmt.Errorf("replay spec: input %q is not an exact repository-relative path", p)
		}
		if seenInput[p] {
			return fmt.Errorf("replay spec: input %q is registered twice", p)
		}
		seenInput[p] = true
	}
	seenPath := map[string]bool{}
	for _, ob := range s.Obligations {
		if ob.Path == "" || strings.ContainsAny(ob.Path, "/\\\x00") {
			return fmt.Errorf("replay spec: obligation path %q is not a named test", ob.Path)
		}
		if !checkNameRe.MatchString(ob.Check) {
			return fmt.Errorf("replay spec: obligation check %q is not a check name", ob.Check)
		}
		if seenPath[ob.Path] {
			return fmt.Errorf("replay spec: obligation path %q is declared twice", ob.Path)
		}
		seenPath[ob.Path] = true
	}
	return nil
}

// EncodeReplaySpec validates and encodes the companion document as UTF-8 JSON and a newline.
func EncodeReplaySpec(s ReplaySpec, slug string) ([]byte, error) {
	if err := validateReplaySpec(&s, slug); err != nil {
		return nil, err
	}
	b, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// DecodeReplaySpec reads the companion document strictly: duplicate members, unknown members,
// invalid UTF-8, an unknown version or a foreign slug are refused.
func DecodeReplaySpec(b []byte, slug string) (*ReplaySpec, error) {
	var s ReplaySpec
	if err := json.Unmarshal(b, &s, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("replay spec: %w", err)
	}
	if err := validateReplaySpec(&s, slug); err != nil {
		return nil, err
	}
	return &s, nil
}

// ReadReplaySpec reads the Intent's companion document: nil without error when it is genuinely
// absent, an error when it is present but unsupported, malformed or unreadable. Absence after a
// versioned approval is drift handled by the caller, not legacy compatibility here.
func ReadReplaySpec(root, slug string) (*ReplaySpec, error) {
	p := ReplaySpecPath(slug)
	if _, err := exactRegular(root, p); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("replay spec %s: not an accessible regular file", p)
	}
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
	if err != nil {
		return nil, fmt.Errorf("replay spec %s: %w", p, err)
	}
	return DecodeReplaySpec(b, slug)
}

// ReplayResolution is the resolved versioned (or legacy) Intent: the exact baseline paths, their
// legacy-algorithm hash, the effective checks in committed order, and the spec when enrolled.
type ReplayResolution struct {
	Spec   *ReplaySpec // nil for a legacy Intent without a companion document
	Paths  []string
	Hash   string
	Checks []Check
}

// ResolveReplay resolves the Intent from the original checkout. A legacy Intent keeps the
// existing Baseline order and hash. A versioned Intent adds its registered inputs to the exact
// baseline (the companion document is already an Intent file), validates every registered input
// as a readable regular file component-by-component, and requires each obligation's check to be
// a configured check. A refusal names the offending path or check and supplies no resolution.
func ResolveReplay(root, slug string, cfg *Config) (*ReplayResolution, *ReplayRefusal) {
	spec, err := ReadReplaySpec(root, slug)
	if err != nil {
		return nil, replayRefuse(ReplaySpecPath(slug), err.Error())
	}
	paths, err := Baseline(root, slug, cfg)
	if err != nil {
		return nil, replayRefuse(ConfigPath, err.Error())
	}
	if spec != nil {
		for _, p := range spec.Inputs {
			if _, err := exactRegular(root, p); err != nil {
				return nil, replayRefuse(p, "registered input is not an accessible regular file")
			}
		}
		for _, ob := range spec.Obligations {
			if !hasCheck(cfg.Checks, ob.Check) {
				return nil, replayRefuse(ob.Check, "obligation names a check the project does not configure")
			}
		}
		paths = uniqStrings(append(paths, append([]string{ReplaySpecPath(slug)}, spec.Inputs...)...))
		slices.Sort(paths)
	}
	hash, unreadable := HashWithUnreadable(root, paths)
	if len(unreadable) > 0 {
		return nil, replayRefuse(unreadable[0], "baseline file is unreadable")
	}
	return &ReplayResolution{Spec: spec, Paths: paths, Hash: hash, Checks: slices.Clone(cfg.Checks)}, nil
}

// ReplayRef names a retained artifact by its relative file name and lowercase SHA-256.
type ReplayRef struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
}

// ReplayCheck is one effective check identity: the committed name and the effective command.
type ReplayCheck struct {
	Name string `json:"name"`
	Run  string `json:"run"`
}

// ReplaySource is one exact source input: a baseline path and the digest of its bytes.
type ReplaySource struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// ReplayModel is the declared Quint model verification record, distinct from reachability and
// replay: the model, its invariants, bounds and seed, and the verification status and log.
type ReplayModel struct {
	Path       string    `json:"path"`
	Invariants []string  `json:"invariants"`
	Seed       string    `json:"seed"`
	Samples    string    `json:"samples"`
	Steps      string    `json:"steps"`
	Status     int       `json:"status"`
	Log        ReplayRef `json:"log"`
}

// ReplayWitness is a named reachability witness: the obligation's path and check, the exact ITF
// trace artifact, and the expected observed text (including its terminating newline).
type ReplayWitness struct {
	Path   string    `json:"path"`
	Check  string    `json:"check"`
	Trace  ReplayRef `json:"trace"`
	Expect string    `json:"expect"`
}

// ReplayRecord is one native replay result: the obligation's path and check, the effective
// command run against the candidate, its status and observed output, and whether it matched the
// witness. A real result, not an exit status alone.
type ReplayRecord struct {
	Path     string    `json:"path"`
	Check    string    `json:"check"`
	Command  string    `json:"command"`
	Status   int       `json:"status"`
	Observed string    `json:"observed"`
	Match    bool      `json:"match"`
	Log      ReplayRef `json:"log"`
}

// ReplayTool is the tool and runtime identity that produced the evidence: name, version,
// executable identity and runtime version. Tool drift is not the same proof.
type ReplayTool struct {
	Name       string `json:"name"`
	Version    string `json:"version"`
	Executable string `json:"executable"`
	Runtime    string `json:"runtime"`
}

// ReplayEvidence is the portable version-1 evidence manifest: owner, Intent digest and source
// identities, candidate tree identity, ordered effective checks, and the separate model
// verification, named reachability and native replay records. Artifacts live beside it in the
// retained evidence directory, outside the candidate.
type ReplayEvidence struct {
	Version       int             `json:"version"`
	Owner         string          `json:"owner"`
	Slug          string          `json:"slug"`
	IntentSHA256  string          `json:"intent_sha256"`
	CandidateTree string          `json:"candidate_tree"`
	Checks        []ReplayCheck   `json:"checks"`
	Sources       []ReplaySource  `json:"sources"`
	Model         ReplayModel     `json:"model"`
	Witnesses     []ReplayWitness `json:"witnesses"`
	Replays       []ReplayRecord  `json:"replays"`
	Tool          ReplayTool      `json:"tool"`
}

func validReplayRef(ref ReplayRef) bool {
	return cleanRelative(ref.Name) && !strings.ContainsAny(ref.Name, "\\\x00") && isSHA256Hex(ref.SHA256)
}

// replayRefs lists every artifact reference of the manifest in a stable order.
func replayRefs(e *ReplayEvidence) []ReplayRef {
	refs := []ReplayRef{e.Model.Log}
	for _, w := range e.Witnesses {
		refs = append(refs, w.Trace)
	}
	for _, r := range e.Replays {
		refs = append(refs, r.Log)
	}
	return refs
}

func validateReplayEvidence(e *ReplayEvidence) error {
	switch {
	case e.Version != ReplayVersion:
		return fmt.Errorf("replay evidence: unknown version %d, want %d", e.Version, ReplayVersion)
	case e.Owner == "":
		return errors.New("replay evidence: owner is required")
	case !intentSlugPath(e.Slug):
		return fmt.Errorf("replay evidence: slug %q is not an Intent slug", e.Slug)
	case !isSHA256Hex(e.IntentSHA256):
		return errors.New("replay evidence: intent_sha256 must be a lowercase SHA-256")
	case e.CandidateTree == "":
		return errors.New("replay evidence: candidate_tree is required")
	case e.Tool.Name == "" || e.Tool.Version == "":
		return errors.New("replay evidence: tool identity and version are required")
	}
	seenCheck := map[string]bool{}
	for _, c := range e.Checks {
		if !checkNameRe.MatchString(c.Name) || c.Run == "" || seenCheck[c.Name] {
			return fmt.Errorf("replay evidence: check %q is not a unique named effective check", c.Name)
		}
		seenCheck[c.Name] = true
	}
	seenSource := map[string]bool{}
	for _, s := range e.Sources {
		if !protectedPath(s.Path) || !isSHA256Hex(s.SHA256) || seenSource[s.Path] {
			return fmt.Errorf("replay evidence: source %q is not a unique exact source identity", s.Path)
		}
		seenSource[s.Path] = true
	}
	seenArtifact := map[string]bool{}
	for _, ref := range replayRefs(e) {
		if !validReplayRef(ref) {
			return fmt.Errorf("replay evidence: artifact %q is not a relative name with a lowercase SHA-256", ref.Name)
		}
		if seenArtifact[ref.Name] {
			return fmt.Errorf("replay evidence: artifact %q is referenced twice", ref.Name)
		}
		seenArtifact[ref.Name] = true
	}
	return nil
}

// EncodeReplayEvidence validates and encodes the manifest as UTF-8 JSON and a newline.
func EncodeReplayEvidence(e *ReplayEvidence) ([]byte, error) {
	if err := validateReplayEvidence(e); err != nil {
		return nil, err
	}
	b, err := json.Marshal(e)
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// DecodeReplayEvidence reads the manifest strictly: duplicate or unknown members, invalid UTF-8,
// an unknown version or a malformed reference are refused.
func DecodeReplayEvidence(b []byte) (*ReplayEvidence, error) {
	var e ReplayEvidence
	if err := json.Unmarshal(b, &e, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("replay evidence: %w", err)
	}
	if err := validateReplayEvidence(&e); err != nil {
		return nil, err
	}
	return &e, nil
}

// WriteReplayEvidence persists the manifest and its artifacts into the retained evidence
// directory (outside the candidate), flushing each file to stable storage. Every referenced
// artifact must be supplied; a missing reference is refused.
func WriteReplayEvidence(dir string, e *ReplayEvidence, artifacts map[string][]byte) error {
	b, err := EncodeReplayEvidence(e)
	if err != nil {
		return err
	}
	for _, ref := range replayRefs(e) {
		if _, ok := artifacts[ref.Name]; !ok {
			return fmt.Errorf("replay evidence: referenced artifact %q was not produced", ref.Name)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, data := range artifacts {
		if !cleanRelative(name) {
			return fmt.Errorf("replay evidence: artifact %q is not a relative name", name)
		}
		if err := writeReplayFile(filepath.Join(dir, filepath.FromSlash(name)), data); err != nil {
			return err
		}
	}
	return writeReplayFile(filepath.Join(dir, ReplayManifestName), b)
}

func writeReplayFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := durable.Sync(f); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// ValidateReplayReferences recomputes every referenced artifact's SHA-256 from the retained
// evidence directory and compares it to the manifest. A missing or mismatched artifact refuses
// the evidence; the candidate never supplies its own receipt.
func ValidateReplayReferences(dir string, e *ReplayEvidence) *ReplayRefusal {
	for _, ref := range replayRefs(e) {
		if !cleanRelative(ref.Name) {
			return replayRefuse("evidence", fmt.Sprintf("artifact %q is not a relative name", ref.Name))
		}
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(ref.Name)))
		if err != nil {
			return replayRefuse("evidence", fmt.Sprintf("artifact %q is missing or unreadable", ref.Name))
		}
		if sha256Hex(b) != ref.SHA256 {
			return replayRefuse("evidence", fmt.Sprintf("artifact %q does not match its recorded digest", ref.Name))
		}
	}
	return nil
}

// ExactIntent binds the evidence to the exact resolved Intent digest.
func ExactIntent(e *ReplayEvidence, intentHash string) *ReplayRefusal {
	if e.IntentSHA256 != intentHash {
		return replayRefuse("Intent", "evidence does not match the resolved Intent digest")
	}
	return nil
}

// ExactCandidate binds the evidence to the exact candidate tree identity.
func ExactCandidate(e *ReplayEvidence, tree string) *ReplayRefusal {
	if e.CandidateTree != tree {
		return replayRefuse("candidate", "evidence does not match the candidate tree")
	}
	return nil
}

// ExactChecks binds the evidence to the ordered effective check identities (names and effective
// commands). A same-name override that changes the effective command refuses at that check name.
func ExactChecks(e *ReplayEvidence, checks []Check) *ReplayRefusal {
	n := max(len(e.Checks), len(checks))
	for i := 0; i < n; i++ {
		var en, er, cn, cr string
		if i < len(e.Checks) {
			en, er = e.Checks[i].Name, e.Checks[i].Run
		}
		if i < len(checks) {
			cn, cr = checks[i].Name, checks[i].Run
		}
		if en != cn || er != cr {
			subject := cn
			if subject == "" {
				subject = en
			}
			return replayRefuse(subject, "effective check configuration changed under the same name")
		}
	}
	return nil
}

// WitnessCoverage requires a named reachability witness for every declared obligation, and
// rejects unknown or duplicate witness claims. A missing witness refuses at the named path and
// its check even when every emitted test passed.
func WitnessCoverage(e *ReplayEvidence, spec *ReplaySpec) *ReplayRefusal {
	byPath := map[string]ReplayWitness{}
	for _, w := range e.Witnesses {
		if _, dup := byPath[w.Path]; dup {
			return replayRefusePath(w.Path, w.Check, "witness is claimed twice")
		}
		byPath[w.Path] = w
	}
	for _, ob := range spec.Obligations {
		w, ok := byPath[ob.Path]
		if !ok {
			return replayRefusePath(ob.Path, ob.Check, "required named path has no reachability witness")
		}
		if w.Check != ob.Check {
			return replayRefusePath(ob.Path, ob.Check, "witness is paired with a different check")
		}
	}
	for _, w := range e.Witnesses {
		if !slices.ContainsFunc(spec.Obligations, func(ob ReplayObligation) bool { return ob.Path == w.Path }) {
			return replayRefusePath(w.Path, w.Check, "witness claims an undeclared path")
		}
	}
	return nil
}

// ReplayResults requires a real successful native replay for every declared obligation, with the
// observed result equal to the witness expectation, and rejects unknown or duplicate claims. A
// reachable path with an incorrect real result refuses at the named path and its check.
func ReplayResults(e *ReplayEvidence, spec *ReplaySpec) *ReplayRefusal {
	byPath := map[string]ReplayRecord{}
	for _, r := range e.Replays {
		if _, dup := byPath[r.Path]; dup {
			return replayRefusePath(r.Path, r.Check, "replay is claimed twice")
		}
		byPath[r.Path] = r
	}
	witness := map[string]ReplayWitness{}
	for _, w := range e.Witnesses {
		witness[w.Path] = w
	}
	for _, ob := range spec.Obligations {
		r, ok := byPath[ob.Path]
		if !ok {
			return replayRefusePath(ob.Path, ob.Check, "required named path has no native replay")
		}
		if r.Check != ob.Check {
			return replayRefusePath(ob.Path, ob.Check, "replay is paired with a different check")
		}
		if !r.Match || r.Status != 0 || r.Observed != witness[ob.Path].Expect {
			return replayRefusePath(ob.Path, ob.Check, "native replay result does not match the witness")
		}
	}
	for _, r := range e.Replays {
		if !slices.ContainsFunc(spec.Obligations, func(ob ReplayObligation) bool { return ob.Path == r.Path }) {
			return replayRefusePath(r.Path, r.Check, "replay claims an undeclared path")
		}
	}
	return nil
}

// ResumeReplay is the fresh consumer: it re-resolves the current inputs from the original
// checkout, requires the approval to match, loads and validates the retained evidence, and
// checks the exact Intent, candidate, ordered checks, witness coverage and real replay results.
// The caller supplies the manifest digest from its trusted checkpoint and the current tool identity.
// It reuses the evidence only on an exact match; a missing, mismatched or refused evidence
// preserves the refusal and never advances a resumed run.
func ResumeReplay(root, slug, tree, evidenceDir, checkpointSHA256 string, currentTool ReplayTool, cfg *Config) (*ReplayResolution, *ReplayEvidence, *ReplayRefusal) {
	res, ref := ResolveReplay(root, slug, cfg)
	if ref != nil {
		return nil, nil, ref
	}
	if res.Spec == nil {
		return res, nil, replayRefuse(ReplaySpecPath(slug), "Intent is not enrolled: no versioned replay spec")
	}
	approval, err := ReadApproval(root, slug)
	if err != nil || approval == nil || approval.SHA256 != res.Hash {
		return res, nil, replayRefuse("Intent", "approval does not match the resolved Intent digest")
	}
	manifest, err := os.ReadFile(filepath.Join(evidenceDir, ReplayManifestName))
	if err != nil || !isSHA256Hex(checkpointSHA256) || sha256Hex(manifest) != checkpointSHA256 {
		return res, nil, replayRefuse("evidence", "retained manifest does not match trusted checkpoint")
	}
	e, err := DecodeReplayEvidence(manifest)
	if err != nil {
		return res, nil, replayRefuse("evidence", fmt.Sprintf("retained evidence is missing or malformed: %v", err))
	}
	if currentTool.Name == "" || currentTool.Version == "" || !isSHA256Hex(currentTool.Executable) || currentTool.Runtime == "" || e.Tool != currentTool {
		return res, e, replayRefuse("evidence", "tool identity changed or is incomplete")
	}
	if e.Slug != slug {
		return res, e, replayRefuse("evidence", "evidence records a different Intent")
	}
	if ref := ValidateReplayReferences(evidenceDir, e); ref != nil {
		return res, e, ref
	}
	sourcePaths := make([]string, len(e.Sources))
	for i, s := range e.Sources {
		sourcePaths[i] = s.Path
	}
	slices.Sort(sourcePaths)
	if !slices.Equal(sourcePaths, res.Paths) {
		return res, e, replayRefuse("Intent", "evidence source set does not match the resolved baseline")
	}
	currentSources, err := ReplaySourceDigests(root, res)
	if err != nil {
		return res, e, replayRefuse("Intent", "resolved source is unreadable")
	}
	byPath := make(map[string]string, len(currentSources))
	for _, source := range currentSources {
		byPath[source.Path] = source.SHA256
	}
	for _, source := range e.Sources {
		if byPath[source.Path] != source.SHA256 {
			return res, e, replayRefuse("Intent", "evidence source digest does not match "+source.Path)
		}
	}
	intent, err := LoadIntent(root, slug)
	if err != nil || intent.Model == nil || intent.Model.None {
		return res, e, replayRefuse("Intent", "declared model is missing")
	}
	m := intent.Model
	if e.Model.Status != 0 || e.Model.Path != m.Path || !slices.Equal(e.Model.Invariants, m.Invariants) || e.Model.Seed != m.Seed || e.Model.Samples != m.Samples || e.Model.Steps != m.Steps {
		return res, e, replayRefuse(m.Path, "model verification does not match the declared model")
	}
	if ref := ExactIntent(e, res.Hash); ref != nil {
		return res, e, ref
	}
	if ref := ExactCandidate(e, tree); ref != nil {
		return res, e, ref
	}
	if ref := ExactChecks(e, res.Checks); ref != nil {
		return res, e, ref
	}
	if ref := WitnessCoverage(e, res.Spec); ref != nil {
		return res, e, ref
	}
	if ref := ReplayResults(e, res.Spec); ref != nil {
		return res, e, ref
	}
	return res, e, nil
}

// ReplaySourceDigests records the exact source set of a resolution as per-path digests. Every
// baseline path was readable at resolution; a read failure here is returned, never fabricated.
func ReplaySourceDigests(root string, res *ReplayResolution) ([]ReplaySource, error) {
	out := make([]ReplaySource, 0, len(res.Paths))
	for _, p := range res.Paths {
		sum, err := fileDigest(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil {
			return nil, fmt.Errorf("replay source %s: %w", p, err)
		}
		out = append(out, ReplaySource{Path: p, SHA256: hex.EncodeToString(sum[:])})
	}
	return out, nil
}

// SHA256Hex is the lowercase hex SHA-256 of bytes: the digest identity the replay contract uses
// for source, candidate and artifact references.
func SHA256Hex(b []byte) string { return sha256Hex(b) }
