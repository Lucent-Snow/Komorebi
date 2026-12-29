//go:build darwin && arm64 && cgo

package playtest

/*
#include <stdlib.h>
#include <sys/clonefile.h>
*/
import "C"

import (
	"errors"
	"unsafe"
)

// Clone each file on the same APFS volume. Never silently fall back to a
// full copy or hard link when the underlying filesystem can't clone it.
func cloneFile(src, dst string) error {
	a, b := C.CString(src), C.CString(dst)
	defer C.free(unsafe.Pointer(a))
	defer C.free(unsafe.Pointer(b))
	if C.clonefile(a, b, C.CLONE_NOFOLLOW|C.CLONE_NOFOLLOW_ANY) != 0 {
		return errors.New("克隆失败，请将仓库与游戏放在同一可写 APFS 卷并检查权限")
	}
	return nil
}
