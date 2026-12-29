// Package savepaths describes known local save directories shared by the
// launcher and playtest checks. It never searches outside the selected root.
package savepaths

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Lucent-Snow/Komorebi/internal/gamedir"
)

var errUnsafe = errors.New("存档目录不可用，请检查链接、权限和下载状态")

var saveDataDirs = []string{
	"savedata", "savedata_chs", "savedata_cn", "savedata_jp", "savedata_ja",
	"savedata_cht", "savedata_tw", "savedata_zh", "savedata_en",
}

var wineDirs = slices.Concat(saveDataDirs, []string{"saves", "save"})
var freshDirs = slices.Concat(wineDirs, []string{"userdata"})

// EmptyOnFresh applies only when preparing a new copy. Match paths relative
// to the game root, so a similarly named directory under assets is preserved.
// UserData can also hold settings and is not a general backup candidate.
func EmptyOnFresh(rel string) bool {
	name := strings.ToLower(filepath.ToSlash(rel))
	return name == "game/saves" || slices.Contains(freshDirs, name)
}

// CheckEntry guards both game writes during a playtest and reads for a ZIP.
// A regular file with another hard link may also belong to a different root.
func CheckEntry(st os.FileInfo) error {
	if gamedir.IsDataless(st) {
		return errors.New("存档尚未完整下载")
	}
	if !st.IsDir() && (!st.Mode().IsRegular() || !singleLink(st)) {
		return errors.New("存档包含链接或非常规文件")
	}
	return nil
}

// Local returns backup candidates for the selected route, in display order.
func Local(root string, wine bool) ([]string, error) {
	if wine {
		return local(root, wineDirs, true)
	}
	return local(root, saveDataDirs, false)
}

// Playtest checks every location covered by -fresh on both routes. A player
// may switch routes between launches, and UserData can hold more than saves.
func Playtest(root string) ([]string, error) {
	return local(root, freshDirs, true)
}

// Return safe directories and report any unsafe matches so the launcher
// can refuse to start a test copy even when other locations are usable.
func local(root string, names []string, includeGameSaves bool) ([]string, error) {
	if !filepath.IsAbs(root) || filepath.Clean(root) != root {
		return nil, errUnsafe
	}
	st, err := os.Lstat(root)
	if err != nil || !st.IsDir() || gamedir.IsDataless(st) {
		return nil, errUnsafe
	}
	if includeGameSaves {
		names = slices.Concat(names, []string{"game"})
	}
	dirs, err := children(root, names)
	var result []string
	for _, dir := range dirs {
		if strings.EqualFold(filepath.Base(dir), "game") {
			nested, e := children(dir, []string{"saves"})
			if e != nil {
				err = e
			}
			result = append(result, nested...)
		} else {
			result = append(result, dir)
		}
	}
	return result, err
}

// Preserve on-disk spellings. Case-sensitive volumes can have both Save and
// save, while probing aliases one by one on APFS could list a directory twice.
func children(root string, names []string) ([]string, error) {
	f, err := os.Open(root)
	if err != nil {
		return nil, errUnsafe
	}
	defer f.Close()
	// Game directories can contain thousands of unrelated assets. Sort only
	// the candidates and keep at most a batch of directory entries in memory.
	matches := make([][]string, len(names))
	for {
		entries, readErr := f.ReadDir(256)
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, errUnsafe
		}
		for _, d := range entries {
			if d.Type().IsRegular() {
				continue
			}
			i := slices.Index(names, strings.ToLower(d.Name()))
			if i < 0 {
				continue
			}
			st, e := d.Info()
			if e != nil || !st.IsDir() || !d.IsDir() || gamedir.IsDataless(st) {
				err = errUnsafe
				continue
			}
			matches[i] = append(matches[i], filepath.Join(root, d.Name()))
		}
	}
	for _, group := range matches {
		slices.Sort(group)
	}
	return slices.Concat(matches...), err
}

// CheckDestination compares the physical ancestors of the proposed target
// before creating any directories. This also covers aliases on APFS.
func CheckDestination(dest string, roots ...string) error {
	if !filepath.IsAbs(dest) || filepath.Clean(dest) != dest {
		return errors.New("需要有效的目标目录")
	}
	sources := make([]os.FileInfo, 0, len(roots))
	for _, root := range roots {
		if !filepath.IsAbs(root) || filepath.Clean(root) != root {
			return errors.New("需要有效的游戏目录")
		}
		st, err := os.Lstat(root)
		if err != nil || !st.IsDir() || gamedir.IsDataless(st) {
			return errors.New("请选择已完整下载的游戏目录，不可选择链接")
		}
		sources = append(sources, st)
	}
	for {
		real, err := filepath.EvalSymlinks(dest)
		if err == nil {
			dest = real
			break
		}
		if !os.IsNotExist(err) || filepath.Dir(dest) == dest {
			return errors.New("无法定位目标目录")
		}
		dest = filepath.Dir(dest)
	}
	for {
		st, err := os.Stat(dest)
		if err != nil || gamedir.IsDataless(st) {
			return errors.New("无法定位目标目录")
		}
		for _, source := range sources {
			if os.SameFile(source, st) {
				return errors.New("目标目录须位于游戏和存档目录之外")
			}
		}
		if filepath.Dir(dest) == dest {
			return nil
		}
		dest = filepath.Dir(dest)
	}
}
