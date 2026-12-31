package git

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/KogenAI/kogen-loop/sys"
)

// CommitMessage is the Build's commit message: the Intent title, an empty line, and the
// Kogen-Intent trailer as the only trailer (GIT-5).
func CommitMessage(title, slug string) string { return title + "\n\nKogen-Intent: " + slug + "\n" }

var closesLine = regexp.MustCompile(`^Closes: ([A-Za-z0-9._-]+/[A-Za-z0-9._-]+#[1-9][0-9]*)$`)

func intentPath(slug string) string { return ".kogen/intents/" + slug + "/intent.md" }

func closedIssue(intent string) string {
	lines := strings.Split(intent, "\n")
	for i, line := range lines {
		if line != "## Request" {
			continue
		}
		for _, next := range lines[i+1:] {
			if strings.TrimSpace(next) == "" {
				continue
			}
			if m := closesLine.FindStringSubmatch(next); m != nil {
				return m[1]
			}
			return ""
		}
		return ""
	}
	return ""
}

func messageClosing(title, slug, intent string) string {
	issue := closedIssue(intent)
	if issue == "" {
		return CommitMessage(title, slug)
	}
	return title + "\n\nCloses " + issue + "\n\nKogen-Intent: " + slug + "\n"
}

// CommitSpec describes the one commit of a Build.
type CommitSpec struct {
	Tree        string // the reviewed candidate snapshot
	Start       string // HEAD recorded when the Build started
	Title, Slug string // the Intent's title and slug
	// MessageFile is where the message is written for `git commit -F` (the run's
	// commit-message.txt). Commit creates it private (0600, exclusively), replaces a regular
	// leftover, refuses a symbolic link or other non-regular file before any Git command, and
	// removes it before it returns, whatever the outcome.
	MessageFile string
}

// Commit stages Tree as the user's index, runs a plain `git commit -q -F <message>` and
// checks the result in the repository (GIT-3..6). Kogen adds no signing or hook options
// of its own: the user's identity, hooks and signing apply.
//
// The message file is prepared before any Git command runs: a regular leftover is removed,
// a symbolic link or other non-regular file at the path is refused with a plain error and
// left as it is, and the file is created exclusively with mode 0600. It is removed before
// Commit returns, on every path; the landed message stays readable from the commit.
//
// It returns the new commit id. Failures leave the user's index as the commit left it;
// the caller restores its custody copy:
//
//	environment/commit_failed       git commit exited non-zero (exit 3, Git's output as lines)
//	candidate/hook_changed_commit   the commit's parent, tree, signature or Kogen-Intent
//	                                trailer is not as reviewed (exit 1); the commit has been undone
//	*sys.Interrupted                the caller interrupted; Commit waited for git commit to
//	                                finish and undid the commit if it landed (CLI-7)
func (r *Repo) Commit(s *sys.Session, spec CommitSpec) (string, error) {
	if r.ReadOnly {
		return "", errors.New("git: read-only repository cannot commit")
	}
	if err := errors.Join(checkRev(spec.Tree), checkRev(spec.Start)); err != nil {
		return "", err
	}
	if err := writeMessageFile(spec.MessageFile, func() string { return r.messageFromTree(spec) }); err != nil {
		return "", err
	}
	defer os.Remove(spec.MessageFile)
	if err := r.ReadTree(spec.Tree); err != nil {
		return "", err
	}
	// Attribute the ref update to this invocation, not to a resembling commit or
	// simply to whichever commit happens to occupy HEAD during cleanup.
	action := "kogen-commit-" + rand.Text()
	bound := commitTimeout()
	res, err := runHooked(s, UnsetPrefix()+`GIT_CONFIG_PARAMETERS="${GIT_CONFIG_PARAMETERS:+$GIT_CONFIG_PARAMETERS }'core.logAllRefUpdates'='true'" GIT_REFLOG_ACTION=`+shellQuote(action)+" git commit -q -F "+shellQuote(spec.MessageFile), r.Dir,
		sys.Options{FinishOnInterrupt: true, KillGroupOnExit: true}, bound)
	if err != nil {
		r.undoIfLanded(spec.Start, action)
		return "", err
	}
	if res.TimedOut {
		r.undoIfLanded(spec.Start, action)
		return "", timeoutError([]string{"commit", "-q", "-F", spec.MessageFile}, bound)
	}
	if res.Status != 0 {
		return "", &sys.Error{
			Class: "environment", Reason: "commit_failed", Exit: 3,
			Detail: fmt.Sprintf("git commit failed (status %d); the verified changes are left uncommitted", res.Status),
			Lines:  strings.Split(tailLines(strings.TrimSpace(res.Output), 20), "\n"),
		}
	}
	return r.landed(s, spec)
}

// writeMessageFile creates the commit message file private: a regular leftover is removed, a
// symbolic link or other non-regular file is refused untouched, and the new file is created
// exclusively (which never follows a link) with mode 0600 whatever the umask. A file it
// could not complete is removed.
func writeMessageFile(path string, message func() string) error {
	if info, err := os.Lstat(path); err == nil {
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			return fmt.Errorf("git: refusing the commit message file %s: it is a symbolic link", path)
		case !info.Mode().IsRegular():
			return fmt.Errorf("git: refusing the commit message file %s: it is not a regular file", path)
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	err = f.Chmod(0o600)
	if err == nil {
		_, err = f.WriteString(message())
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}

var gpgsigRE = regexp.MustCompile(`(?m)^gpgsig(-sha256)? `)

// landed reads the commit from the repository. A commit whose parent is not the start
// HEAD, whose tree is not the reviewed one, or that is unsigned although the user's
// configuration signs, is undone (GIT-6). So is a commit whose message does not carry
// exactly one Kogen-Intent trailer with the Build's slug.
func (r *Repo) landed(s *sys.Session, spec CommitSpec) (string, error) {
	head := r.Head()
	if head == "" {
		return "", errors.New("git: HEAD is missing after the commit")
	}
	tree, err := r.Resolve(head + "^{tree}")
	if err != nil {
		return "", r.undoQueryError(spec.Start, head, err)
	}
	parent, err := r.Resolve(head + "^")
	if err != nil {
		return "", r.undoQueryError(spec.Start, head, err)
	}
	cfg, err := r.exec(r.Dir, nil, nil, nil, "config", "--bool", "--get", "commit.gpgsign")
	if err != nil {
		return "", r.undoQueryError(spec.Start, head, err)
	}
	signs := cfg.Status == 0 && cfg.Stdout == "true\n"
	raw, err := r.ok(nil, "cat-file", "commit", head)
	if err != nil {
		return "", r.undoQueryError(spec.Start, head, err)
	}
	if tree != spec.Tree || parent != spec.Start || (signs && !gpgsigRE.MatchString(raw)) {
		if err := r.undo(spec.Start, head); err != nil {
			return "", err
		}
		paths, err := r.Changed(spec.Tree, tree)
		if err != nil {
			return "", err
		}
		if len(paths) == 0 {
			paths = []string{"the commit itself"}
		}
		named := strings.Join(paths[:min(10, len(paths))], ", ")
		if len(paths) > 10 {
			named += fmt.Sprintf(" and %d more", len(paths)-10)
		}
		return "", &sys.Error{
			Class: "candidate", Reason: "hook_changed_commit", Exit: 1,
			Detail: "a commit hook changed " + named + "; the commit was undone and the changes are left in place",
		}
	}
	trailers, err := r.intentTrailers(head)
	if err != nil {
		return "", r.undoQueryError(spec.Start, head, err)
	}
	if detail := trailerProblem(trailers, spec.Slug); detail != "" {
		if err := r.undo(spec.Start, head); err != nil {
			return "", err
		}
		return "", &sys.Error{
			Class: "candidate", Reason: "hook_changed_commit", Exit: 1,
			Detail: "a commit hook changed the commit message: it no longer carries the Intent trailer Kogen-Intent: " +
				spec.Slug + " (" + detail + "); the commit was undone and the changes are left in place",
		}
	}
	// The commit is still ours to undo until every query has completed.
	if err := s.Err(); err != nil {
		if uerr := r.undo(spec.Start, head); uerr != nil {
			return "", errors.Join(err, uerr)
		}
		return "", err
	}
	return head, nil
}

// intentTrailers are the values of the Kogen-Intent trailers Git's trailer parser reports
// for the commit (its final trailer block, key matched case-insensitively), in message order.
// Keys are printed too, so that a trailer with an empty value is still one trailer.
func (r *Repo) intentTrailers(head string) ([]string, error) {
	out, err := r.ok(nil, "log", "-1", "--no-show-signature",
		"--format=%(trailers:key=Kogen-Intent,separator=%x00,key_value_separator=%x01)", head)
	if err != nil {
		return nil, err
	}
	out = strings.TrimSuffix(out, "\n")
	if out == "" {
		return nil, nil
	}
	var values []string
	for _, t := range strings.Split(out, "\x00") {
		_, value, _ := strings.Cut(t, "\x01")
		values = append(values, value)
	}
	return values, nil
}

// trailerProblem is why the trailers are not exactly one Kogen-Intent: slug, or "" when they are.
func trailerProblem(values []string, slug string) string {
	switch {
	case len(values) == 0:
		return "no Kogen-Intent trailer found"
	case len(values) > 1:
		return "duplicate Kogen-Intent trailers: " + strings.Join(values, ", ")
	case values[0] != slug:
		return "found Kogen-Intent: " + values[0]
	}
	return ""
}

// undo moves HEAD back from Kogen's own just-made commit with a compare-and-swap; the
// commit stays in the reflog (GIT-6).
func (r *Repo) undo(start, made string) error {
	if err := errors.Join(checkRev(start), checkRev(made)); err != nil {
		return err
	}
	_, err := r.ok(nil, "update-ref", "-m", "kogen: undo the unverified commit", "HEAD", start, made)
	return err
}

// undoQueryError rolls back a commit that could not be verified, preserving both failures
// and naming the retained commit if the ownership-checked rollback fails.
func (r *Repo) undoQueryError(start, made string, queryErr error) error {
	if err := r.undo(start, made); err != nil {
		return fmt.Errorf("%w; rolling back the commit %s also failed, so it is retained: %w", queryErr, made, err)
	}
	return queryErr
}

// undoIfLanded handles an interrupt during `git commit`, which may still have let the
// commit land (CLI-7). Only this invocation's reflog entry proves ownership; undo's
// expected-old-value check then prevents overwriting an independent ref update.
func (r *Repo) undoIfLanded(start, action string) {
	out, err := r.ok(nil, "reflog", "show", "--format=%H%x00%gs", "HEAD")
	if err != nil {
		return
	}
	for _, entry := range strings.Split(out, "\n") {
		made, subject, _ := strings.Cut(entry, "\x00")
		if strings.HasPrefix(subject, action+": ") {
			r.undo(start, made)
			return
		}
	}
}

func (r *Repo) messageFromTree(spec CommitSpec) string {
	intent, _ := r.Show(spec.Tree, intentPath(spec.Slug))
	return messageClosing(spec.Title, spec.Slug, intent)
}

func (r *Repo) messageFromFolder(title, slug string) string {
	intent, _ := os.ReadFile(filepath.Join(r.Dir, intentPath(slug)))
	return messageClosing(title, slug, string(intent))
}

// CheckCommitMsg runs the user's commit-msg hook (if any) on the message the Build would
// commit, before any model time is spent (AUT-5). A rejecting hook is
// environment/commit_rejected (exit 3) with the last 20 lines of its output.
func (r *Repo) CheckCommitMsg(s *sys.Session, title, slug string) error {
	msg := sys.TmpPath("kogen-commit-msg")
	if err := os.WriteFile(msg, []byte(r.messageFromFolder(title, slug)), 0o600); err != nil {
		return err
	}
	defer os.Remove(msg)
	bound := commitTimeout()
	res, err := runHooked(s, UnsetPrefix()+"git hook run --ignore-missing commit-msg -- "+shellQuote(msg), r.Dir,
		sys.Options{KillGroupOnExit: true}, bound)
	if err != nil {
		return err
	}
	if res.TimedOut {
		return timeoutError([]string{"hook", "run", "--ignore-missing", "commit-msg"}, bound)
	}
	if res.Status != 0 {
		return &sys.Error{
			Class: "environment", Reason: "commit_rejected", Exit: 3,
			Detail: fmt.Sprintf("the commit-msg hook rejects this Intent's commit message (status=%d); change the Intent's title or the hook, then approve again", res.Status),
			Lines:  strings.Split(tailLines(res.Output, 20), "\n"),
		}
	}
	return nil
}

// tailLines is the last n lines of command output.
func tailLines(output string, n int) string {
	lines := strings.Split(strings.TrimRight(output, " \t\r\n\v\f"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// CommitPaths is a plain `git commit` of exactly these paths with the subject as message;
// other staged or unstaged changes and everything in RunsDir stay out (SET-3). On failure the paths are unstaged
// again (`rm --cached` when the repository had no commit) and the error is
// environment/commit_failed (exit 3). It returns the first 8 characters of the new HEAD.
func (r *Repo) CommitPaths(s *sys.Session, subject string, paths []string, hadHead bool) (string, error) {
	if r.ReadOnly {
		return "", errors.New("git: read-only repository cannot commit")
	}
	if _, err := r.ok(nil, append([]string{"add", "--"}, paths...)...); err != nil {
		return "", err
	}
	if _, err := r.ok(nil, "reset", "-q", "--", ":(literal)"+RunsDir); err != nil {
		return "", err
	}
	msg := sys.TmpPath("kogen-init-msg")
	if err := os.WriteFile(msg, []byte(subject+"\n"), 0o600); err != nil {
		return "", err
	}
	defer os.Remove(msg)
	quoted := make([]string, len(paths))
	for i, p := range paths {
		quoted[i] = shellQuote(p)
	}
	bound := commitTimeout()
	res, err := runHooked(s, UnsetPrefix()+"git commit -q -F "+shellQuote(msg)+" -- "+strings.Join(quoted, " ")+" "+shellQuote(excludeRuns), r.Dir,
		sys.Options{KillGroupOnExit: true}, bound)
	if err != nil {
		return "", err
	}
	if res.TimedOut || res.Status != 0 {
		unstage := []string{"rm", "-q", "--cached", "--"}
		if hadHead {
			unstage = []string{"restore", "--staged", "--"}
		}
		r.exec(r.Dir, nil, nil, nil, append(unstage, paths...)...)
		if res.TimedOut {
			return "", timeoutError([]string{"commit", "-q", "-F", msg}, bound)
		}
		return "", &sys.Error{
			Class: "environment", Reason: "commit_failed", Exit: 3,
			Detail: fmt.Sprintf("git commit failed (status %d); the configuration is left uncommitted", res.Status),
			Lines:  strings.Split(tailLines(strings.TrimSpace(res.Output), 20), "\n"),
		}
	}
	head, err := r.okTrim(nil, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return head[:min(8, len(head))], nil
}
