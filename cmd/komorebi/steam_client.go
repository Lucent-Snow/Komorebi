package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Validate the live client for this local user without reading Steam's
// account files or launching, patching or resigning any client. Only the
// selected x86_64 libraries are loaded by the Wine bridge.
func verifyMacSteam(ctx context.Context, client string) error {
	if runtime.GOOS != "darwin" || client != macSteamDir() || canonical(client) != client {
		return errSteamClient
	}
	system := func(tool string, args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, tool, args...)
		cmd.Dir = "/"
		cmd.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C"}
		return cmd
	}
	out, err := system("/usr/bin/pgrep", "-u", strconv.Itoa(os.Getuid()), "-ix", "steam_osx").Output()
	pid := strings.TrimSpace(string(out))
	n, parseErr := strconv.ParseUint(pid, 10, 31)
	if err != nil || parseErr != nil || n == 0 {
		return errSteamClient
	}
	path, err := system("/bin/ps", "-p", pid, "-o", "comm=").Output()
	if err != nil || strings.TrimSpace(string(path)) != filepath.Join(client, "steam_osx") {
		return errSteamClient
	}
	unverified := errors.New("无法核实本机 Steam 的签名，请检查客户端版本和来源")
	const team = "MXGJJ98X76"
	if system("/usr/bin/codesign", "--verify", pid).Run() != nil {
		return unverified
	}
	desc, err := system("/usr/bin/codesign", "--display", "--verbose=4", pid).CombinedOutput()
	if err != nil || !bytes.Contains(desc, []byte("\nTeamIdentifier="+team+"\n")) ||
		!bytes.Contains(desc, []byte("\nIdentifier=com.valvesoftware.steam\n")) {
		return unverified
	}
	args := []string{"--verify", "--arch", "x86_64", "-R=anchor apple generic and certificate leaf[subject.OU] = \"" + team + "\""}
	for _, name := range []string{"steamclient", "libtier0_s", "libvstdlib_s", "libaudio"} {
		lib := filepath.Join(client, name+".dylib")
		if !steamRegular(lib) {
			return unverified
		}
		args = append(args, lib)
	}
	if system("/usr/bin/codesign", args...).Run() != nil {
		return unverified
	}
	return nil
}
