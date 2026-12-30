package steamlib

import (
	"os"
	"strings"
	"syscall"
)

// Darwin <sys/fcntl.h>, <sys/stat.h> and <sys/mount.h>.
const openFlags = syscall.O_NONBLOCK | 0x20000000 // O_NOFOLLOW_ANY

func placeholder(st os.FileInfo) bool {
	const sfDataless = 0x40000000
	return st.Sys().(*syscall.Stat_t).Flags&sfDataless != 0
}

// Use cached mount records. Probing an arbitrary pathname with statfs first
// could already have contacted a server or triggered an automount.
func mountedVolumes() volumes {
	const (
		nowait      = 0x2
		local       = 0x1000
		automounted = 0x400000
	)
	n, err := syscall.Getfsstat(nil, nowait)
	if err != nil || n <= 0 || n > 4096 {
		return nil
	}
	buf := make([]syscall.Statfs_t, n+1)
	n, err = syscall.Getfsstat(buf, nowait)
	if err != nil || n <= 0 || n >= len(buf) {
		return nil
	}
	// Reject common automounter namespaces even if currently idle.
	v := volumes{{"/network", false}, {"/net", false}, {"/home", false}}
	for i := range buf[:n] {
		fs := &buf[i]
		var name strings.Builder
		for _, b := range fs.Mntonname {
			if b == 0 {
				break
			}
			name.WriteByte(byte(b))
		}
		v = append(v, mount{mountPath(name.String()), fs.Flags&(local|automounted) == local})
	}
	return v
}

// A firmlink may expose the same mount below the data volume.
func mountPath(path string) string {
	path = strings.ToLower(path)
	if strings.HasPrefix(path, "/system/volumes/data/") {
		return strings.TrimPrefix(path, "/system/volumes/data")
	}
	return path
}

// The system aliases for temporary paths are constant. Do not resolve
// arbitrary links supplied by metadata.
func systemPath(path string) string {
	if strings.HasPrefix(path, "/var/") || strings.HasPrefix(path, "/tmp/") {
		return "/private" + path
	}
	return path
}
