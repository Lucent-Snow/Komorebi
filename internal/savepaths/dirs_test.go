package savepaths

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLocalMatchesOnlyKnownNames(t *testing.T) {
	root := t.TempDir()
	names := []string{"SaveDATA", "savedata_chs", "SAVEDATA_cn", "savedata_jp", "Saves", "Save", "GaMe/SaVeS"}
	var want []string
	for _, name := range names {
		want = append(want, filepath.Join(root, name))
	}
	for _, name := range append(names, "savedata_old", "savedata.private", "somewhere/savedata", "saves2", "game/save") {
		if err := os.MkdirAll(filepath.Join(root, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := Local(root, false); err != nil || !slices.Equal(got, want[:4]) {
		t.Fatal("native", got, err)
	}
	if got, err := Local(root, true); err != nil || !slices.Equal(got, want) {
		t.Fatal("wine", got, err)
	}
}

func TestLocalSkipsLinksAndReportsUnsafeMatches(t *testing.T) {
	root := t.TempDir()
	only := filepath.Join(root, "savedata")
	if err := os.Mkdir(only, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "savedata_jp")); err != nil {
		t.Fatal(err)
	}
	if got, err := Local(root, true); err == nil || !slices.Equal(got, []string{only}) {
		t.Fatal("unsafe or lost local choice", got, err)
	}
}
