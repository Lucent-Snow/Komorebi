// Package artemis verifies the pinned native core and runs only the local
// Komorebi helper's probe operation. It never opens a game session.
package artemis

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const (
	Name       = "libshinki_emu_art3m1s_core.dylib"
	Revision   = "art3m1s-17"
	Digest     = "4b04797b80a3b5322ac1ec1fab67e7143a442b3d97ea77e8ffdb1e1df5586307"
	Recognized = "recognized"
	Rejected   = "rejected"
	Timeout    = "timeout"
	Failed     = "error"
)

type Prober struct{ player, core string }

func Verify(player, core string) error {
	info, err := os.Lstat(player)
	if !filepath.IsAbs(player) || err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return errors.New("没有找到内置播放器，请使用完整的 Komorebi.app")
	}
	info, err = os.Lstat(core)
	if !filepath.IsAbs(core) || err != nil || !info.Mode().IsRegular() {
		return errors.New("找不到内置的 ARTEMIS 内核")
	}
	f, err := os.Open(core)
	if err != nil {
		return errors.New("无法读取 ARTEMIS 内核")
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return errors.New("无法校验 ARTEMIS 内核")
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != Digest {
		return errors.New("ARTEMIS 内核与已验证的版本不符，已停止加载")
	}
	return nil
}

func New(player, core string) (*Prober, error) {
	if err := Verify(player, core); err != nil {
		return nil, err
	}
	return &Prober{player: player, core: core}, nil
}

func (p *Prober) Check(parent context.Context, folder string) string {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	// Do not surface stdout or stderr. The engine can log private file names.
	err := exec.CommandContext(ctx, p.player, "--probe", p.core, folder).Run()
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return Timeout
	case err == nil:
		return Recognized
	case errors.As(err, &exit) && exit.ExitCode() == 3:
		return Rejected
	default:
		return Failed
	}
}
