package state

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// staleAfter is how old a lock may get before it is considered abandoned
// (e.g. modeswitch was killed mid-switch).
const staleAfter = 10 * time.Minute

// ErrLocked is returned when another modeswitch process is switching.
var ErrLocked = errors.New("another modeswitch is already running")

// Lock takes an exclusive lock next to the state file so two switches can't
// interleave. Call the returned function to release it.
func Lock(statePath string) (func(), error) {
	path := filepath.Join(filepath.Dir(statePath), "modeswitch.lock")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	for attempt := 0; attempt < 2; attempt++ {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprint(f, strconv.Itoa(os.Getpid()))
			f.Close()
			return func() { os.Remove(path) }, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		info, statErr := os.Stat(path)
		if statErr == nil && time.Since(info.ModTime()) > staleAfter {
			os.Remove(path)
			continue
		}
		return nil, fmt.Errorf("%w (lock file: %s; delete it if no switch is in progress)", ErrLocked, path)
	}
	return nil, fmt.Errorf("%w (lock file: %s)", ErrLocked, path)
}
