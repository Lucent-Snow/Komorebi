// Package gamedir finds possible game roots without executing selected files.
package gamedir

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	textnorm "golang.org/x/text/unicode/norm"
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

func localFile(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && IsLocalFile(info)
}

// IsLocalFile checks already obtained metadata without opening the file.
// When links are not allowed the caller should pass the result of Lstat.
func IsLocalFile(info os.FileInfo) bool {
	return info != nil && info.Mode().IsRegular() && !IsDataless(info)
}

func hasExt(p, ext string) bool { return strings.EqualFold(filepath.Ext(p), ext) }
func stem(s string) string      { return strings.TrimSuffix(filepath.Base(s), filepath.Ext(s)) }

// HasHeader refuses links, placeholders and special files before reading.
func HasHeader(p, signature string) bool {
	if !localFile(p) {
		return false
	}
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
	// Only reject these tools by their full stem. A shared prefix is not evidence.
	switch s {
	case "bhvc", "ファイル破損チェックツール", "helper", "helper32", "helper64", "setting", "settings":
		return true
	}
	for _, marker := range []string{
		"unins", "delfile", "setup", "install", "updat", "redist", "config", "crash", "patch",
		"unpack", "extract", "directx", "readme", "launcherhelper", "インストール", "インストーラ",
		"卸载", "卸載", "补丁", "安装", "安裝", "设置", "修复", "解包",
	} {
		if strings.Contains(s, marker) {
			return true
		}
	}
	return false
}

// Prefer an archive pair, using the folder name to break ties. A language
// suffix is weaker evidence than either full match and says nothing about a patch.
func rankExe(path, folder string, archives map[string]string) (int, string) {
	base := strings.ToLower(stem(path))
	name := norm(base)
	archive := archives[name]
	var alias string
	if strings.HasSuffix(base, "_chs") || strings.HasSuffix(base, "_cn") {
		alias = norm(base[:strings.LastIndexByte(base, '_')])
	}
	switch {
	case archive != "" && name == folder:
		return 8, archive
	case archive != "":
		return 7, archive
	case name != "" && name == folder:
		return 6, ""
	case archives[alias] != "":
		return 5, archives[alias]
	case alias != "" && alias == folder:
		return 4, ""
	case name == "game" || name == "start":
		return 3, ""
	case strings.Contains(name, "launcher"):
		return 1, ""
	default:
		return 2, ""
	}
}

// os.ReadDir returns file names in order. Keep the first on equal ranks,
// without sorting executables or comparing every pair of names.
func chooseFiles(folder string, exes, archives []string) (exe, archive string) {
	title := norm(filepath.Base(folder))
	byName := make(map[string]string, len(archives))
	for _, p := range archives {
		if key := norm(stem(p)); key != "" && byName[key] == "" {
			byName[key] = p
		}
	}
	best := 0
	for _, p := range exes {
		if rank, pair := rankExe(p, title, byName); rank > best {
			exe, archive, best = p, pair, rank
		}
	}
	if archive == "" {
		archive = byName[title]
	}
	if archive == "" && len(archives) > 0 {
		archive = archives[0]
	}
	return exe, archive
}

func norm(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '×' {
			return 'x'
		}
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, textnorm.NFKC.String(s))
}

func validExe(path string) bool {
	return hasExt(path, ".exe") && !ignoreExe(path) && HasHeader(path, "MZ")
}

// Inspect checks one directory. A forced executable must also be a valid candidate.
func Inspect(folder, forceExe string) (*Candidate, error) {
	if forceExe != "" && (filepath.Dir(forceExe) != folder || !validExe(forceExe)) {
		return nil, os.ErrInvalid
	}
	g, _, err := inspect(context.Background(), folder, forceExe, "")
	return g, err
}

// Explicit files have already passed the header check. Return the listing on a
// miss so Discover can visit child directories without reading it again.
func inspect(ctx context.Context, folder, forceExe, forceArchive string) (*Candidate, []os.DirEntry, error) {
	info, err := os.Lstat(folder)
	if err != nil {
		return nil, nil, err
	}
	if IsDataless(info) {
		return nil, nil, errors.New("请先将游戏目录下载到本机")
	}
	if !info.IsDir() {
		return nil, nil, os.ErrInvalid
	}
	if hasExt(folder, ".app") && localFile(filepath.Join(folder, "Contents/Info.plist")) {
		return &Candidate{Folder: folder, Application: folder, Mode: mac, Engine: "macOS"}, nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, nil, err
	}
	var archives, exes []string
	if forceArchive != "" {
		archives = append(archives, forceArchive)
	}
	if forceExe != "" {
		exes = append(exes, forceExe)
	}
	var cover, banner string
	for _, item := range entries {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if !item.Type().IsRegular() || strings.HasPrefix(item.Name(), ".") {
			continue
		}
		name := item.Name()
		switch strings.ToLower(filepath.Ext(name)) {
		case ".pfs":
			if forceArchive == "" {
				if path := filepath.Join(folder, name); HasHeader(path, "pf8") {
					archives = append(archives, path)
				}
			}
		case ".exe":
			if forceExe == "" && !ignoreExe(name) {
				if path := filepath.Join(folder, name); HasHeader(path, "MZ") {
					exes = append(exes, path)
				}
			}
		case ".png", ".jpg", ".jpeg", ".webp":
			switch strings.ToLower(stem(name)) {
			case "cover", "poster", "folder", "封面", "library_600x900":
				if path := filepath.Join(folder, name); cover == "" && localFile(path) {
					cover = path
				}
			case "hero", "banner", "background", "library_hero", "横幅", "背景":
				if path := filepath.Join(folder, name); banner == "" && localFile(path) {
					banner = path
				}
			}
		}
	}
	if len(archives) == 0 && len(exes) == 0 {
		return nil, entries, nil
	}
	g := &Candidate{Folder: folder, Cover: cover, Banner: banner, Mode: wine}
	g.Executable, g.Archive = chooseFiles(folder, exes, archives)
	g.Engine = identify(entries, g)
	if g.Archive != "" && forceExe == "" {
		g.Mode = native
	}
	return g, nil, nil
}

type Scan struct {
	Items    []*Candidate
	Skipped  int
	Problems []string
}

// Discover stops at game roots, skips symlinked children and caps the search depth and result count.
func Discover(paths []string) Scan {
	return DiscoverContext(context.Background(), paths)
}

// DiscoverContext checks for cancellation between paths and directory entries.
// It discards the entire batch after any in-flight filesystem call returns.
func DiscoverContext(ctx context.Context, paths []string) Scan {
	var report Scan
	checked := map[string]bool{}
	var walk func(string, int)
	walk = func(path string, depth int) {
		if ctx.Err() != nil {
			return
		}
		if len(checked) >= 600 || len(report.Items) >= 200 {
			report.Skipped++
			return
		}
		folder := path
		var forceExe, forceArchive string
		if depth == 0 && localFile(path) {
			switch {
			case validExe(path):
				forceExe = path
			case hasExt(path, ".pfs") && HasHeader(path, "pf8"):
				forceArchive = path
			default:
				report.Skipped++
				return
			}
			folder = filepath.Dir(path)
		}
		if folder == "" || checked[folder] {
			return
		}
		checked[folder] = true
		g, entries, err := inspect(ctx, folder, forceExe, forceArchive)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			report.Problems = append(report.Problems, err.Error())
			return
		}
		if g != nil {
			report.Items = append(report.Items, g)
			return
		}
		if depth >= 2 || hasExt(folder, ".app") {
			return
		}
		for _, f := range entries {
			if ctx.Err() != nil {
				return
			}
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
		if ctx.Err() != nil {
			break
		}
		walk(canonical(p), 0)
	}
	if ctx.Err() != nil {
		return Scan{}
	}
	return report
}
