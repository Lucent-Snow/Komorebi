package gamedir

import (
	"os"
	"path/filepath"
	"strings"
)

// A filename is a clue, never a promise that a complete playthrough works.
// These checks never run the selected executable or load a library from it.
func identify(entries []os.DirEntry, g *Candidate) string {
	if g.Application != "" {
		return "macOS"
	}
	if g.Archive != "" {
		return "ARTEMIS / PF8"
	}
	var xp3, renpy, scene, dat bool
	for _, f := range entries {
		if f.Type()&os.ModeSymlink != 0 {
			continue
		}
		name := strings.ToLower(f.Name())
		if f.IsDir() {
			if name == "renpy" {
				renpy = true
			}
			continue
		}
		switch name {
		case "unityplayer.dll":
			return "Unity"
		case "siglusengine.exe":
			return "SiglusEngine"
		case "reallive.exe":
			return "RealLive"
		case "bgi.exe":
			return "BGI / Ethornell"
		case "scene.pck":
			scene = true
		case "gameexe.dat":
			dat = true
		case "nscript.dat", "nscripter.exe":
			return "NScripter"
		case "onscripter.exe":
			return "ONScripter"
		case "data.xp3", "startup.tjs":
			xp3 = true
		default:
			if suffix(name, ".xp3") {
				xp3 = true
			}
		}
	}
	if xp3 {
		return "KiriKiri / XP3"
	}
	if renpy && directory(filepath.Join(g.Folder, "game")) {
		return "Ren’Py"
	}
	if scene && dat {
		return "SiglusEngine"
	}
	return "Windows"
}
