package main

import (
	"errors"
	"os"
	"syscall"
	"time"
)

// lockFile keeps two runs from syncing at once, such as the startup sync and
// the sync of a game started while it runs. It lives in grout's folder.
const lockFile = ".sync.lock"

// errLocked means another grout-sync held the lock for the whole wait.
var errLocked = errors.New("another sync is running")

// acquireLock takes the sync lock, waiting up to wait for another run to let
// it go. The kernel drops the lock when the process ends, however it ends, so
// a run killed mid-sync never leaves it behind. Call the returned function to
// let it go sooner.
func acquireLock(path string, wait time.Duration) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}

	deadline := time.Now().Add(wait)
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() {
				_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
				_ = f.Close()
			}, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			_ = f.Close()
			return nil, err
		}
		if !time.Now().Before(deadline) {
			_ = f.Close()
			return nil, errLocked
		}
		time.Sleep(200 * time.Millisecond)
	}
}
