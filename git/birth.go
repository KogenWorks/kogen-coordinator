package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// psBound is the wall time of one `ps` fallback run. At the bound the whole process group is
// killed with SIGKILL.
const psBound = 5 * time.Second

var (
	psBoundMu sync.Mutex
	psBoundV  = psBound
)

// overridePSBound is the test seam: until the returned restore is called, the bound of a `ps`
// fallback run is d instead of psBound. restore puts back the value in effect before the call.
func overridePSBound(d time.Duration) (restore func()) {
	psBoundMu.Lock()
	prev := psBoundV
	psBoundV = d
	psBoundMu.Unlock()
	return func() {
		psBoundMu.Lock()
		psBoundV = prev
		psBoundMu.Unlock()
	}
}

func psTimeout() time.Duration {
	psBoundMu.Lock()
	defer psBoundMu.Unlock()
	return psBoundV
}

// psWaitDelay is how long past the kill the wait for the output pipe may last, in case a
// process outside the group still holds it.
const psWaitDelay = time.Second

// procObservation is what the operating system tells about a process: its effective uid, its
// name and its start time in whole seconds since the epoch.
type procObservation struct {
	uid   int
	name  string
	start int64
}

func psFailure(pid int, cause error) error {
	return fmt.Errorf("ps -p %d: %w", pid, cause)
}

// runPS runs `ps -p <pid>` with the given -o columns under LC_ALL=C in its own process group,
// bounded by psBound.
func runPS(pid int, columns ...string) ([]byte, error) {
	args := []string{"-p", strconv.Itoa(pid)}
	for _, c := range columns {
		args = append(args, "-o", c)
	}
	bound := psTimeout()
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ps", args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		killGroup(cmd.Process.Pid)
		return cmd.Process.Kill()
	}
	cmd.WaitDelay = psWaitDelay
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil, fmt.Errorf("ps -p %d timed out after %s", pid, bound)
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			err = errors.New(exit.ProcessState.String())
		}
		return nil, psFailure(pid, err)
	}
	return out.Bytes(), nil
}

// observeProcess reads the uid, name and start time of process pid from the operating system
// and, only when that fails, from `ps -p <pid> -o uid= -o comm= -o lstart=`.
func observeProcess(pid int) (procObservation, error) {
	if o, err := osProcess(pid); err == nil {
		return o, nil
	}
	out, err := runPS(pid, "uid=", "comm=", "lstart=")
	if err != nil {
		return procObservation{}, err
	}
	fields := strings.Fields(string(out))
	if len(fields) < 7 {
		return procObservation{}, psFailure(pid, errors.New("incomplete output"))
	}
	uid, err := strconv.Atoi(fields[0])
	if err != nil {
		return procObservation{}, psFailure(pid, err)
	}
	started, err := time.ParseInLocation("Mon Jan 2 15:04:05 2006", strings.Join(fields[len(fields)-5:], " "), time.Local)
	if err != nil {
		return procObservation{}, psFailure(pid, err)
	}
	return procObservation{uid: uid, name: strings.Join(fields[1:len(fields)-5], " "), start: started.Unix()}, nil
}
