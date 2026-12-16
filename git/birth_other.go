//go:build !linux && !darwin

package git

import (
	"fmt"
	"runtime"
)

func osProcess(int) (procObservation, error) {
	return procObservation{}, fmt.Errorf("no process table source on %s", runtime.GOOS)
}
