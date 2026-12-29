package gamedir

import (
	"os"
	"syscall"
)

// IsDataless reports whether macOS marks a file or directory as a placeholder.
// Check the metadata before opening a file or listing a directory.
func IsDataless(info os.FileInfo) bool {
	const sfDataless = 0x40000000 // SF_DATALESS in Darwin's <sys/stat.h>
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Flags&sfDataless != 0
}
