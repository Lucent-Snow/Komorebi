package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Lucent-Snow/Komorebi/internal/gamedir"
	"github.com/Lucent-Snow/Komorebi/internal/steamlib"
)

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

func sameFile(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

func regular(path string) bool   { f, e := os.Stat(path); return e == nil && gamedir.IsLocalFile(f) }
func directory(path string) bool { f, e := os.Stat(path); return e == nil && f.IsDir() }
func program(path string) bool {
	f, e := os.Stat(path)
	return e == nil && gamedir.IsLocalFile(f) && f.Mode().Perm()&0111 != 0
}

func suffix(p, s string) bool { return strings.HasSuffix(strings.ToLower(p), s) }
func stem(s string) string    { return strings.TrimSuffix(filepath.Base(s), filepath.Ext(s)) }

func (g *Game) wineFolder() string {
	if g.Alternate != "" {
		return g.Alternate
	}
	return g.Folder
}

func (g *Game) files() bool { return g.fileTarget().exists() }

// Removing a folder association never removes games or saves. A separately
// installed compatibility environment can be reused when the original returns.
func (g *Game) detach() {
	g.Folder, g.Archive, g.ExtraArchive, g.Application, g.Executable = "", "", "", "", ""
	g.Mode, g.Engine, g.Probe = "", "", ""
	g.SteamAppID = 0
}

func (g *Game) choices() []string {
	if g.Folder == "" {
		return nil
	}
	var result []string
	if g.Archive != "" {
		result = append(result, native)
	}
	if g.Executable != "" {
		result = append(result, wine)
	}
	if g.Application != "" {
		result = append(result, mac)
	}
	return result
}

func fromCandidate(c *gamedir.Candidate) *Game {
	if c == nil {
		return nil
	}
	g := newGame(match(stem(c.Application), stem(c.Archive), stem(c.Executable), filepath.Base(c.Folder)))
	g.Folder, g.Executable, g.Archive, g.Application = c.Folder, c.Executable, c.Archive, c.Application
	g.Engine, g.Cover, g.Banner, g.Mode = c.Engine, c.Cover, c.Banner, c.Mode
	if g.Title == "" {
		g.Title = filepath.Base(c.Folder)
		if c.Application != "" {
			g.Title = stem(c.Application)
		}
	}
	return g
}

func inspect(folder, forceExe string) (*Game, error) {
	c, err := gamedir.Inspect(folder, forceExe)
	return fromCandidate(c), err
}

type Scan struct {
	Items    []*Game
	Skipped  int
	Problems []string
}

func discover(paths []string) Scan {
	return discoverContext(context.Background(), paths)
}

func discoverContext(ctx context.Context, paths []string) Scan {
	s := gamedir.DiscoverContext(ctx, paths)
	out := Scan{Skipped: s.Skipped, Problems: s.Problems}
	for _, c := range s.Items {
		if ctx.Err() != nil {
			return Scan{}
		}
		g := fromCandidate(c)
		// Only consult sibling manifests for a single explicitly selected game.
		if len(paths) == 1 && len(s.Items) == 1 && g.ArtID == "" && g.Title == filepath.Base(g.Folder) {
			if item, ok := steamlib.FromFolder(paths[0]); ok && item.Title != "" && sameFile(item.Folder, g.Folder) {
				g.Title = item.Title
			}
		}
		out.Items = append(out.Items, g)
	}
	return out
}

// A batch of discovered games sees the same shelf paths many times. Keep
// both hits and misses only for that merge. Single imports use the live checks.
type importFolders map[string]folderIdentity

type folderIdentity struct {
	clean string
	info  os.FileInfo
}

func (folders importFolders) lookup(path string) folderIdentity {
	f, ok := folders[path]
	if !ok {
		f.clean = filepath.Clean(path)
		f.info, _ = os.Stat(path)
		folders[path] = f
	}
	return f
}

func (folders importFolders) same(a, b string) bool {
	if folders == nil {
		return sameFile(a, b)
	}
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	x, y := folders.lookup(a), folders.lookup(b)
	return x.clean == y.clean || x.info != nil && y.info != nil && os.SameFile(x.info, y.info)
}

func (folders importFolders) directory(path string) bool {
	if folders == nil {
		return directory(path)
	}
	f := folders.lookup(path).info
	return f != nil && f.IsDir()
}

func (l *Library) add(g *Game, target string) (*Game, bool, error) {
	return l.addInBatch(g, target, nil)
}

func (l *Library) addInBatch(g *Game, target string, folders importFolders) (*Game, bool, error) {
	l.search = nil
	var related *Game
	var candidates int
	for _, old := range l.Games {
		sameFolder := folders.same(old.Folder, g.Folder)
		if sameFolder || old.Folder != "" && folders.same(old.Alternate, g.Folder) {
			if target != "" && target != old.ID {
				return nil, false, fmt.Errorf("此目录已关联「%s」", old.Title)
			}
			if target == "" || !sameFolder {
				return old, false, nil
			}
		}
		if target == "" && old.ArtID != "" && old.ArtID == g.ArtID && (old.Folder == "" || !folders.directory(old.Folder)) {
			candidates++
			related = old
		}
	}
	if target != "" {
		related = l.game(target)
		if related == nil {
			return nil, false, fmt.Errorf("条目已移除")
		}
		if g.ArtID != "" && related.ArtID != "" && g.ArtID != related.ArtID {
			return nil, false, fmt.Errorf("识别为「%s」，请检查所选目录", g.Title)
		}
	}
	if candidates > 1 {
		return nil, false, fmt.Errorf("找到多条《%s》记录，请从作品详情关联", g.Title)
	}
	if related != nil {
		before := *related
		sameFolder := folders.same(related.Folder, g.Folder)
		if sameFolder {
			// A rescan repairs missing files without resetting manual choices.
			g.Prefix = related.Prefix
			if gamedir.HasHeader(related.Executable, "MZ") {
				g.Executable, g.Alternate = related.Executable, related.Alternate
			}
			if gamedir.HasHeader(related.Archive, "pf8") {
				g.Archive = related.Archive
			}
			if sameFile(g.Archive, related.ExtraArchive) {
				return nil, false, fmt.Errorf("识别到的文件是原附加补丁，请在原生设置中选择基础归档")
			}
			if g.Archive != "" {
				g.ExtraArchive = related.ExtraArchive
			}
			if slices.Contains(g.choices(), related.Mode) {
				g.Mode = related.Mode
			}
		}
		if g.Alternate == "" && suffix(g.Executable, ".exe") && g.Archive != "" && related.Alternate != "" &&
			sameFile(filepath.Join(related.Prefix, "dosdevices", "t:"), related.Alternate) &&
			regular(filepath.Join(related.Alternate, filepath.Base(g.Executable))) {
			g.Alternate = related.Alternate
			g.Prefix = related.Prefix
			g.Executable = filepath.Join(g.Alternate, filepath.Base(g.Executable))
		}
		if sameFolder && related.Alternate != "" && g.Alternate == "" {
			return nil, false, fmt.Errorf("独立 Wine 环境中的主程序已失效，请检查兼容环境")
		}
		related.Folder = g.Folder
		related.Executable = g.Executable
		related.Engine = g.Engine
		related.Probe = g.Probe
		related.Archive = g.Archive
		related.ExtraArchive = g.ExtraArchive
		related.Application = g.Application
		related.Mode = g.Mode
		related.Alternate = g.Alternate
		related.Prefix = g.Prefix
		if related.Folder != before.Folder || related.Executable != before.Executable || !related.steamEligible() {
			related.SteamAppID = 0
		}
		if !regular(related.Cover) {
			related.Cover = g.Cover
		}
		if !regular(related.Banner) {
			related.Banner = g.Banner
		}
		if related.ArtID == "" {
			related.ArtID = g.ArtID
		}
		return related, *related != before, nil
	}
	l.Games = append([]*Game{g}, l.Games...)
	return g, true, nil
}
