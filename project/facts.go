package project

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/KogenAI/kogen-coordinator/durable"
	kgit "github.com/KogenAI/kogen-coordinator/git"
)

// CheckoutFacts identifies one checkout: the physical work tree root, the physical Git
// directory and an opaque id (docs/checkout-facts.md). A linked worktree has its own Git
// directory and so its own id.
type CheckoutFacts struct {
	Root   string `json:"root"`
	GitDir string `json:"git_dir"`
	ID     string `json:"id"`
}

// Checkout returns the facts of the checkout at root: the root and Git directory with
// every symbolic link resolved, and the id, the lowercase hex SHA-256 of the physical Git
// directory's path.
func Checkout(root string) (CheckoutFacts, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return CheckoutFacts{}, err
	}
	physical, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return CheckoutFacts{}, fmt.Errorf("checkout %s: %w", root, err)
	}
	dir, err := kgit.New(physical, nil).GitDir()
	if err != nil {
		return CheckoutFacts{}, fmt.Errorf("checkout %s: %w", root, err)
	}
	gitDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return CheckoutFacts{}, fmt.Errorf("checkout %s: %w", root, err)
	}
	return CheckoutFacts{Root: physical, GitDir: gitDir, ID: checkoutID(gitDir)}, nil
}

func checkoutID(gitDir string) string {
	sum := sha256.Sum256([]byte(gitDir))
	return hex.EncodeToString(sum[:])
}

// packageFacts is `.kogen/local/packages/<slug>.json`.
type packageFacts struct {
	CheckoutID   string   `json:"checkout_id"`
	Paths        []string `json:"paths"`
	SHA256       string   `json:"sha256"`
	PackageState string   `json:"package_state"`
}

// WritePackageFacts records the Intent package's retained static identity in
// `.kogen/local/packages/<slug>.json`, replacing the file atomically: the checkout id, the
// sorted baseline paths, their approval hash and `valid` or `invalid` for whether the
// Intent passes its check. It is read for listing; it never grants approval.
func WritePackageFacts(root, slug string, cfg *Config) error {
	paths, err := Baseline(root, slug, cfg)
	if err != nil {
		return err
	}
	paths = slices.Clone(paths)
	slices.Sort(paths)
	checkout, err := Checkout(root)
	if err != nil {
		return err
	}
	state := "valid"
	if _, _, err := CheckIntent(root, slug, nil); err != nil {
		state = "invalid"
	}
	dir := filepath.Join(root, ".kogen/local/packages")
	if err := os.MkdirAll(dir, 0o777); err != nil {
		return err
	}
	return WriteJSONAtomic(filepath.Join(dir, slug+".json"), packageFacts{
		CheckoutID:   checkout.ID,
		Paths:        paths,
		SHA256:       Hash(root, paths),
		PackageState: state,
	})
}

// WriteJSONAtomic writes the JSON of v and a newline to a temp file with a unique name in
// path's folder, flushes it and renames it over path, so a reader sees the old file or the
// new one, never a torn one, and concurrent writers never share a temp file. The temp file is
// removed on every failure. It is how every `.kogen/local` record is written.
func WriteJSONAtomic(path string, v any) error {
	b, err := EncodeJSON(v)
	if err != nil {
		return err
	}
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return err
	}
	tmp := path + ".tmp-" + hex.EncodeToString(suffix[:])
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := durable.Sync(f); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// EncodeJSON is the compact JSON Kogen's local records use: object keys in byte order, strings
// escaped only for `"`, `\` and control characters, integers and numbers carried as
// json.Number verbatim. Values are nil, bool, string, json.Number, integers, []string, []any,
// map[string]any, map[string]string, []map[string]any, or anything encoding/json can encode
// to those (structs with tags). A string that is not valid UTF-8 is an error.
func EncodeJSON(v any) ([]byte, error) {
	var b bytes.Buffer
	if err := writeJSON(&b, v); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func writeJSON(b *bytes.Buffer, v any) error {
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(x))
	case string:
		return writeJSONString(b, x)
	case json.Number:
		if !validJSONNumber(string(x)) {
			return fmt.Errorf("invalid json.Number %q", string(x))
		}
		b.WriteString(string(x))
	case int:
		b.WriteString(strconv.Itoa(x))
	case int64:
		b.WriteString(strconv.FormatInt(x, 10))
	case []string:
		b.WriteByte('[')
		for i, s := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := writeJSONString(b, s); err != nil {
				return err
			}
		}
		b.WriteByte(']')
	case []any:
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := writeJSON(b, e); err != nil {
				return err
			}
		}
		b.WriteByte(']')
	case []map[string]any:
		items := make([]any, len(x))
		for i, m := range x {
			items[i] = m
		}
		return writeJSON(b, items)
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := writeJSONString(b, k); err != nil {
				return err
			}
			b.WriteByte(':')
			if err := writeJSON(b, x[k]); err != nil {
				return err
			}
		}
		b.WriteByte('}')
	case map[string]string:
		m := make(map[string]any, len(x))
		for k, s := range x {
			m[k] = s
		}
		return writeJSON(b, m)
	default:
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		norm, err := decodeJSON(raw)
		if err != nil {
			return err
		}
		return writeJSON(b, norm)
	}
	return nil
}

// validJSONNumber reports whether s follows the JSON number grammar: an optional minus, an
// integer part of 0 or a nonzero digit and digits, an optional fraction with at least one digit
// and an optional exponent with an optional sign and at least one digit.
func validJSONNumber(s string) bool {
	i := 0
	digits := func() int {
		start := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		return i - start
	}
	if i < len(s) && s[i] == '-' {
		i++
	}
	if i < len(s) && s[i] == '0' {
		i++
	} else if i >= len(s) || s[i] < '1' || s[i] > '9' || digits() == 0 {
		return false
	}
	if i < len(s) && s[i] == '.' {
		i++
		if digits() == 0 {
			return false
		}
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		if digits() == 0 {
			return false
		}
	}
	return i == len(s)
}

func writeJSONString(b *bytes.Buffer, s string) error {
	if !utf8.ValidString(s) {
		return fmt.Errorf("JSON string is not valid UTF-8: %q", s)
	}
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"':
			b.WriteString(`\"`)
		case c == '\\':
			b.WriteString(`\\`)
		case c == '\b':
			b.WriteString(`\b`)
		case c == '\f':
			b.WriteString(`\f`)
		case c == '\n':
			b.WriteString(`\n`)
		case c == '\r':
			b.WriteString(`\r`)
		case c == '\t':
			b.WriteString(`\t`)
		case c < 0x20:
			fmt.Fprintf(b, `\u%04X`, c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return nil
}

// decodeJSON parses one JSON value, keeping numbers as json.Number so that re-encoding
// does not change them.
func decodeJSON(data []byte) (any, error) {
	if !json.Valid(data) {
		return nil, fmt.Errorf("invalid JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return v, nil
}
