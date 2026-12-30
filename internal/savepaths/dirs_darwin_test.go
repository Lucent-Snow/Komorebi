package savepaths

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestEntryRejectsCloudPlaceholders(t *testing.T) {
	root := t.TempDir()
	slot := filepath.Join(root, "slot")
	if err := os.WriteFile(slot, []byte("example"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{root, slot} {
		st, err := os.Lstat(path)
		if err != nil || CheckEntry(st) != nil {
			t.Fatal("rejected a local entry", err)
		}
		st.Sys().(*syscall.Stat_t).Flags |= 0x40000000 // SF_DATALESS, metadata copy only.
		if CheckEntry(st) == nil {
			t.Fatal("accepted a cloud placeholder")
		}
	}
}
