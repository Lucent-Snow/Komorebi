// Package gamedir finds possible game roots without executing selected files.
package gamedir

import (
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

const (
	native = "core"
	wine   = "wine"
	mac    = "mac"
)

type Candidate struct{ Folder, Executable, Archive, Application, Cover, Banner, Engine, Mode string }

func canonical(path string) string {
	if path == "" {
		return ""
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	return filepath.Clean(abs)
}

func regular(path string) bool   { f, e := os.Stat(path); return e == nil && f.Mode().IsRegular() }
func directory(path string) bool { f, e := os.Stat(path); return e == nil && f.IsDir() }
func suffix(p, s string) bool    { return strings.HasSuffix(strings.ToLower(p), s) }
func stem(s string) string       { return strings.TrimSuffix(filepath.Base(s), filepath.Ext(s)) }
func magic(p, signature string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, len(signature))
	_, err = io.ReadFull(f, b)
	return err == nil && string(b) == signature
}

func ignoreExe(name string) bool {
	s := strings.ToLower(stem(name))
	for _, marker := range []string{"unins", "uninst", "delfile", "setup", "install", "updat", "redist", "config", "crash", "patch", "unpack", "extract", "directx", "dxsetup", "vcredist", "readme", "launcherhelper", "unitycrash", "卸载", "补丁", "安装", "设置", "修复", "解包"} {
		if strings.Contains(s, marker) {
			return true
		}
	}
	return false
}

func scoreExe(path, folder, archive string) int {
	name := norm(stem(path))
	if archive != "" && name == norm(stem(archive)) {
		return 80
	}
	if name == norm(filepath.Base(folder)) {
		return 70
	}
	if name == "game" || name == "start" {
		return 55
	}
	if strings.Contains(name, "launcher") {
		return 10
	}
	return 30
}

func norm(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// Inspect checks one directory. A forced executable must also be a valid candidate.
func Inspect(folder, forceExe string) (*Candidate, error) {
	if forceExe != "" && (filepath.Dir(forceExe) != folder || !suffix(forceExe, ".exe") || ignoreExe(forceExe) || !regular(forceExe) || !magic(forceExe, "MZ")) {
		return nil, os.ErrInvalid
	}

	if suffix(folder, ".app") && regular(filepath.Join(folder, "Contents/Info.plist")) {
		g := &Candidate{}
		g.Folder = folder
		g.Application = folder
		g.Mode = mac
		g.Engine = "macOS"

		return g, nil
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	var archive, cover, banner string
	var archives []string
	var exes []string
	for _, item := range entries {
		if !item.Type().IsRegular() || strings.HasPrefix(item.Name(), ".") {
			continue
		}
		name := strings.ToLower(item.Name())
		p := filepath.Join(folder, item.Name())
		switch {
		case suffix(name, ".pfs") && magic(p, "pf8"):
			archives = append(archives, p)
		case suffix(name, ".exe") && !ignoreExe(name) && magic(p, "MZ"):
			exes = append(exes, p)
		case suffix(name, ".png") || suffix(name, ".jpg") || suffix(name, ".jpeg") || suffix(name, ".webp"):
			switch stem(name) {
			case "cover", "poster", "folder", "封面", "library_600x900":
				if cover == "" {
					cover = p
				}
			case "hero", "banner", "background", "library_hero", "横幅", "背景":
				if banner == "" {
					banner = p
				}
			}
		}
	}
	if len(archives) > 0 {
		archive = archives[0]
	outer:
		for _, p := range archives {
			for _, exe := range exes {
				if norm(stem(p)) == norm(stem(exe)) {
					archive = p
					break outer
				}
			}
		}
	}
	if archive == "" && len(exes) == 0 && forceExe == "" {
		return nil, nil
	}
	sort.SliceStable(exes, func(i, j int) bool { return scoreExe(exes[i], folder, archive) > scoreExe(exes[j], folder, archive) })
	exe := forceExe
	if exe == "" && len(exes) > 0 {
		exe = exes[0]
	}
	g := &Candidate{}
	g.Folder = folder
	g.Executable = exe
	g.Archive = archive
	g.Engine = identify(entries, g)
	g.Cover = cover
	g.Banner = banner

	if archive != "" && forceExe == "" {
		g.Mode = native
	} else {
		g.Mode = wine
	}
	return g, nil
}

type Scan struct {
	Items    []*Candidate
	Skipped  int
	Problems []string
}

// Discover stops at game roots, skips symlinked children and caps the search depth and result count.
func Discover(paths []string) Scan {
	var report Scan
	checked := map[string]bool{}
	var walk func(string, int)
	walk = func(path string, depth int) {
		if len(checked) >= 600 || len(report.Items) >= 200 {
			report.Skipped++
			return
		}
		folder := path
		force := ""
		if regular(path) {
			if suffix(path, ".exe") && !ignoreExe(path) && magic(path, "MZ") {
				force = path
			} else if !suffix(path, ".pfs") || !magic(path, "pf8") {
				report.Skipped++
				return
			}
			folder = filepath.Dir(path)
		}
		if folder == "" || checked[folder] {
			return
		}
		checked[folder] = true
		g, err := Inspect(folder, force)
		if err != nil {
			report.Problems = append(report.Problems, err.Error())
			return
		}
		if g != nil {
			if suffix(path, ".pfs") && magic(path, "pf8") {
				g.Archive = path
				g.Mode = native
			}
			report.Items = append(report.Items, g)
			return
		}
		if depth >= 2 || suffix(folder, ".app") {
			return
		}
		entries, _ := os.ReadDir(folder)
		for _, f := range entries {
			if !f.IsDir() || strings.HasPrefix(f.Name(), ".") {
				continue
			}
			switch strings.ToLower(f.Name()) {
			case "windows", "windowsapps", "program files", "cache", "node_modules", "prefix", "drive_c", "dosdevices", "savedata", "saves", "unix", "system32", "movie", "library", "$recycle.bin":
				continue
			}
			walk(filepath.Join(folder, f.Name()), depth+1)
		}
	}
	for _, p := range paths {
		walk(canonical(p), 0)
	}
	return report
}
