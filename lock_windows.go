//go:build windows

package main

import "golang.org/x/sys/windows"

// lockScope takes an exclusive lock on .scope/lock. The lock is released by
// the returned function, or by the OS if the process dies.
func lockScope() (func(), error) {
	f, err := openLockFile()
	if err != nil {
		return nil, err
	}
	h := windows.Handle(f.Fd())
	ol := new(windows.Overlapped)
	if err := windows.LockFileEx(h, windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, ol); err != nil {
		f.Close()
		return nil, err
	}
	return func() {
		_ = windows.UnlockFileEx(h, 0, 1, 0, ol)
		f.Close()
	}, nil
}
