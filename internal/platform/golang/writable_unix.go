//go:build unix

package golang

import "golang.org/x/sys/unix"

// writable reports whether the user may change what a directory holds.
func writable(dir string) bool { return unix.Access(dir, unix.W_OK|unix.X_OK) == nil }
