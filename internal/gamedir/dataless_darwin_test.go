package gamedir

import (
	"os"
	"syscall"
	"testing"
)

type flaggedFile struct {
	os.FileInfo
	flags uint32
}

func (f flaggedFile) Sys() any { return &syscall.Stat_t{Flags: f.flags} }

func TestIsDataless(t *testing.T) {
	for _, test := range []struct {
		flags uint32
		want  bool
	}{
		{0, false},
		{0x00000002, false},
		{0x40000000, true},
		{0x40000002, true},
	} {
		if got := IsDataless(flaggedFile{flags: test.flags}); got != test.want {
			t.Errorf("flags %#x: got %v, want %v", test.flags, got, test.want)
		}
	}
}
