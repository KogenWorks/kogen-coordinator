package silencing

import (
	"path"
	"regexp"
	"strings"
)

// Permission lets one rule be silenced in one file, or one lint configuration be edited
// (an empty Rule).
type Permission struct {
	Line   int
	Rule   string
	Path   string
	Reason string
}

const commentsRule = "added comments"

// Mistake is a line that starts like a permission and has not its form.
type Mistake struct {
	Line int
	Text string
}

var (
	permissionStart = regexp.MustCompile(`^This change (silences|edits the lint configuration|adds comments)( |$)`)
	silencesLine    = regexp.MustCompile(`^This change silences (\S+) in (\S+): (.*)\.$`)
	editsLine       = regexp.MustCompile(`^This change edits the lint configuration (\S+): (.*)\.$`)
	commentsLine    = regexp.MustCompile(`^This change adds comments in (\S+): (.*)\.$`)
)

// exactFile reports a PATH that is one exact file inside the repository.
func exactFile(p string) bool {
	return p != "" && !strings.ContainsAny(p, `*?[]{}\`) && path.Clean(p) == p && !path.IsAbs(p) &&
		p != "." && p != ".." && !strings.HasPrefix(p, "../")
}

// Permissions reads the permissions of a text, line by line, outside code blocks and HTML
// comments, and returns the lines that start like a permission without its form.
func Permissions(text string) ([]Permission, []Mistake) {
	var perms []Permission
	var mistakes []Mistake
	fence, comment := "", false
	for i, ln := range strings.Split(text, "\n") {
		n := i + 1
		ln = strings.TrimRight(ln, " \t\r")
		trimmed := strings.TrimLeft(ln, " ")
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) && strings.TrimSpace(strings.TrimLeft(trimmed, fence[:1])) == "" {
				fence = ""
			}
			continue
		}
		if len(trimmed) >= 3 && (trimmed[0] == '`' || trimmed[0] == '~') && strings.HasPrefix(trimmed, strings.Repeat(trimmed[:1], 3)) {
			rest := strings.TrimLeft(trimmed, trimmed[:1])
			fence = trimmed[:len(trimmed)-len(rest)]
			continue
		}
		if comment {
			comment = !strings.Contains(ln, "-->")
			continue
		}
		if i := strings.Index(ln, "<!--"); i >= 0 {
			comment = !strings.Contains(ln[i:], "-->")
			continue
		}
		if strings.HasPrefix(ln, "    ") || strings.HasPrefix(ln, "\t") {
			continue
		}
		if !permissionStart.MatchString(trimmed) {
			continue
		}
		if m := silencesLine.FindStringSubmatch(trimmed); m != nil {
			rule := ruleOf(m[1], false)
			if rule != "*" && m[1] != "*" && exactFile(m[2]) && strings.TrimSpace(m[3]) != "" {
				perms = append(perms, Permission{Line: n, Rule: rule, Path: m[2], Reason: strings.TrimSpace(m[3])})
				continue
			}
		} else if m := commentsLine.FindStringSubmatch(trimmed); m != nil {
			if exactFile(m[1]) && strings.TrimSpace(m[2]) != "" {
				perms = append(perms, Permission{Line: n, Rule: commentsRule, Path: m[1], Reason: strings.TrimSpace(m[2])})
				continue
			}
		} else if m := editsLine.FindStringSubmatch(trimmed); m != nil {
			if exactFile(m[1]) && strings.TrimSpace(m[2]) != "" {
				perms = append(perms, Permission{Line: n, Path: m[1], Reason: strings.TrimSpace(m[2])})
				continue
			}
		}
		mistakes = append(mistakes, Mistake{Line: n, Text: ln})
	}
	return perms, mistakes
}
