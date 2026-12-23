// Package silencing finds the lint silences that a change adds: comments (and Rust attributes)
// that switch a check off, and the lint configurations a change touches. Find reads one file,
// Compare two Git trees, Permissions the sentences that allow a silence.
//
// It does not cover: lint sections in shared manifests such as pyproject.toml or package.json,
// other languages, @dialyzer and @sobelow_skip attributes, and skipped tests.
package silencing
