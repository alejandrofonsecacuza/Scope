//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly || windows)

package main

// lockScope is a no-op on platforms without a supported file-locking API;
// writes are still atomic, but concurrent writers may lose updates.
func lockScope() (func(), error) {
	return func() {}, nil
}
