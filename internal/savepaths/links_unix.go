//go:build unix

package savepaths

import (
	"os"
	"syscall"
)

// singleLink excludes hard links to files outside the selected save tree.
func singleLink(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Nlink == 1
}
