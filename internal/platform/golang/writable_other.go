//go:build !unix

package golang

// writable is not asked where an installer does the installing.
func writable(string) bool { return true }
