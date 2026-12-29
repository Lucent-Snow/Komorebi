package main

import (
	"context"

	"github.com/Lucent-Snow/Komorebi/internal/artemis"
)

func (r Runtime) probe(games []*Game) {
	r.probeBatch(context.Background(), games, nil)
}

func (r Runtime) probeBatch(ctx context.Context, games []*Game, progress func(done, total int)) {
	var archives []*Game
	for _, g := range games {
		if g.Archive != "" {
			archives = append(archives, g)
		}
	}
	if len(archives) == 0 || ctx.Err() != nil {
		return
	}
	probe, err := artemis.New(r.Player, r.Core)
	if err != nil {
		return
	}
	probeArchives(ctx, archives, probe.Check, progress)
}

func probeArchives(ctx context.Context, archives []*Game, check func(context.Context, string) string, progress func(done, total int)) {
	if progress != nil && ctx.Err() == nil {
		progress(0, len(archives))
	}
	for i, g := range archives {
		if ctx.Err() != nil {
			return
		}
		status := check(ctx, g.Folder)
		if ctx.Err() != nil {
			return
		}
		g.Probe = status
		if status == artemis.Rejected && g.Executable != "" && g.Mode == native {
			g.Mode = wine
		}
		if progress != nil {
			progress(i+1, len(archives))
		}
	}
}

func (g *Game) engineNote() string {
	if g.Engine == "" {
		return ""
	}
	switch {
	case g.Probe == "recognized":
		return g.Engine + "   ·   已通过资源探测"
	case g.Probe == "rejected":
		return "PFS   ·   原生探测未通过"
	case g.Probe == "error" || g.Probe == "timeout":
		return g.Engine + "   ·   探测未完成"
	case g.Application != "":
		return "macOS 应用"
	case g.Engine == "Windows":
		return "Windows 程序   ·   未识别引擎"
	default:
		return g.Engine + "   ·   根据文件推断"
	}
}
