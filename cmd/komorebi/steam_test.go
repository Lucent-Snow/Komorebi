package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func steamImage(bits int) string {
	exe := make([]byte, 90)
	copy(exe, "MZ")
	exe[60] = 64
	copy(exe[64:], "PE\x00\x00\x4c\x01")
	exe[88], exe[89] = 11, 1
	if bits == 64 {
		exe[68], exe[69], exe[89] = 0x64, 0x86, 2
	}
	return string(exe)
}

func steamFixture(t *testing.T, bits int) (Runtime, Game) {
	t.Helper()
	root := canonical(t.TempDir())
	folder := filepath.Join(root, "steamapps", "common", "风铃 (Demo)")
	exe := put(t, folder, "wind bell.exe", steamImage(bits))
	api := "steam_api.dll"
	if bits == 64 {
		api = "steam_api64.dll"
	}
	put(t, folder, api, steamImage(bits))
	put(t, root, "steamapps/appmanifest_2147483647.acf", `"AppState" {"appid" "2147483647" "name" "Wind" "installdir" "风铃 (Demo)" "StateFlags" "4"}`)
	return Runtime{Data: filepath.Join(root, "profile")}, Game{ID: "fiction", Title: "风铃", Mode: wine, Folder: folder, Executable: exe}
}

func steamTestRuntime(t *testing.T) string {
	t.Helper()
	root := canonical(t.TempDir())
	for _, name := range []string{"wow32/bin/wine", "wow32/bin/wineserver", "wow32/lib/wine/x86_64-unix/ntdll.so",
		"steam/x86_64-unix/lsteamclient.so", "steam/x86_64-windows/lsteamclient.dll", "steam/i386-windows/lsteamclient.dll",
		"steam/steam-session.exe", "steam/steamcheck32.exe", "steam/steamcheck64.exe"} {
		path := put(t, root, name, "{}")
		if err := os.Chmod(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("../../wow32/lib/wine/x86_64-unix/ntdll.so", filepath.Join(root, "steam/x86_64-unix/ntdll.so")); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestSteamPlanUsesExistingRuntime(t *testing.T) {
	t.Setenv("SteamAppId", "1")
	t.Setenv("DYLD_LIBRARY_PATH", "/unsafe")
	t.Setenv("STEAM_COMPAT_CLIENT_INSTALL_PATH", "/unsafe")
	t.Setenv("INHERITED_KEY", "never")
	for _, bits := range []int{32, 64} {
		r, g := steamFixture(t, bits)
		g.Wine32 = true // retained ordinary route preference, even for a 64-bit Steam title
		g.SteamAppID = maxSteamAppID
		root := steamTestRuntime(t)
		s, err := r.steamPlan(g, root, "/MacClient")
		if err != nil {
			t.Fatal(err)
		}
		if s.prefix != filepath.Join(r.Data, "Wine", "steam-2147483647") || filepath.Dir(s.home) != s.prefix {
			t.Fatal("shared prefix")
		}
		if filepath.Base(s.check) != fmt.Sprintf("steamcheck%d.exe", bits) {
			t.Fatal("wrong API ABI")
		}
		for _, test := range []bool{false, true} {
			cmd := s.command(context.Background(), test)
			want := g.Executable
			if test {
				want = s.check
			}
			if !slices.Equal(cmd.Args, []string{filepath.Join(root, "wow32/bin/wine"), steamDOS(s.session), steamDOS(want)}) || cmd.Dir != s.bridge {
				t.Fatal("bad launch arguments", cmd.Args)
			}
			env := cmd.Environ()
			for _, v := range []string{"SteamAppId=2147483647", "SteamGameId=2147483647", "WINEPREFIX=" + s.prefix, "HOME=" + s.home, "WINEDLLPATH=" + s.bridge, "STEAM_COMPAT_CLIENT_INSTALL_PATH=/MacClient"} {
				if !slices.Contains(env, v) {
					t.Fatal("missing", v)
				}
			}
			if slices.Contains(env, "KOMOREBI_STEAM_API_DIR="+steamDOS(g.Folder)) != test || strings.Contains(strings.Join(env, " "), "unsafe") || slices.Contains(env, "SteamAppId=1") || slices.Contains(env, "INHERITED_KEY=never") {
				t.Fatal("leaked environment")
			}
		}
		for _, name := range []string{"default", "wow32"} {
			if directory(filepath.Join(r.Data, "Wine", name)) {
				t.Fatal("shared environment touched")
			}
		}
		files, err := os.ReadDir(g.Folder)
		if err != nil || len(files) != 2 {
			t.Fatal("modified game directory")
		}
		for _, name := range []string{"default", "wow32", g.wineEnvironment()} {
			root := filepath.Join(r.Data, "Wine", name, "drive_c", "users", "Visitor", "AppData", "Roaming", "Publisher", stem(g.Executable), "savedata")
			put(t, root, "slot.ksd", "sample")
		}
		dirs := r.saveDirs(g)
		if len(dirs) != 1 || !strings.HasPrefix(dirs[0], s.prefix+"/") || !strings.Contains(r.roamingLabel(dirs[0]), "Steam 2147483647") {
			t.Fatal("crossed save boundary", dirs)
		}
	}
}

func TestSteamMissingOrUnsafeInput(t *testing.T) {
	for _, name := range []string{"wrong-id", "zero", "overflow", "nested", "alternate", "prefix", "mac", "non-wine", "truncated", "wrong-api", "missing-api", "link-api", "hardlink", "appid-file", "link-bridge", "link-device", "link-home", "non-default-ntdll"} {
		t.Run(name, func(t *testing.T) {
			r, g := steamFixture(t, 32)
			g.SteamAppID = maxSteamAppID
			root := steamTestRuntime(t)
			api := filepath.Join(g.Folder, "steam_api.dll")
			link := func(src, dst string) {
				if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(src, dst); err != nil {
					t.Fatal(err)
				}
			}
			prefix := filepath.Join(r.Data, "Wine", g.wineEnvironment())
			switch name {
			case "wrong-id":
				g.SteamAppID = 1
			case "zero":
				g.SteamAppID = 0
			case "overflow":
				g.SteamAppID = maxSteamAppID + 1
			case "nested":
				g.Executable = put(t, g.Folder, "Shadow/game.exe", steamImage(32))
			case "alternate":
				g.Alternate = g.Folder
			case "prefix":
				g.Prefix = r.Data
			case "mac":
				g.Application = filepath.Join(g.Folder, "Other.app")
			case "non-wine":
				g.Mode = native
			case "truncated":
				put(t, g.Folder, filepath.Base(g.Executable), "MZ")
			case "wrong-api":
				put(t, g.Folder, "steam_api.dll", steamImage(64))
			case "missing-api":
				if err := os.Remove(api); err != nil {
					t.Fatal(err)
				}
			case "link-api":
				if err := os.Remove(api); err != nil {
					t.Fatal(err)
				}
				link(g.Executable, api)
			case "hardlink":
				if err := os.Link(api, api+".other"); err != nil {
					t.Fatal(err)
				}
			case "appid-file":
				put(t, g.Folder, "steam_appid.txt", "1")
			case "link-bridge":
				f := filepath.Join(root, "steam/steam-session.exe")
				if err := os.Remove(f); err != nil {
					t.Fatal(err)
				}
				link(g.Executable, f)
			case "link-device":
				link(g.Folder, filepath.Join(prefix, "dosdevices", "z:"))
			case "link-home":
				link(g.Folder, filepath.Join(prefix, ".home"))
			case "non-default-ntdll":
				f := filepath.Join(root, "steam/x86_64-unix/ntdll.so")
				if err := os.Remove(f); err != nil {
					t.Fatal(err)
				}
				link(api, f)
			}
			if _, err := r.steamPlan(g, root, "/MacClient"); err == nil {
				t.Fatal("accepted unsafe installation")
			}
			if directory(filepath.Join(g.Folder, "tmp")) {
				t.Fatal("wrote through link")
			}
		})
	}
}

func TestSteamRefusesPlaytest(t *testing.T) {
	r, g := steamFixture(t, 32)
	g.SteamAppID = maxSteamAppID
	if _, err := r.playtestCommand(g, "/usr/bin/true"); err == nil || r.validateTrial(g) == nil {
		t.Fatal("Steam allowed in playtest")
	}
	dir := t.TempDir()
	r.Data = filepath.Join(dir, "profile")
	g.Executable = put(t, dir, "game/Book/game.exe", steamImage(32))
	g.Folder = filepath.Dir(g.Executable)
	if _, err := r.playtestCommand(g, "/usr/bin/true"); err == nil {
		t.Fatal("Steam allowed in an actual copy layout")
	}
}

func TestSteamReplyRequiresAllSignals(t *testing.T) {
	for _, tc := range []struct {
		code int
		data string
		ok   bool
	}{
		{0, steamOnline, true}, {1, steamOnline, false}, {2, "", false}, {0, "", false}, {0, strings.TrimSpace(steamOnline), false},
		{0, strings.Repeat("x", 257), false}, {0, steamOnline + steamOnline, false}, {0, "noise" + steamOnline, false},
		{0, strings.ReplaceAll(steamOnline, "true", "false"), false}, {123, "", false},
		{1, "STEAMCHECK_V1 result=denied reason=not_subscribed private", false},
		{2, " reason=not_logged_on private", false}, {2, " reason=missing_export private", false}, {2, " reason=app_mismatch private", false},
	} {
		var reply steamReply
		for i := 0; i < len(tc.data); i++ {
			if n, err := reply.Write([]byte(tc.data[i : i+1])); n != 1 || err != nil {
				t.Fatal("writer failed")
			}
		}
		err := reply.check(tc.code)
		if (err == nil) != tc.ok || err != nil && strings.Contains(err.Error(), "private") {
			t.Fatal("invalid diagnostic decision", tc.code, err)
		}
	}
}

func TestSteamRunsCheckerOnly(t *testing.T) {
	r, g := steamFixture(t, 64)
	g.SteamAppID = maxSteamAppID
	root := steamTestRuntime(t)
	s, err := r.steamPlan(g, root, "/MacClient")
	if err != nil {
		t.Fatal(err)
	}
	stub := func(script string) {
		t.Helper()
		if err := os.WriteFile(s.wine, []byte("#!/bin/sh\nset -eu\n"+script+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	stub(`case "$2" in *steamcheck64.exe) ;; *) exit 99;; esac
test "$SteamAppId" = 2147483647 && test "$SteamGameId" = "$SteamAppId" && test -n "$KOMOREBI_STEAM_API_DIR"
printf '%s' '` + steamOnline + `'`)
	if err := s.verifyAccess(context.Background()); err != nil {
		t.Fatal(err)
	}
	stub("exit 0")
	if err := s.verifyAccess(context.Background()); err == nil {
		t.Fatal("empty success accepted")
	}
	stub("exit 123")
	if err := s.verifyAccess(context.Background()); err == nil || !strings.Contains(err.Error(), "已有 Steam 会话") {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := s.verifyAccess(ctx); err == nil {
		t.Fatal("cancelled probe accepted")
	}
}

func TestSteamLiteralFilenames(t *testing.T) {
	for _, p := range []string{"", "relative", "/a/../b", "/a:1", "/a /b", "/a./b", "/name//other", "/a\nb", "/a\\b", "/a\"b"} {
		if steamDOS(p) != "" {
			t.Errorf("accepted %q", p)
		}
	}
	if got := steamDOS("/path/風 ' (試作)/title.exe"); got != `Z:\path\風 ' (試作)\title.exe` {
		t.Fatal(got)
	}
}

func TestSteamObserverUsesOnlyCurrentPrefix(t *testing.T) {
	r, g := steamFixture(t, 32)
	g.SteamAppID = maxSteamAppID
	t.Setenv("HOME", canonical(t.TempDir()))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(os.Getenv("HOME"), ".config"))
	root := steamTestRuntime(t)
	if err := os.MkdirAll(defaultPath(), 0700); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Dir(steamRoot())
	if err := os.Rename(root, dst); err != nil {
		t.Fatal(err)
	}
	s, err := r.steamPlan(g, dst, "/MacClient")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	cmd := s.command(ctx, false)
	obs, err := r.steamObserver(ctx, g, cmd)
	if err != nil || obs.Path != filepath.Join(dst, "wow32/bin/wineserver") || !slices.Equal(obs.Args, []string{obs.Path, "-w"}) || !slices.Contains(obs.Environ(), "WINEPREFIX="+s.prefix) {
		t.Fatal("wrong wait helper", err)
	}
	for i := range 5 {
		bad := s.command(ctx, false)
		switch i {
		case 0:
			bad.Args[1] = bad.Args[2]
		case 1:
			bad.Path = "/usr/bin/true"
		case 2:
			bad.Env = append(bad.Env, "WINEPREFIX=/other")
		case 3:
			bad.Dir = g.Folder
		case 4:
			bad = s.command(ctx, true)
		}
		if _, err := r.steamObserver(ctx, g, bad); err == nil {
			t.Fatal("observed incorrect launch", i)
		}
	}
}
