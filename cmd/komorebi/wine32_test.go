package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCompatWineRoute(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	r, g := wineFixture(t)
	g.Wine32 = true
	const normal = "/usr/bin/true"
	if _, err := r.command(g, normal); err == nil {
		t.Fatal("missing runtime silently fell back")
	}
	bin := put(t, defaultPath(), "Runtimes/wow32/bin/wine", "fixture")
	if err := os.Chmod(bin, 0700); err != nil {
		t.Fatal(err)
	}
	exe := make([]byte, 90)
	copy(exe, "MZ")
	exe[60] = 64
	copy(exe[64:], "PE\x00\x00\x4c\x01")
	exe[88], exe[89] = 11, 1
	for _, data := range [][]byte{exe[:64], exe[:89], exe} {
		if err := os.WriteFile(g.Executable, data, 0600); err != nil {
			t.Fatal(err)
		}
		if len(data) < 90 && isI386(g.Executable) {
			t.Fatal("accepted truncated image")
		}
	}
	cmd, err := r.command(g, normal)
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Path != bin || !slices.Equal(cmd.Args, []string{bin, g.Executable}) || !slices.Contains(cmd.Environ(), "WINEPREFIX="+filepath.Join(r.Data, "Wine", "wow32")) || directory(filepath.Join(r.Data, "Wine", "default")) {
		t.Fatal("compat route not isolated")
	}
	exe[68], exe[69], exe[89] = 0x64, 0x86, 2
	if err := os.WriteFile(g.Executable, exe, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.command(g, normal); err == nil {
		t.Fatal("accepted amd64")
	}
	g.Wine32 = false
	cmd, err = r.command(g, normal)
	if err != nil || cmd.Path != normal || !slices.Contains(cmd.Environ(), "WINEPREFIX="+filepath.Join(r.Data, "Wine", "default")) {
		t.Fatal("default route changed")
	}
}

func TestCompatSaveBoundary(t *testing.T) {
	r, g := wineFixture(t)
	for _, env := range []string{"default", "wow32"} {
		d := filepath.Join(r.Data, "Wine", env, "drive_c", "users", "One", "AppData", "Roaming", "Studio", stem(g.Executable), "savedata")
		put(t, d, "slot.ksd", "fixture")
	}
	for _, enabled := range []bool{true, false} {
		g.Wine32 = enabled
		dirs := r.saveDirs(g)
		if len(dirs) != 1 || !strings.HasPrefix(dirs[0], filepath.Join(r.Data, "Wine", g.wineEnvironment())+"/") || r.roamingLabel(dirs[0]) == "" {
			t.Fatalf("incorrect roaming candidate %v", dirs)
		}
	}
}
