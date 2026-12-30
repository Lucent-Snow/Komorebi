package main

import (
	"path/filepath"
	"testing"
)

func TestSteamFolderTitle(t *testing.T) {
	apps := filepath.Join(t.TempDir(), "steamapps")
	folder := filepath.Join(apps, "common", "Fixture42")
	put(t, folder, "fiction.exe", "MZ")
	put(t, apps, "appmanifest_42.acf", `"AppState" { "appid" "42" "name" "Paper Cloud" "StateFlags" "4" "installdir" "Fixture42" }`)
	got := discover([]string{folder})
	if len(got.Items) != 1 || got.Items[0].Title != "Paper Cloud" {
		t.Fatalf("missing title: %+v", got)
	}
	put(t, apps, "appmanifest_43.acf", `"AppState" { "appid" "43" "name" "Other" "StateFlags" "4" "installdir" "Fixture42" }`)
	got = discover([]string{folder})
	if len(got.Items) != 1 || got.Items[0].Title != "Fixture42" {
		t.Fatal("ambiguous manifest changed title")
	}
}
