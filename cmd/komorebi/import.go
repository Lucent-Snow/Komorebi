package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Lucent-Snow/Komorebi/internal/gamedir"
)

// importCatalog is explicit and offline. No paths from the inventory are
// opened. Only titles in the local alias list are added, as unlinked records.
func importCatalog(l *Library, runtime Runtime, inventory, art, local, bench string) error {
	var inv struct {
		Items []struct {
			Name string `json:"name"`
		} `json:"items"`
	}
	if inventory != "" {
		raw, err := os.ReadFile(inventory)
		if err != nil {
			return err
		}
		if err = json.Unmarshal(raw, &inv); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, g := range l.Games {
		seen[g.ArtID] = true
	}
	listed := map[string]bool{}
	for _, item := range inv.Items {
		w := match(item.Name)
		if w.ID != "" {
			listed[w.ID] = true
		}
	}
	for _, w := range works {
		if !listed[w.ID] {
			continue
		}
		if !seen[w.ID] {
			l.Games = append(l.Games, newGame(w))
		}
		if art == "" {
			continue
		}
		for _, kind := range []string{"library_600x900", "library_hero"} {
			name := w.ID + "-" + kind + ".jpg"
			src := filepath.Join(art, name)
			if !regular(src) {
				continue
			}
			dest, err := checkedDir(runtime.Data, true, "Artwork")
			if err != nil {
				return err
			}
			f, err := os.Open(src)
			if err != nil {
				return err
			}
			err = atomicFile(filepath.Join(dest, name), func(dst io.Writer) error { _, e := io.Copy(dst, f); return e })
			f.Close()
			if err != nil {
				return err
			}
		}
	}
	if local != "" {
		results := discover([]string{local})
		if len(results.Items) != 1 {
			return fmt.Errorf("请选择一款已解压的本机游戏")
		}
		runtime.probe(results.Items)
		g, _, err := l.add(results.Items[0], "")
		if g != nil {
			g.Probe = results.Items[0].Probe
			g.Engine = results.Items[0].Engine
		}
		if err != nil {
			return err
		}
		l.Featured = g.ID
		if bench != "" {
			prefix := canonical(filepath.Join(bench, "prefix"))
			alt := canonical(filepath.Join(bench, "testgame"))
			altExe := filepath.Join(alt, filepath.Base(g.Executable))
			if !suffix(altExe, ".exe") || !sameFile(filepath.Join(prefix, "dosdevices", "t:"), alt) || !gamedir.HasHeader(altExe, "MZ") {
				return fmt.Errorf("现有中文运行环境不完整")
			}
			g.Alternate = alt
			g.Prefix = prefix
			g.Executable = altExe
			g.SteamAppID = 0
		}
	}
	return l.save(runtime.Data)
}
