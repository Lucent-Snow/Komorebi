// Package steamlib reads installation metadata from an explicitly supplied
// native Steam root. Local manifests do not establish ownership or launchability.
package steamlib

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"golang.org/x/text/unicode/norm"
)

// Install identifies an existing root under steamapps/common.
type Install struct {
	AppID  uint32
	Title  string
	Folder string
}

// Scan returns installations in AppID order, omitting incomplete, unsafe and
// ambiguous entries. steamRoot contains steamapps. No default path is probed.
func Scan(steamRoot string) ([]Install, error) {
	items, err := mountedVolumes().scan(steamRoot)
	if err != nil {
		return nil, err
	}
	out := make([]Install, len(items))
	for i := range items {
		out[i] = items[i].Install
	}
	return out, nil
}

// Lookup requires the exact installed directory, never a basename, child,
// arbitrary symlink or an ID file supplied alongside a game.
func Lookup(steamRoot, gameRoot string) (Install, bool) {
	gameRoot = clean(gameRoot)
	parent := filepath.Dir(gameRoot)
	if clean(steamRoot) == "" || !strings.EqualFold(filepath.Base(parent), "common") ||
		!strings.EqualFold(filepath.Base(filepath.Dir(parent)), "steamapps") {
		return Install{}, false
	}
	v := mountedVolumes()
	// Compare actual directories on both case-sensitive and normalizing volumes.
	selected, ok := v.directory(gameRoot)
	if !ok {
		return Install{}, false
	}
	items, err := v.scan(steamRoot)
	if err != nil {
		return Install{}, false
	}
	for _, item := range items {
		if item.dir == selected {
			return item.Install, true
		}
	}
	return Install{}, false
}

// LookupID rechecks the manifests and returns only a unique installation.
func LookupID(steamRoot string, id uint32) (Install, bool) {
	if id == 0 || id > 0x7fffffff {
		return Install{}, false
	}
	items, err := mountedVolumes().scan(steamRoot)
	if err != nil {
		return Install{}, false
	}
	for _, item := range items {
		if item.AppID == id {
			return item.Install, true
		}
	}
	return Install{}, false
}

type candidate struct {
	Install
	dir fileID
}

type scanState struct {
	volumes
	found    []candidate
	selected string
	entries  int
	bytes    int
}

func (v volumes) scan(steamRoot string) ([]candidate, error) {
	root := clean(steamRoot)
	if root == "" {
		return nil, errUnsafe
	}
	apps := filepath.Join(root, "steamapps")
	if _, ok := v.directory(apps); !ok {
		return nil, errUnsafe
	}
	var libs []*library
	text, err := v.read(filepath.Join(apps, "libraryfolders.vdf"), 2<<20)
	if err == nil {
		var ok bool
		libs, ok = libraries(text)
		if !ok {
			return nil, errUnsafe
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, errUnsafe
	}
	// Older indexes list only additional libraries.
	libs = append(libs, &library{path: root})
	s := scanState{volumes: v}
	seen := map[fileID]bool{}
	for _, lib := range libs {
		path := clean(lib.path)
		if path == "" {
			continue
		}
		apps := filepath.Join(path, "steamapps")
		key, ok := v.directory(apps)
		if !ok || seen[key] {
			continue
		}
		seen[key] = true
		if err := s.collect(apps, key, lib.apps); err != nil {
			return nil, err
		}
	}
	// Do not pick the first match after a failed move or conflicting claims.
	ids, dirs := map[uint32]int{}, map[fileID]int{}
	for _, c := range s.found {
		ids[c.AppID]++
		dirs[c.dir]++
	}
	out := s.found[:0]
	for _, c := range s.found {
		if ids[c.AppID] == 1 && dirs[c.dir] == 1 {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b candidate) int { return int(a.AppID) - int(b.AppID) })
	return out, nil
}

func (s *scanState) collect(apps string, key fileID, index map[uint32]bool) error {
	f, err := os.OpenFile(apps, os.O_RDONLY|openFlags|syscall.O_DIRECTORY, 0)
	if err != nil {
		return errUnsafe
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.IsDir() || identity(st) != key {
		return errUnsafe
	}
	for {
		names, err := f.Readdirnames(128)
		if err == io.EOF {
			return nil
		}
		s.entries += len(names)
		if err != nil || s.entries > 32768 {
			return errUnsafe
		}
		for _, name := range names {
			raw, ok := strings.CutPrefix(name, "appmanifest_")
			if !ok || !strings.HasSuffix(raw, ".acf") {
				continue
			}
			id := appID(strings.TrimSuffix(raw, ".acf"))
			if id == 0 || (index != nil && !index[id]) {
				continue
			}
			text, err := s.read(filepath.Join(apps, name), 256<<10)
			if err != nil {
				continue
			}
			s.bytes += len(text)
			if s.bytes > 32<<20 {
				return errUnsafe
			}
			title, dir, ok := manifest(text, id)
			if !ok {
				continue
			}
			if s.selected != "" && !strings.EqualFold(norm.NFC.String(s.selected), norm.NFC.String(dir)) {
				continue
			}
			folder := filepath.Join(apps, "common", dir)
			if key, ok := s.directory(folder); ok {
				s.found = append(s.found, candidate{Install{id, title, folder}, key})
			}
		}
	}
}

// FromFolder consults only manifests next to this specific common directory.
// Unlike Scan, it never follows library indexes. This also covers a local
// Windows library that has not been added to the Mac client.
func FromFolder(folder string) (Install, bool) {
	folder = clean(folder)
	common := filepath.Dir(folder)
	apps := filepath.Dir(common)
	if folder == "" || !strings.EqualFold(filepath.Base(common), "common") ||
		!strings.EqualFold(filepath.Base(apps), "steamapps") {
		return Install{}, false
	}
	s := scanState{volumes: mountedVolumes(), selected: filepath.Base(folder)}
	key, ok := s.directory(apps)
	if !ok {
		return Install{}, false
	}
	selected, ok := s.directory(folder)
	if !ok || s.collect(apps, key, nil) != nil || len(s.found) != 1 || s.found[0].dir != selected {
		return Install{}, false
	}
	return s.found[0].Install, true
}
