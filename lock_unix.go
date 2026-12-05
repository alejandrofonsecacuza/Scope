//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package main

import "syscall"

// lockScope takes an exclusive advisory lock on .scope/lock. The lock is
// released by the returned function, or by the OS if the process dies.
func lockScope() (func(), error) {
	f, err := openLockFile()
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}, nil
}
