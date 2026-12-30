package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *App) welcome(c *ui.Context, s metrics) {
	p := palette(c)
	ui.Column(c.Key("welcome")).Fill().Gradient(p.navTop, p.navBottom, 148).Clip().Center().Children(func() {
		ui.Image(c, p.scene).Size(s.w, s.w*280/230).Absolute().Left(0).Bottom(-s.w * .23).PassThrough().
			ContentTransition(ui.ContentTransition{Animation: &drift})
		place(ui.Box(c)).LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: p.navTop, At: 0}, {Color: p.navTop.Alpha(.95), At: .43}, {Color: p.navTop.Alpha(.79), At: .59}, {Color: p.navTop.Alpha(0), At: .81},
		}}).PassThrough()
		ui.Column(c).AlignItems(ui.Center).Gap(10).ZIndex(2).Translate(0, -s.h*.10).Children(func() {
			ui.Image(c, markArt).Size(78, 78)
			txt(c, "木漏日", 32, 710, p.ink).LetterSpacing(3.2)
			txt(c, "KOMOREBI", 11.6, 650, p.muted).LetterSpacing(3.1)
			if a.scanning() {
				txt(c, a.busy, 15, 520, p.body).Margin(20, 0, 0).Role(ui.RoleStatus)
				action(c, "close", "取消识别", false).Height(42).Margin(10, 0, 0).Disabled(!a.canCancelScan()).OnClick(a.cancelScan)
				return
			}
			txt(c, "把解压后的游戏文件夹拖到这里", 15, 500, p.body).Margin(20, 0, 0)
			action(c, "folder", "选择游戏文件夹", true).Height(42).Margin(10, 0, 0).PaddingX(22).KeyShortcuts(ui.Cmd, ui.KeyO).
				Tooltip("可选择多个文件夹  ⌘O").Disabled(a.busy != "" || a.active != nil).OnClick(func() { a.askFolder("") })
			txt(c, "游戏留在原处，移出书架不会删除文件。", 12.5, 450, p.body).Margin(6, 0, 0)
		})
		ui.Row(c).Width(s.w).Height(62).PaddingX(20).Absolute().Top(0).Left(0).Gap(6).DragWindow().Children(func() {
			ui.Spacer(c)
			a.appearance(c)
			ico(c, "settings", "偏好设置", 18, p.body).KeyShortcuts(ui.Cmd, ui.KeyComma).OnClick(func() { a.openSheet("settings", nil) })
		})
	})
}

func (a *App) empty(c *ui.Context, s metrics) {
	label := "这里还没有游戏"
	desc := "在作品详情中选择游玩进度，就能在这里找到它。"
	name := "bookmark"
	switch {
	case a.query != "":
		label = "没找到匹配的游戏"
		desc = "试试原名、简称或厂商名。"
		name = "search"
	case a.page == "fav":
		label = "还没有收藏"
		desc = "点击封面上的心形图标，就能把喜欢的作品留在这里。"
		name = "heart"
	case a.page == "recent":
		label = "还没有游玩记录"
		desc = "结束游戏后，这里会显示开始时间、版本和游玩时长。"
		name = "time"
	case a.page == "local" || a.page == "library":
		label = "没有已关联的本机游戏"
		desc = "拖入解压后的游戏目录，或打开作品详情关联文件夹。"
		name = "folder"
	}
	ui.Column(c).Height(min(355, s.h*.53)).Center().Gap(10).Children(func() {
		ui.Box(c).Size(56, 56).Radius(18).Background(palette(c).sky).Center().Margin(0, 0, 5).Children(func() { icon(c, name, 25, palette(c).blue) })
		txt(c, label, 19, 650, palette(c).ink)
		txt(c, desc, 13.6, 470, palette(c).muted)
		if a.query != "" {
			action(c, "", "清空搜索", false).Margin(10, 0, 0).OnClick(func() { a.query = "" })
		} else if a.page == "library" && a.lib.InstalledOnly {
			action(c, "", "查看全部作品", false).Margin(10, 0, 0).OnClick(func() { a.lib.InstalledOnly = false; a.persist() })
		} else if name == "folder" && !a.testProfile {
			action(c, "add", "添加游戏", true).Margin(10, 0, 0).OnClick(func() { a.askFolder("") })
		} else {
			action(c, "", "浏览游戏库", false).Margin(10, 0, 0).OnClick(func() { a.navigate("library") })
		}
	})
}

func (a *App) dialogs(c *ui.Context, s metrics) {
	ui.DialogBase(c, &a.sheetOpen, func(backdrop, panel ui.Element) {
		sheetMotion(c, backdrop, panel)
		backdrop.Background(ui.RGBA(13, 31, 59, .30))
		g := a.lib.game(a.selected)
		w := float32(710)
		if a.sheet == "settings" || a.sheet == "render" {
			w = 553
		}
		if a.sheet == "remove" || a.sheet == "detach" || a.sheet == "confirm" || a.sheet == "setupWine" {
			w = 440
		}
		if g != nil && a.sheet == "confirm" && a.steamSelected(g) {
			w = 506
		}
		panel.Width(min(w, s.w-60)).Radius(21).Background(palette(c).face).Shadow(0, 14, 55, 0, ui.RGBA(18, 44, 77, .22)).Clip()
		if a.sheet == "settings" {
			a.settings(c)
			return
		}
		if g == nil {
			a.sheetOpen = false
			return
		}
		switch a.sheet {
		case "detail":
			a.detail(c, s, g)
		case "render":
			a.renderOptions(c, g)
		case "edit":
			a.edit(c, s)
		case "detach":
			a.detachDialog(c, g)
		case "remove":
			a.removeDialog(c, g)
		case "confirm", "setupWine":
			a.confirmDialog(c, g)
		}
	})
}

func (a *App) modalTop(c *ui.Context, title string) {
	ui.Row(c).Padding(18, 19, 12, 25).Gap(10).Children(func() {
		txt(c, title, 18.3, 650, palette(c).ink)
		ui.Spacer(c)
		ico(c, "close", "关闭", 18, palette(c).muted).OnClick(func() { a.sheetOpen = false })
	})
}

func (a *App) detail(c *ui.Context, s metrics, g *Game) {
	a.modalTop(c, "作品详情")
	ui.Row(c).Padding(7, 26, 22).AlignItems(ui.Start).Gap(25).Children(func() {
		ui.Column(c).Width(192).Gap(13).Children(func() {
			a.poster(c, g, 192, 288, 13)
			action(c, "edit", "编辑资料", false).FillWidth().OnClick(func() { a.openSheet("edit", g) })
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(12).Children(func() {
			ui.Column(c).Gap(3).Children(func() {
				ui.Row(c).Gap(9).Children(func() {
					txt(c, g.Title, 23, 670, palette(c).ink).Grow(1).MinWidth(0).Tooltip(g.Title)
					a.heart(c, g, 33, true)
				})
				if g.Original != "" {
					txt(c, g.Original, 12.6, 470, palette(c).muted)
				}
				if g.Brand != "" {
					label := g.Brand
					if g.Year != "" {
						label += "   ·   " + g.Year
					}
					txt(c, label, 13.2, 540, palette(c).body).Margin(3, 0, 0)
				}
			})
			if g.Note != "" {
				txt(c, g.Note, 13, 440, palette(c).muted).Tooltip(g.Note)
			}
			ui.Row(c).Gap(5).Children(func() {
				for i, name := range states {
					b := base(c, name).Height(27).PaddingX(10).Radius(7)
					fg := palette(c).body
					if i == g.State {
						fg = palette(c).blue
						b.Background(palette(c).sky)
					} else if b.Hovered() {
						b.Background(palette(c).ice)
					}
					b.OnClick(func() { a.setProgress(g, i) }).Children(func() { txt(c, name, 12.6, 550, fg) })
				}
			})
			line(c)
			ui.Row(c).Gap(9).Children(func() {
				icon(c, "clock", 16, palette(c).muted)
				txt(c, dateText(g.Last), 12.8, 490, palette(c).body)
				if g.Seconds > 0 {
					dot(c, 3, palette(c).light)
					txt(c, "累计 "+clockText(g.Seconds), 12.8, 490, palette(c).body)
				}
			})
			if g.Folder != "" {
				ui.Row(c).Gap(9).Children(func() {
					icon(c, "folder", 16, palette(c).muted)
					path := g.Folder
					if g.Mode == wine {
						path = g.wineFolder()
					}
					txt(c, shortPath(path), 12.7, 480, palette(c).body).Tooltip(path).Grow(1).MinWidth(0)
					ico(c, "right", "打开文件夹", 15, palette(c).muted).Size(25, 23).OnClick(func() { reveal(g) })
				})
			} else {
				ui.Column(c).Background(palette(c).ice).Radius(10).Gap(5).Padding(14).Children(func() {
					txt(c, "尚未关联本机文件", 13.5, 600, palette(c).body)
					txt(c, "解压后选择相应的游戏文件夹，即可在本机启动。", 12.7, 430, palette(c).muted)
				})
			}
			if g.Engine != "" {
				ui.Row(c).Gap(9).Children(func() {
					icon(c, "chip", 16, palette(c).muted)
					txt(c, g.engineNote(), 12.4, 480, palette(c).body).Tooltip("格式识别仅用于选择启动方式，具体兼容性需要实际游玩确认。")
				})
			}
			if len(g.choices()) > 0 {
				ui.Row(c).Gap(8).Children(func() {
					for _, mode := range g.choices() {
						title := a.launchTitle(g, mode)
						b := base(c, title).Padding(0, 10).Gap(6).Height(29).Radius(8)
						fg := palette(c).body
						if mode == g.Mode {
							fg = palette(c).blue
							b.Background(palette(c).sky)
						} else {
							b.Background(palette(c).ice)
							if b.Hovered() {
								fg = palette(c).blue
							}
						}
						b.OnClick(func() { a.switching(g, mode) }).Children(func() {
							if mode == g.Mode {
								icon(c, "check", 14, fg)
							}
							txt(c, title, 12.5, 550, fg)
						})
					}
					if g.Mode == native {
						label := "画质 1×"
						if g.DoubleResolution {
							label = "画质 2×"
						}
						b := base(c, "原生设置").Padding(0, 10).Gap(5).Height(29).Radius(8).Tooltip("更改渲染倍率和 PFS 资源")
						b.Background(palette(c).ice)
						if b.Hovered() {
							b.Background(palette(c).sky)
						}
						b.OnClick(func() { a.openSheet("render", g) }).Children(func() { icon(c, "settings", 14, palette(c).body); txt(c, label, 12.5, 540, palette(c).body) })
					}
				})
				if g.Alternate != "" {
					txt(c, "ShinkiEMU 与 Wine 使用各自的存档。", 12, 470, palette(c).muted)
				}
			}
			ui.Spacer(c)
			ui.Row(c).Gap(10).Children(func() {
				a.play(c, g, 39, false)
				if a.scanning() {
					action(c, "close", "取消识别", false).Disabled(!a.canCancelScan()).OnClick(a.cancelScan)
				}
				if g.Folder != "" || directory(filepath.Join(a.rt.Data, "Backups", g.ID)) {
					action(c, "", "存档", false).Height(38).Menu(func(m *ui.Menu) { a.saveMenu(m, g) })
				}
				ui.Spacer(c)
				ico(c, "more", "更多操作", 19, palette(c).body).Size(38, 38).Menu(func(m *ui.Menu) { a.manageMenu(m, g) })
			})
		})
	})
}

func (a *App) manageMenu(m *ui.Menu, g *Game) {
	if m.Item(a.featureLabel(g)).Chosen() {
		a.feature(g)
	}
	if a.testProfile {
		return
	}
	locked := a.active != nil || a.busy != ""
	if g.Folder != "" {
		if m.Item("重新关联…").Disabled(locked).Chosen() {
			a.askFolder(g.ID)
		}
		if m.Item("解除关联…").Disabled(locked).Chosen() {
			a.openSheet("detach", g)
		}
	}
	m.Separator()
	if m.Item("从游戏库移除…").Disabled(locked).Danger().Chosen() {
		a.openSheet("remove", g)
	}
}

func shortPath(s string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(s, home+"/") {
		s = "~" + strings.TrimPrefix(s, home)
	}
	seg := strings.Split(s, string(filepath.Separator))
	if len(seg) > 4 {
		return "…/" + filepath.Join(seg[len(seg)-3:]...)
	}
	return s
}

func (a *App) saveMenu(m *ui.Menu, g *Game) {
	if a.testProfile && a.rt.validateTrial(*g) != nil {
		m.Item("副本已更改，请重新建立副本").Disabled(true)
		return
	}
	dirs := a.rt.saveDirs(*g)
	backups := filepath.Join(a.rt.Data, "Backups", g.ID)
	options := func(m *ui.Menu, dir string) {
		// A second location can appear between opening the menu and making
		// a choice. Keep the command attached to the original directory.
		if m.Item("打开存档目录").ID("open:" + dir).Tooltip(dir).Chosen() {
			_ = mygo.Shell.OpenPath(dir)
		}
		if m.Item("备份为 ZIP").ID("zip:" + dir).Tooltip(dir).Disabled(a.active != nil || a.busy != "").Chosen() {
			a.backup(g, dir)
		}
	}
	switch {
	case len(dirs) == 0:
		m.Item("未检测到本版本的存档").Disabled(true)
	case len(dirs) == 1 && a.rt.roamingLabel(dirs[0]) == "":
		options(m, dirs[0])
	default:
		for i, dir := range dirs {
			name := a.rt.roamingLabel(dir)
			if name == "" {
				name = g.saveLabel(dir)
			}
			label := fmt.Sprintf("%d · %s", i+1, name)
			m.Submenu(label, func(sub *ui.Menu) { options(sub, dir) }).Tooltip(dir)
		}
	}
	m.Separator()
	if m.Item("查看本机备份").Disabled(!directory(backups)).Chosen() {
		_ = mygo.Shell.OpenPath(backups)
	}
}

func (g *Game) saveLabel(dir string) string {
	folder := g.Folder
	if g.Mode == wine {
		folder = g.wineFolder()
	}
	if rel, err := filepath.Rel(folder, dir); err == nil && filepath.IsLocal(rel) {
		return rel
	}
	users := filepath.Join(g.Prefix, "drive_c", "users")
	if rel, err := filepath.Rel(users, dir); err == nil && filepath.IsLocal(rel) {
		user, _, _ := strings.Cut(rel, string(filepath.Separator))
		return "Wine · " + user + " · " + filepath.Base(dir)
	}
	return shortPath(dir)
}

func (a *App) confirmDialog(c *ui.Context, g *Game) {
	setup := a.sheet == "setupWine"
	steam := a.steamSelected(g)
	title, hint := "通过 Wine 启动", "请确认这是你信任的游戏主程序。"
	bin := a.lib.WinePath
	if g.Wine32 && !steam {
		title = "通过 Wine 启动 · 32 位兼容"
		hint = "请确认主程序可信。此环境不迁移 Windows 用户目录中的存档。"
		bin = wine32Path()
	}
	if setup {
		title, hint = "选择 Wine", "请先选择已安装且可信的 Wine。选好后仍需确认启动。"
	} else if steam {
		title = "通过 Wine 和本机 Steam 启动"
		hint = "请确认主程序和同目录的 Steam 接口来自可信安装。"
		bin = wine32Path()
	}
	a.modalTop(c, title)
	ui.Column(c).Padding(2, 25, 24).Gap(15).Children(func() {
		ui.Text(c, hint).FontSize(14).TextColor(palette(c).body)
		ui.Column(c).Padding(12).Radius(10).Background(palette(c).ice).Gap(5).Children(func() {
			txt(c, g.Title, 14, 640, palette(c).ink).TruncateMiddle().Tooltip(g.Title)
			txt(c, filepath.Base(g.Executable), 14, 620, palette(c).ink).TruncateMiddle().Tooltip(g.Executable)
			txt(c, shortPath(g.wineFolder()), 12.5, 470, palette(c).body).TruncateMiddle().Tooltip(g.wineFolder())
			if !setup {
				txt(c, "Wine 区域 · "+g.localeName(), 12.5, 500, palette(c).body)
				txt(c, shortPath(bin), 12.5, 470, palette(c).body).TruncateMiddle().Tooltip(bin)
			}
			if steam {
				txt(c, fmt.Sprintf("本机 Steam · AppID %d", g.SteamAppID), 13, 570, palette(c).blue)
			}
		})
		if steam {
			ui.Text(c, "请确认本机 Steam 已登录且当前账号拥有本作。独立 Wine 环境会自动匹配位数，不迁移旧存档。游戏仍可写入原目录或使用云存档。").FontSize(13).LineHeight(1.5).TextColor(palette(c).body)
		}
		ui.Row(c).Gap(10).Justify(ui.End).Children(func() {
			action(c, "edit", "更换主程序", false).OnClick(func() { a.openSheet("edit", g) })
			ui.Spacer(c)
			action(c, "", "取消", false).OnClick(func() { a.sheetOpen = false })
			if steam && !setup {
				action(c, "", "仅检查连接", false).Disabled(a.busy != "" || a.active != nil).OnClick(func() { a.beginSteamCheck(*g) })
			}
			if setup {
				action(c, "folder", "选择程序", true).OnClick(func() { a.chooseFile("wine") })
			} else {
				action(c, "play", "确认启动", true).OnClick(func() { a.launch(g, true) })
			}
		})
	})
}

func (a *App) detachDialog(c *ui.Context, g *Game) {
	a.modalTop(c, "解除本机关联")
	ui.Column(c).Gap(18).Padding(6, 25, 24).Children(func() {
		ui.Text(c, fmt.Sprintf("《%s》会留在书架，保留收藏、笔记和游玩记录。游戏和存档仍在原目录，移走文件前请自行备份存档。", g.Title)).FontSize(14).LineHeight(1.55).TextColor(palette(c).body)
		ui.Row(c).Gap(10).Justify(ui.End).Children(func() {
			action(c, "", "取消", false).OnClick(func() { a.openSheet("detail", g) })
			action(c, "link", "确认解除", true).Disabled(a.testProfile || a.active != nil || a.busy != "").OnClick(func() {
				next := *g
				next.detach()
				if !a.saveGame(g, next) {
					return
				}
				a.sheetOpen = false
				a.message = "已解除关联，游戏原文件已保留"
			})
		})
	})
}

func (a *App) removeDialog(c *ui.Context, g *Game) {
	a.modalTop(c, "从游戏库移除")
	ui.Column(c).Gap(18).Padding(6, 25, 24).Children(func() {
		ui.Text(c, fmt.Sprintf("将移除《%s》的条目、收藏和游玩记录。游戏原文件、存档与本机备份都会保留。", g.Title)).FontSize(14).LineHeight(1.55).TextColor(palette(c).body)
		ui.Row(c).Gap(10).Justify(ui.End).Children(func() {
			action(c, "", "取消", false).OnClick(func() { a.sheetOpen = false })
			action(c, "trash", "确认移除", true).Background(ui.Hex("#BE3155")).Disabled(a.active != nil || a.busy != "").OnClick(func() {
				if !a.removeGame(g.ID) {
					return
				}
				a.sheetOpen = false
				a.message = "已从游戏库移除，原文件已保留"
			})
		})
	})
}
