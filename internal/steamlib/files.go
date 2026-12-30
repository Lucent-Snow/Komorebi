package steamlib

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode"
)

var errUnsafe = errors.New("Steam 库位置不可用或清单无效")

type mount struct {
	path  string
	local bool
}
type volumes []mount

func (v volumes) allows(path string) bool {
	path = mountPath(path)
	external := strings.HasPrefix(path, "/volumes/")
	found := false
	for _, m := range v {
		rest, prefix := strings.CutPrefix(path, m.path)
		if m.path == "/" || (prefix && (rest == "" || rest[0] == '/')) {
			if !m.local {
				return false
			}
			if !external || strings.HasPrefix(m.path, "/volumes/") {
				found = true
			}
		}
	}
	return found
}

func clean(path string) string {
	path = strings.TrimSuffix(path, "/")
	if !filepath.IsAbs(path) || path == "/" || filepath.Clean(path) != path || len(path) > 4096 ||
		strings.ContainsAny(path, "\\:") || strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return ""
	}
	return systemPath(path)
}

type fileID struct{ dev, ino uint64 }

func identity(st os.FileInfo) fileID {
	s := st.Sys().(*syscall.Stat_t)
	return fileID{uint64(s.Dev), uint64(s.Ino)}
}

// Check every ancestor of a library and the selected folder, before listing
// any directory. Inside steamapps only fixed names or single components are used.
func (v volumes) directory(path string) (fileID, bool) {
	if path == "" || !v.allows(path) {
		return fileID{}, false
	}
	var st os.FileInfo
	for i := 1; i <= len(path); i++ {
		if i == len(path) || path[i] == '/' {
			var err error
			st, err = os.Lstat(path[:i])
			if err != nil || !st.IsDir() || placeholder(st) {
				return fileID{}, false
			}
		}
	}
	return identity(st), true
}

func (v volumes) read(path string, limit int64) (string, error) {
	if !v.allows(path) {
		return "", errUnsafe
	}
	st, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() || st.Size() > limit || placeholder(st) || st.Sys().(*syscall.Stat_t).Nlink != 1 {
		return "", errUnsafe
	}
	f, err := os.OpenFile(path, os.O_RDONLY|openFlags, 0)
	if err != nil {
		return "", errUnsafe
	}
	defer f.Close()
	now, err := f.Stat()
	if err != nil || !os.SameFile(st, now) || !now.Mode().IsRegular() || now.Sys().(*syscall.Stat_t).Nlink != 1 {
		return "", errUnsafe
	}
	data, err := io.ReadAll(io.LimitReader(f, st.Size()+1))
	if err != nil || int64(len(data)) != st.Size() {
		return "", errUnsafe
	}
	return string(data), nil
}
