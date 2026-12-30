package main

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Lucent-Snow/Komorebi/internal/savepaths"
)

// Only inspect the launcher's own prefix when the user requests save locations.
// Never walk an entire prefix or read a slot to guess its ownership.
func (r Runtime) saveDirs(g Game) []string {
	dirs := g.saveDirs(g.Mode)
	if g.Mode != wine || g.Folder == "" || g.Alternate != "" || g.Prefix != "" ||
		!suffix(g.Executable, ".exe") || !gameFile(g.Folder, g.Executable) {
		return dirs
	}
	users, err := checkedDir(r.Data, false, "Wine", g.wineEnvironment(), "drive_c", "users")
	if err != nil {
		return dirs
	}
	return append(dirs, roamingSaves(users, stem(g.Executable), g.Brand)...)
}

// An exact executable stem and a save marker are required. Generic launcher
// names cannot identify a title in the shared daily prefix.
func roamingSaves(users, title, brand string) []string {
	if !pathPart(title) || strings.HasPrefix(title, ".") || brand != "" && !pathPart(brand) {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(title)) {
	case "", "game", "start", "main", "launch", "launcher", "krkr", "krkrz", "bgi", "adv", "setup":
		return nil
	}
	var result []string
	for _, name := range childFolders(users, 32) {
		root, err := checkedDir(users, false, name, "AppData", "Roaming")
		if err != nil {
			continue
		}
		vendors := []string{brand}
		if brand == "" {
			vendors = childFolders(root, 192)
		}
		for _, vendor := range vendors {
			path, err := checkedDir(root, false, vendor, title)
			if err != nil {
				continue
			}
			dirs, _ := savepaths.Local(path, false)
			for _, dir := range dirs {
				if hasSaveMarker(dir) {
					result = append(result, dir)
				}
			}
		}
	}
	return result
}

func childFolders(root string, limit int) []string {
	if _, err := checkedDir(root, false); err != nil {
		return nil
	}
	f, err := os.Open(root)
	if err != nil {
		return nil
	}
	defer f.Close()
	entries, err := f.ReadDir(limit + 1)
	if err != nil && err != io.EOF || len(entries) > limit {
		return nil
	}
	var names []string
	for _, d := range entries {
		if d.IsDir() && !strings.HasPrefix(d.Name(), ".") && pathPart(d.Name()) {
			names = append(names, d.Name())
		}
	}
	slices.Sort(names)
	return names
}

func hasSaveMarker(dir string) bool {
	f, err := os.Open(dir)
	if err != nil {
		return false
	}
	defer f.Close()
	entries, err := f.ReadDir(256)
	if err != nil && err != io.EOF {
		return false
	}
	for _, d := range entries {
		if !suffix(d.Name(), ".ksd") || !d.Type().IsRegular() {
			continue
		}
		st, err := d.Info()
		if err == nil && st.Mode().IsRegular() && savepaths.CheckEntry(st) == nil {
			return true
		}
	}
	return false
}

// Show the account and publisher before a user selects a candidate, even
// when there is just one. The menu tooltip also exposes the complete path.
func (r Runtime) roamingLabel(dir string) string {
	wine := filepath.Join(r.Data, "Wine")
	rel, err := filepath.Rel(wine, dir)
	if err != nil || !filepath.IsLocal(rel) {
		return ""
	}
	env, _, _ := strings.Cut(rel, string(filepath.Separator))
	if strings.HasPrefix(env, "steam-") {
		id, err := strconv.ParseUint(strings.TrimPrefix(env, "steam-"), 10, 31)
		if err != nil || id == 0 || env != "steam-"+strconv.FormatUint(id, 10) {
			return ""
		}
		if label := roamingUnder(filepath.Join(wine, env, "drive_c", "users"), dir); label != "" {
			return "Steam " + strings.TrimPrefix(env, "steam-") + " · " + label
		}
	}
	for _, env := range []string{"default", "wow32"} {
		if label := roamingUnder(filepath.Join(r.Data, "Wine", env, "drive_c", "users"), dir); label != "" {
			return label
		}
	}
	return ""
}
func roamingUnder(users, dir string) string {
	rel, err := filepath.Rel(users, dir)
	if err != nil || !filepath.IsLocal(rel) {
		return ""
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) != 6 || parts[1] != "AppData" || parts[2] != "Roaming" {
		return ""
	}
	return "Wine · " + parts[0] + " · " + parts[3] + " · " + parts[5]
}
