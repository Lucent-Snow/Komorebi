//go:build !darwin

package gamedir

import "os"

// IsDataless checks a macOS-specific file flag.
func IsDataless(info os.FileInfo) bool { return false }
