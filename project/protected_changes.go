package project

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func protectedChangesPath(slug string) string { return IntentDir(slug) + "/protected-changes.json" }

// ProtectedDiff returns the exact validated protected-changes.json bytes in card order,
// nil when the proposal is absent, or nil and an error when it is refused. Overlay data
// may supply the proposal, but target membership and before bytes come from the original
// checkout: a target is eligible as an ordinary baseline path or as a historical original
// in another Intent's automatic coverage. Reading a proposal does not approve it or change
// either file.
func (i *Intent) ProtectedDiff() ([]byte, error) {
	if i == nil || !intentSlugPath(i.Slug) {
		return nil, errors.New("protected changes: invalid Intent")
	}
	b, info, err := readProtectedDiff(i.Root, i.Slug, i.Overlay)
	if err != nil || b == nil {
		return b, err
	}
	cfg, err := LoadConfig(i.Root)
	if err != nil {
		return nil, errors.New("protected changes: cannot load original project configuration")
	}
	paths, err := ordinaryBaseline(i.Root, i.Slug, cfg)
	if err != nil {
		return nil, errors.New("protected changes: cannot load original baseline")
	}
	if _, err := historicalCoverage(i.Root, i.Slug, paths, b, info); err != nil {
		return nil, err
	}
	return b, nil
}

func intentSlugPath(slug string) bool {
	return protectedPath(slug) && !strings.Contains(slug, "/")
}

func protectedPath(p string) bool {
	return cleanRelative(p) && filepath.IsLocal(p) && !strings.ContainsAny(p, "\\\x00") &&
		!slices.ContainsFunc(strings.Split(p, "/"), func(part string) bool { return strings.EqualFold(part, ".git") })
}

// exactRegular checks each component below the supplied root without following links.
// This walk and the subsequent reads rely on the caller's stable checkout custody.
func exactRegular(root, p string) (fs.FileInfo, error) {
	if !protectedPath(p) {
		return nil, fs.ErrInvalid
	}
	parts := strings.Split(p, "/")
	for n, part := range parts {
		root = filepath.Join(root, part)
		fi, err := os.Lstat(root)
		if err != nil {
			return nil, err
		}
		if n == len(parts)-1 && fi.Mode().IsRegular() {
			return fi, nil
		}
		if n == len(parts)-1 || !fi.IsDir() {
			return nil, fs.ErrInvalid
		}
	}
	return nil, fs.ErrInvalid
}

func readProtectedDiff(root, slug string, overlay map[string][]byte) ([]byte, fs.FileInfo, error) {
	p := protectedChangesPath(slug)
	info, err := exactRegular(root, p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, errors.New("protected changes: proposal is not an accessible regular file")
	}
	if b, ok := overlay[p]; ok {
		return append([]byte{}, b...), info, nil
	}
	if info == nil {
		return nil, nil, nil
	}
	b, err := fetch(root, nil, p)
	if err != nil {
		return nil, nil, errors.New("protected changes: cannot read proposal")
	}
	return b, info, nil
}

func originalBaseline(root, slug string) ([]string, error) {
	cfg, err := LoadConfig(root)
	if err != nil {
		return nil, errors.New("protected changes: cannot load original project configuration")
	}
	paths, err := Baseline(root, slug, cfg)
	if err != nil {
		return nil, errors.New("protected changes: cannot load original baseline")
	}
	return paths, nil
}

type protectedReplacement struct {
	path          string
	before, after [sha256.Size]byte
	original      fs.FileInfo
}

func validateReplacements(root, slug string, paths []string, b []byte, proposal fs.FileInfo) ([]protectedReplacement, error) {
	// JSON v2 rejects duplicate object names, invalid UTF-8 and unpaired surrogates.
	// Pointers distinguish a string (including "") from null or a missing key.
	var rows []map[string]*string
	if err := json.Unmarshal(b, &rows); err != nil || len(rows) == 0 {
		return nil, errors.New("protected changes: expected a nonempty JSON array of replacements with unique string fields")
	}
	var replacements []protectedReplacement
	for n, row := range rows {
		refuse := func(reason string) error { return fmt.Errorf("protected changes: row %d: %s", n+1, reason) }
		path, before, after := row["path"], row["before"], row["after"]
		if len(row) != 3 || path == nil || before == nil || after == nil {
			return nil, refuse("expected path, before and after strings")
		}
		p := *path
		if p == protectedChangesPath(slug) || !slices.Contains(paths, p) {
			return nil, refuse("target is not an eligible original baseline path")
		}
		info, err := exactRegular(root, p)
		if err != nil {
			return nil, refuse("target is not an accessible regular file at that path")
		}
		if (proposal != nil && os.SameFile(proposal, info)) || slices.ContainsFunc(replacements, func(r protectedReplacement) bool {
			return r.path == p || os.SameFile(r.original, info)
		}) {
			return nil, refuse("target duplicates or aliases another file in the proposal")
		}
		old, errOld := base64.StdEncoding.DecodeString(*before)
		newBytes, errNew := base64.StdEncoding.DecodeString(*after)
		if errOld != nil || errNew != nil || base64.StdEncoding.EncodeToString(old) != *before || base64.StdEncoding.EncodeToString(newBytes) != *after {
			return nil, refuse("before and after must be standard padded base64")
		}
		if bytes.Equal(old, newBytes) {
			return nil, refuse("replacement does not change the bytes")
		}
		sum, err := fileDigest(filepath.Join(root, p))
		if err != nil || sum != sha256.Sum256(old) {
			return nil, refuse("before bytes do not match the original file")
		}
		replacements = append(replacements, protectedReplacement{p, sum, sha256.Sum256(newBytes), info})
	}
	return replacements, nil
}

// ValidateProtectedCandidate checks an approval read from root for slug against a stable
// materialized candidate. The original checkout supplies HEAD, receipt, proposal and baseline
// membership. Without a proposal marker, no protected replacement is accepted (a legacy empty
// Base is allowed). This read-only protected-bytes predicate does not replace other Build checks.
func (a *Approval) ValidateProtectedCandidate(root, slug, candidate string) error {
	if a == nil || !intentSlugPath(slug) || a.Slug != slug {
		return errors.New("protected candidate: approval does not identify the requested Intent")
	}
	if _, err := baselineFileDigest(root, IntentMDPath(slug)); err != nil {
		return errors.New("protected candidate: original Intent is missing or unreadable")
	}
	if (a.Base == "" && a.ProtectedDiffSHA256 != "") || (a.Base != "" && a.Base != projectGit(root).Head()) {
		return errors.New("protected candidate: approval base does not match original HEAD")
	}
	paths, err := originalBaseline(root, slug)
	if err != nil {
		return err
	}
	hash, unreadable := candidateBaselineHash(root, paths)
	if len(unreadable) != 0 || hash != a.SHA256 {
		return errors.New("protected candidate: original baseline does not match the approval")
	}
	ref, err := ResolveApproval(root, slug, a)
	if err != nil {
		return err
	}
	if a.ProtectedDiffSHA256 == "" {
		if got, unreadable := candidateBaselineHash(candidate, paths); len(unreadable) != 0 || got != hash {
			return errors.New("protected candidate: candidate baseline does not match the approval")
		}
		return nil
	}
	if ref != nil {
		bound, err := BindSource(root, slug)
		if err != nil {
			return err
		}
		if !ref.Equal(bound) || ref.ContractSHA256 != hash {
			return refuseSource(SourcePath(root, slug))
		}
	}
	b, info, err := readProtectedDiff(root, slug, nil)
	if err != nil {
		return err
	}
	if info == nil || !slices.Contains(paths, protectedChangesPath(slug)) || sha256Hex(b) != a.ProtectedDiffSHA256 {
		return errors.New("protected candidate: original proposal does not match the approval")
	}
	replacements, err := validateReplacements(root, slug, paths, b, info)
	if err != nil {
		return err
	}
	// Translate each checked replacement digest back to its authenticated before
	// digest. All other paths must contribute their ordinary candidate digest.
	approved := make(map[string][sha256.Size]byte, len(replacements))
	var checked []fs.FileInfo
	for _, r := range replacements {
		fi, err := exactRegular(candidate, r.path)
		if err != nil || fi.Mode() != r.original.Mode() || slices.ContainsFunc(checked, func(other fs.FileInfo) bool { return os.SameFile(fi, other) }) {
			return fmt.Errorf("protected candidate: replacement must be a regular file with its original mode at %q", r.path)
		}
		sum, err := fileDigest(filepath.Join(candidate, r.path))
		if err != nil || sum != r.after {
			return fmt.Errorf("protected candidate: replacement bytes do not match at %q", r.path)
		}
		checked = append(checked, fi)
		approved[r.path] = r.before
	}
	got, unreadable := hashPathDigests(paths, func(p string) ([sha256.Size]byte, error) {
		if before, ok := approved[p]; ok {
			return before, nil
		}
		return baselineFileDigest(candidate, p)
	})
	if len(unreadable) != 0 || got != hash {
		return errors.New("protected candidate: other original baseline files do not match")
	}
	return nil
}

func candidateBaselineHash(root string, paths []string) (string, []string) {
	return hashPathDigests(paths, func(p string) ([sha256.Size]byte, error) { return baselineFileDigest(root, p) })
}

func baselineFileDigest(root, p string) ([sha256.Size]byte, error) {
	var zero [sha256.Size]byte
	if !protectedPath(p) {
		return zero, fs.ErrInvalid
	}
	target, err := confinedPath(root, p)
	if err != nil {
		return zero, err
	}
	fi, err := os.Stat(target)
	if err != nil {
		return zero, err
	}
	if !fi.Mode().IsRegular() {
		return zero, fs.ErrInvalid
	}
	return fileDigest(target)
}

// historicalCoverage extends an ordinary baseline with the automatic coverage of the historical
// owners an exact replacement proposal reaches. A target outside the ordinary baseline is eligible
// only as an existing canonical original inside another Intent's directory or exactly listed in
// that Intent's acceptance, with the owner identified by its existing regular intent.md whose Slug
// matches — never by filename resemblance, overlay declarations or candidate configuration. Each
// reached owner contributes its own ordinary coverage once (its other listed steps and Intent
// files included); historical proposals are not followed recursively. The full replacement
// validation then runs against the extended membership, so a malformed, ineligible or stale
// proposal fails closed instead of yielding a partial baseline.
func historicalCoverage(root, slug string, base []string, data []byte, info fs.FileInfo) ([]string, error) {
	var rows []map[string]*string
	if err := json.Unmarshal(data, &rows); err != nil || len(rows) == 0 {
		return nil, errors.New("protected changes: expected a nonempty JSON array of replacements with unique string fields")
	}
	var dirs []fs.DirEntry
	dirsLoaded := false
	var extra []string
	for n, r := range rows {
		pathPtr, beforePtr, afterPtr := r["path"], r["before"], r["after"]
		if len(r) != 3 || pathPtr == nil || beforePtr == nil || afterPtr == nil {
			return nil, fmt.Errorf("protected changes: row %d: expected path, before and after strings", n+1)
		}
		target := *pathPtr
		if slices.Contains(base, target) {
			continue
		}
		if !dirsLoaded {
			var err error
			dirs, err = historicalIntentDirs(root)
			if err != nil {
				return nil, err
			}
			dirsLoaded = true
		}
		for _, d := range dirs {
			owner := d.Name()
			if !d.IsDir() || owner == slug || !intentSlugPath(owner) {
				continue
			}
			if _, err := exactRegular(root, IntentMDPath(owner)); err != nil {
				continue
			}
			intent, err := LoadIntent(root, owner)
			if err != nil || strings.TrimSpace(intent.SlugLine) != owner {
				continue
			}
			if !strings.HasPrefix(target, IntentDir(owner)+"/") && !slices.Contains(intent.Acceptance, target) {
				continue
			}
			files, err := ordinaryBaseline(root, owner, &Config{})
			if err != nil {
				return nil, err
			}
			for _, f := range files {
				if protectedPath(f) && !slices.Contains(base, f) {
					extra = append(extra, f)
				}
			}
		}
		if !slices.Contains(extra, target) {
			return nil, fmt.Errorf("protected changes: row %d: target is not an eligible original baseline path", n+1)
		}
	}
	slices.Sort(extra)
	paths := append(slices.Clone(base), slices.Compact(extra)...)
	if _, err := validateReplacements(root, slug, paths, data, info); err != nil {
		return nil, err
	}
	return paths, nil
}

func historicalIntentDirs(root string) ([]fs.DirEntry, error) {
	kogenDir := filepath.Join(root, ".kogen")
	fi, err := os.Lstat(kogenDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !fi.IsDir() {
		return nil, err
	}
	intentsDir := filepath.Join(kogenDir, "intents")
	fi, err = os.Lstat(intentsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !fi.IsDir() {
		return nil, err
	}
	return os.ReadDir(intentsDir)
}
