//go:build spec

package spec_test

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/KogenAI/kogen-coordinator/git"
	"github.com/KogenAI/kogen-loop/sys"
)

func TestMain(m *testing.M) {
	if path := os.Getenv("KOGEN_SPEC_HOLD_LOCK"); path != "" {
		if res, err := git.NewLock(path).Acquire(); err == nil && res.Status == git.Acquired {
			os.Stdout.WriteString("held\n")
			time.Sleep(time.Minute)
		}
		os.Exit(1)
	}
	os.Exit(m.Run())
}

type repository struct {
	*git.Repo
	env   []string
	start string
	spec  git.CommitSpec
}

func (w *world) gitRun(dir string, env []string, args ...string) string {
	w.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = dir, env
	out, err := cmd.Output()
	if err != nil {
		w.t.Fatalf("git %v: %v", args, err)
	}
	return string(out)
}

func (w *world) newRepository() *repository {
	config := filepath.Join(w.t.TempDir(), "gitconfig")
	hooks := w.t.TempDir()
	w.ok(os.WriteFile(config, []byte("[user]\n\tname = Spec\n\temail = spec@example.invalid\n[commit]\n\tgpgsign = false\n[core]\n\thooksPath = "+hooks+"\n"), 0o600))
	env := append(git.CleanEnv(os.Environ()), "GIT_CONFIG_GLOBAL="+config, "GIT_CONFIG_NOSYSTEM=1")
	w.gitRun(w.root, env, "init", "-q")
	w.write("app.txt", "one\n")
	w.gitRun(w.root, env, "add", ".")
	w.gitRun(w.root, env, "commit", "-qm", "baseline")
	r := &repository{Repo: git.New(w.root, env), env: env}
	r.start = r.Head()
	w.data["repo"], w.data["hooks"] = r, hooks
	return r
}

func (w *world) repo() *repository { return w.data["repo"].(*repository) }

func (w *world) hook(name, body string) {
	w.ok(os.WriteFile(filepath.Join(w.data["hooks"].(string), name), []byte("#!/bin/sh\n"+body+"\n"), 0o755))
}

func (w *world) session() *sys.Session {
	s := sys.NewWith(w.repo().env, w.root)
	s.Stderr = &strings.Builder{}
	return s
}

func (w *world) lockPath() string { return git.BuildLockPath(w.root) }

func (w *world) acquire(l *git.Lock) git.LockResult {
	res, err := l.Acquire()
	w.ok(err)
	w.t.Cleanup(l.Release)
	return res
}

func (w *world) free() {
	w.t.Helper()
	res := w.acquire(git.NewLock(w.lockPath()))
	w.data["result"] = res
	if res.Status == git.Held {
		w.t.Fatalf("the lock is held by %s", res.PID)
	}
}

func init() {
	bind(`a lock held by this process`, func(w *world, _ []string) {
		l := git.NewLock(w.lockPath())
		w.equal("status", w.acquire(l).Status, git.Acquired)
		w.data["lock"] = l
	})
	bind(`a second owner acquires it`, func(w *world, _ []string) {
		second := git.NewLock(w.lockPath())
		w.data["second"], w.data["result"] = second, w.acquire(second)
	})
	bind(`the second owner is told it is held by this process`, func(w *world, _ []string) {
		res := w.data["result"].(git.LockResult)
		w.equal("status", res.Status, git.Held)
		w.equal("pid", res.PID, strconv.Itoa(os.Getpid()))
	})
	bind(`releasing the second owner leaves the lock held`, func(w *world, _ []string) {
		w.data["second"].(*git.Lock).Release()
		held, err := git.NewLock(w.lockPath()).Held()
		w.ok(err)
		w.equal("held", held, true)
	})
	bind(`the owner releases it`, func(w *world, _ []string) { w.data["lock"].(*git.Lock).Release() })
	bind(`a new owner acquires it`, func(w *world, _ []string) { w.free() })
	bind(`a free lock path with no file`, func(*world, []string) {})
	bind(`someone asks whether it is held`, func(w *world, _ []string) {
		held, err := git.NewLock(w.lockPath()).Held()
		w.ok(err)
		w.data["held"] = held
	})
	bind(`it is not held and a new owner acquires it`, func(w *world, _ []string) {
		w.equal("held", w.data["held"], false)
		w.free()
	})
	bind(`asking about a held lock leaves it held`, func(w *world, _ []string) {
		path := filepath.Join(w.root, "other.lock")
		w.acquire(git.NewLock(path))
		for range 2 {
			held, err := git.NewLock(path).Held()
			w.ok(err)
			w.equal("held", held, true)
		}
		w.equal("status", w.acquire(git.NewLock(path)).Status, git.Held)
	})
	bind(`a lock held by another process`, func(w *world, _ []string) {
		exe, err := os.Executable()
		w.ok(err)
		cmd := exec.Command(exe)
		cmd.Env = append(os.Environ(), "KOGEN_SPEC_HOLD_LOCK="+w.lockPath())
		out, err := cmd.StdoutPipe()
		w.ok(err)
		w.ok(cmd.Start())
		w.t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
		line, err := bufio.NewReader(out).ReadString('\n')
		w.ok(err)
		w.equal("child", line, "held\n")
		w.equal("status", w.acquire(git.NewLock(w.lockPath())).Status, git.Held)
		w.data["child"] = cmd
	})
	bind(`that process is killed`, func(w *world, _ []string) {
		cmd := w.data["child"].(*exec.Cmd)
		w.ok(cmd.Process.Kill())
		cmd.Wait()
	})
	bind(`a pid file of a process that has ended`, func(w *world, _ []string) {
		cmd := exec.Command("true")
		w.ok(cmd.Run())
		w.write(".kogen/local/build.lock", strconv.Itoa(cmd.Process.Pid)+"\n")
	})
	bind(`the lock is taken as a removed stale lock`, func(w *world, _ []string) {
		w.equal("status", w.data["result"].(git.LockResult).Status, git.RemovedStale)
	})
	bind(`a repository whose Build lock is held`, func(w *world, _ []string) { w.acquire(git.NewLock(w.lockPath())) })
	bind(`a Build acquires it`, func(w *world, _ []string) {
		_, w.err = git.AcquireBuild(w.root, sys.NewWith(os.Environ(), w.root))
	})
	bind(`the refusal is "(.*)"`, func(w *world, a []string) { w.errorIs(a[0]) })

	bind(`a repository with a reviewed candidate`, func(w *world, _ []string) {
		r := w.newRepository()
		w.write("app.txt", "two\n")
		tree, err := r.Tree(r.start, nil)
		w.ok(err)
		r.spec = git.CommitSpec{Tree: tree, Start: r.start, Title: "Add the app", Slug: "add-app", MessageFile: filepath.Join(w.t.TempDir(), "message")}
	})
	bind(`a "([a-z-]+)" hook that runs "(.*)"`, func(w *world, a []string) {
		w.hook(a[0], strings.ReplaceAll(a[1], `\"`, `"`))
	})
	bind(`a "pre-commit" hook that records the message file mode`, func(w *world, _ []string) {
		mode := filepath.Join(w.t.TempDir(), "mode")
		w.data["mode"] = mode
		path := w.repo().spec.MessageFile
		w.hook("pre-commit", `{ stat -c %a '`+path+`' 2>/dev/null || stat -f %Lp '`+path+`'; } > '`+mode+`'`)
	})
	bind(`the message file path is a symbolic link`, func(w *world, _ []string) {
		target := filepath.Join(w.t.TempDir(), "target")
		w.ok(os.WriteFile(target, []byte("keep"), 0o644))
		w.ok(os.Symlink(target, w.repo().spec.MessageFile))
		w.data["target"] = target
	})
	bind(`a commit bound of (\d+) second`, func(w *world, a []string) {
		n, err := strconv.Atoi(a[0])
		w.ok(err)
		w.t.Cleanup(git.OverrideTimeouts(git.CommandTimeout, time.Duration(n)*time.Second))
	})
	bind(`the candidate is committed`, func(w *world, _ []string) {
		began := time.Now()
		w.data["head"], w.err = w.repo().Commit(w.session(), w.repo().spec)
		w.data["took"] = time.Since(began)
	})
	bind(`HEAD holds the reviewed tree on the start commit`, func(w *world, _ []string) {
		w.ok(w.err)
		r := w.repo()
		w.equal("returned commit", w.data["head"], r.Head())
		w.equal("tree and parent", w.gitRun(w.root, r.env, "log", "-1", "--format=%T %P"), r.spec.Tree+" "+r.start+"\n")
	})
	bind(`the message is the title and one "(.*)" trailer`, func(w *world, a []string) {
		w.equal("message", w.gitRun(w.root, w.repo().env, "log", "-1", "--format=%B"), "Add the app\n\n"+a[0]+": add-app\n\n")
	})
	bind(`the error is "(.*)"`, func(w *world, a []string) { w.errorIs(a[0]) })
	bind(`HEAD is the start commit`, func(w *world, _ []string) { w.equal("HEAD", w.repo().Head(), w.repo().start) })
	bind(`the recorded mode is "(.*)" and the message file is gone`, func(w *world, a []string) {
		w.ok(w.err)
		b, err := os.ReadFile(w.data["mode"].(string))
		w.ok(err)
		w.equal("mode", strings.TrimSpace(string(b)), a[0])
		_, err = os.Lstat(w.repo().spec.MessageFile)
		w.equal("message file gone", errors.Is(err, os.ErrNotExist), true)
	})
	bind(`the commit fails and the link and its target are untouched`, func(w *world, _ []string) {
		if w.err == nil {
			w.t.Fatal("the commit succeeded")
		}
		link, err := os.Readlink(w.repo().spec.MessageFile)
		w.ok(err)
		w.equal("link", link, w.data["target"])
		b, err := os.ReadFile(link)
		w.ok(err)
		w.equal("target", string(b), "keep")
	})
	bind(`the commit message is checked`, func(w *world, _ []string) {
		w.err = w.repo().CheckCommitMsg(w.session(), "Add the app", "add-app")
	})
	bind(`the commit fails with a timeout within (\d+) seconds`, func(w *world, a []string) {
		var timeout *git.TimeoutError
		if !errors.As(w.err, &timeout) {
			w.t.Fatalf("got %v", w.err)
		}
		n, err := strconv.Atoi(a[0])
		w.ok(err)
		if w.data["took"].(time.Duration) > time.Duration(n)*time.Second {
			w.t.Fatalf("took %v", w.data["took"])
		}
	})
}
