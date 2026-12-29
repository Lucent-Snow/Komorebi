package artemis

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// Simulate only the helper's exit codes, never a game.
func TestProbeOutcomes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX shell fixtures")
	}
	dir := t.TempDir()
	player := filepath.Join(dir, "fixture")
	if err := os.WriteFile(player, []byte("#!/bin/sh\n[ \"$1\" = --probe ] || exit 1\nexit \"$3\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	core := filepath.Join(dir, "fake-core")
	if err := os.WriteFile(core, []byte("mismatch"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(player, core); err == nil {
		t.Fatal("accepted unverified core")
	}
	p := Prober{player, core}
	for code, want := range map[string]string{"0": Recognized, "1": Failed, "3": Rejected, "27": Failed} {
		if got := p.Check(context.Background(), code); got != want {
			t.Fatalf("%s: %s", code, got)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), -time.Second)
	defer cancel()
	if got := p.Check(ctx, "0"); got != Timeout {
		t.Fatal(got)
	}
}
