package steamlib

import (
	"bufio"
	"os"
	"strings"
	"syscall"
)

const openFlags = syscall.O_NONBLOCK | syscall.O_NOFOLLOW

func placeholder(os.FileInfo) bool  { return false }
func systemPath(path string) string { return path }
func mountPath(path string) string  { return strings.ToLower(path) }

// Portable package tests run on Linux. Only consider known local mounts.
func mountedVolumes() volumes {
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return nil
	}
	defer f.Close()
	var v volumes
	s := bufio.NewScanner(f)
	for s.Scan() {
		left, right, ok := strings.Cut(s.Text(), " - ")
		fields := strings.Fields(left)
		if !ok || len(fields) < 5 {
			return nil
		}
		fs, _, _ := strings.Cut(right, " ")
		local := false
		switch fs {
		case "tmpfs", "overlay", "ext2", "ext3", "ext4", "xfs", "btrfs", "zfs", "vfat", "exfat":
			local = true
		}
		path := strings.ReplaceAll(fields[4], "\\040", " ")
		v = append(v, mount{strings.ToLower(path), local})
	}
	if s.Err() != nil {
		return nil
	}
	return v
}
