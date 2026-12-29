package main

import (
	"context"

	"github.com/Lucent-Snow/Komorebi/internal/artemis"
)

func (r Runtime) probe(games []*Game) {
	var probe *artemis.Prober
	for _, g := range games {
		if g.Archive == "" {
			continue
		}
		if probe == nil {
			var err error
			probe, err = artemis.New(r.Player, r.Core)
			if err != nil {
				return
			}
		}
		g.Probe = probe.Check(context.Background(), g.Folder)
		if g.Probe == artemis.Rejected && g.Executable != "" && g.Mode == native {
			g.Mode = wine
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
