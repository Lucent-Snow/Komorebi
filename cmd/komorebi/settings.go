package main

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func editInput(c *ui.Context, name, placeholder string, value *string) ui.Element {
	f := ui.TextInputBase(c, value).Label(name).Placeholder(placeholder).Background(palette(c).ice).Radius(8).PaddingX(11).Height(35).Border(1, palette(c).edge).FontSize(13.5).TextColor(palette(c).ink)
	if f.Focused() {
		f.Background(palette(c).face).BorderColor(palette(c).azure)
	}
	return f
}

func entry(c *ui.Context, name, placeholder string, value *string, limit int, focus bool) {
	ui.Column(c).Gap(6).Children(func() {
		txt(c, name, 12.5, 540, palette(c).body)
		f := editInput(c, name, placeholder, value).MaxLength(limit)
		if focus {
			f.AutoFocus()
		}
	})
}

func (a *App) steamOptions(c *ui.Context) {
	d := &a.steam
	if d.lookup == nil && d.appID == "" {
		return
	}
	locked := d.appID == "" || a.active != nil && a.active.ID == a.draft.ID
	ui.Row(c).Gap(9).Children(func() {
		base(c, "本机 Steam").Height(30).Disabled(locked).OnClick(func() { d.enabled = !d.enabled }).Children(func() {
			txt(c, "本机 Steam", 12.5, 540, palette(c).body).Tooltip("实验性功能。只在 Wine 启动时连接已登录的 Mac Steam。按作品使用独立环境，关闭后恢复原设置。")
		})
		ui.Switch(c, &d.enabled).Label("开关 · 本机 Steam").Disabled(locked)
		ui.Spacer(c)
		status := "未找到匹配的本机安装清单"
		if d.appID != "" {
			status = "安装清单 · AppID " + d.appID
		} else if d.lookup != nil && !d.lookup.done {
			status = "正在读取安装清单…"
		}
		txt(c, status, 12.5, 520, palette(c).muted).TruncateMiddle()
	})
}

func (a *App) edit(c *ui.Context, s metrics) {
	a.modalTop(c, "编辑资料")
	g := &a.draft
	ui.Row(c).Padding(5, 25, 20).Gap(26).AlignItems(ui.Start).Children(func() {
		ui.Column(c).Width(165).Gap(10).Children(func() {
			a.poster(c, g, 165, 247, 11)
			action(c, "photo", "更换封面", false).Disabled(a.pickingImage != nil).OnClick(func() { a.chooseFile("cover") })
			action(c, "photo", "更换横幅", false).Disabled(a.pickingImage != nil).OnClick(func() { a.chooseFile("hero") })
			if g.Cover != "" || g.Banner != "" {
				base(c, "恢复默认图片").OnClick(func() {
					a.pickingImage = nil
					g.Cover, g.Banner = "", ""
				}).Children(func() { txt(c, "恢复默认图片", 12.5, 500, palette(c).blue) })
			}
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(12).Children(func() {
			entry(c, "游戏名称", "必填", &g.Title, 90, true)
			entry(c, "原名或副标题", "例如日文原名", &g.Original, 120, false)
			entry(c, "制作厂商", "工作室或发行商", &g.Brand, 70, false)
			entry(c, "个人备注", "记录进度、推荐路线或自定义关键词", &g.Note, 220, false)
			if g.Folder != "" && g.Application == "" && g.Alternate == "" {
				ui.Row(c).Gap(10).Children(func() {
					label := "选择主程序"
					if g.Executable != "" {
						label = "更换主程序"
					}
					action(c, "folder", label, false).OnClick(func() { a.chooseFile("exe") })
					if g.Executable != "" {
						txt(c, filepath.Base(g.Executable), 12.5, 480, palette(c).muted).Tooltip(g.Executable).Shrink(1)
					}
				})
				if g.Executable != "" {
					ui.Row(c).Gap(7).Children(func() {
						txt(c, "Wine 区域", 12.5, 540, palette(c).body).Tooltip("启动时使用的语言环境。实际显示的语言取决于游戏版本。")
						for _, option := range wineLocales {
							selected := g.localeName() == option.Label
							b := base(c, "Wine 区域 · "+option.Label).PaddingX(11).Height(30).Radius(8).Role(ui.RoleRadio).Checked(selected)
							fg := palette(c).body
							if selected {
								b.Background(palette(c).sky)
								fg = palette(c).blue
							} else if b.Hovered() {
								b.Background(palette(c).ice)
							}
							b.OnClick(func() { g.WineLocale = option.Value }).Children(func() { txt(c, option.Label, 13, 530, fg) })
						}
						if !a.testProfile && a.steam.enabled && g.steamEligible() {
							ui.Spacer(c)
							txt(c, "自动匹配位数", 12.5, 520, palette(c).muted)
						} else if !a.testProfile && g.Prefix == "" {
							ui.Spacer(c)
							base(c, "32 位兼容").Height(30).OnClick(func() { g.Wine32 = !g.Wine32 }).Children(func() {
								txt(c, "32 位兼容", 12.5, 540, palette(c).body).Tooltip("仅用于 32 位 Windows 游戏。使用单独的 Wine 环境，系统目录里的存档不会自动迁移。关闭可切回。")
							})
							ui.Switch(c, &g.Wine32).Label("开关 · 32 位兼容")
						}
					})
					if !a.testProfile && g.steamEligible() {
						a.steamOptions(c)
					}
				}
			}
			if g.Banner != "" {
				txt(c, "横幅   "+filepath.Base(g.Banner), 12.4, 470, palette(c).muted).Tooltip(g.Banner)
			}
		})
	})
	// A long file error in a toast can intercept the retry click in short
	// windows. Keep the error beside the buttons for this edit only.
	footer := ui.Row(c.Key("edit-footer")).Padding(14, 25).Background(palette(c).ice).Gap(10).Justify(ui.End)
	issue := ui.Local(footer, g.ID, func() string { return "" })
	footer.Children(func() {
		if a.pickingImage != nil {
			txt(c, "正在读取图片…", 12.5, 500, palette(c).muted)
			ui.Spacer(c)
		} else if *issue != "" {
			txt(c, *issue, 12.5, 500, palette(c).coral).Grow(1).MinWidth(0).TruncateMiddle().Tooltip(*issue).Role(ui.RoleAlert)
		}
		action(c, "", "取消", false).OnClick(func() {
			a.pickingImage = nil
			a.sheet = "detail"
		})
		action(c, "check", "保存更改", true).Disabled(a.pickingImage != nil).OnClick(func() {
			a.apply()
			if a.sheet == "edit" {
				*issue, a.message = a.message, ""
			}
		})
	})
}

func (g *Game) localeName() string {
	for _, option := range wineLocales {
		if g.Alternate == "" && option.Value == g.WineLocale {
			return option.Label
		}
	}
	return wineLocales[0].Label
}

func (a *App) preference(c *ui.Context, name string, value *bool) {
	ui.Row(c).Gap(9).Height(36).Children(func() {
		base(c, name).Grow(1).Height(32).Justify(ui.Start).OnClick(func() { *value = !*value; a.persist() }).Children(func() { txt(c, name, 14, 500, palette(c).body) })
		ui.Switch(c, value).Label("开关 · " + name).OnChange(a.persist)
	})
}

func (a *App) settings(c *ui.Context) {
	a.modalTop(c, "偏好设置")
	ui.Column(c).Padding(4, 26, 21).Gap(10).Children(func() {
		ui.Row(c).Gap(12).Height(58).Children(func() {
			ui.Image(c, markArt).Size(46, 46)
			ui.Column(c).Gap(4).Children(func() {
				txt(c, "木漏日   Komorebi", 17, 650, palette(c).ink)
				txt(c, "0.1.0   ·   MyGo   ·   Apple Silicon", 12.4, 500, palette(c).muted)
			})
			ui.Spacer(c)
			action(c, "folder", "本地数据", false).Tooltip("打开游戏库与备份所在文件夹").OnClick(func() {
				if !directory(a.rt.Data) {
					a.persist()
				}
				_ = mygo.Shell.OpenPath(a.rt.Data)
			})
		})
		line(c)
		a.preference(c, "使用紧凑封面", &a.lib.Compact)
		a.preference(c, "启动后最小化游戏库", &a.lib.Minimize)
		line(c)
		txt(c, "运行环境", 15, 650, palette(c).ink).Margin(5, 0, 0)
		ui.Row(c).Gap(11).Height(44).Children(func() {
			icon(c, "chip", 20, palette(c).blue)
			ui.Column(c).Gap(3).Grow(1).Children(func() {
				txt(c, "ShinkiEMU  ·  ARTEMIS", 14.2, 610, palette(c).ink)
				txt(c, "CoreKit ABI 4     /     art3m1s-core  #17", 12.5, 460, palette(c).muted)
			})
			if a.coreErr == "校验中" {
				txt(c, "校验中", 12.8, 540, palette(c).muted)
			} else if a.coreErr != "" {
				txt(c, "校验未通过", 12.8, 540, palette(c).coral).Tooltip(a.coreErr)
			} else {
				dot(c, 6, ui.Hex("#31B099"))
				txt(c, "已校验", 12.8, 560, palette(c).body)
			}
		})
		ui.Row(c).Gap(11).Height(50).Children(func() {
			icon(c, "screen", 20, palette(c).blue)
			ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
				txt(c, "Wine 兼容环境", 14, 590, palette(c).ink)
				desc := "未配置，使用时需自行安装"
				if a.lib.WinePath != "" {
					desc = shortPath(a.lib.WinePath)
					if !program(a.lib.WinePath) {
						desc = "已失效 · " + desc
					}
				}
				txt(c, desc, 12.3, 450, palette(c).muted).Tooltip(a.lib.WinePath)
			})
			action(c, "", "选择程序", false).OnClick(func() { a.chooseFile("wine") })
		})
		line(c)
		ui.Row(c).Gap(15).Margin(4, 0, 0).Children(func() {
			txt(c, fmt.Sprintf("共 %d 部作品", len(a.lib.Games)), 12.5, 500, palette(c).muted)
			ui.Spacer(c)
			for _, key := range []string{"⌘ F   搜索", "⌘ O   添加", "⌘ ,   设置"} {
				txt(c, key, 12.2, 500, palette(c).muted)
			}
		})
	})
}

func (a *App) renderOptions(c *ui.Context, g *Game) {
	a.modalTop(c, "原生设置")
	d := &a.draft
	ui.Column(c).Padding(3, 25, 20).Gap(12).Children(func() {
		txt(c, "渲染分辨率", 14, 610, palette(c).ink)
		ui.Row(c).Gap(10).Children(func() {
			for i, name := range []string{"1×   原始分辨率", "2×   高分辨率"} {
				active := (i == 1) == d.DoubleResolution
				b := base(c, name).Gap(7).Height(42).Grow(1).Radius(10).Border(1, palette(c).edge)
				fg := palette(c).body
				if active {
					b.Background(palette(c).sky).BorderColor(ui.Hex("#A6CCFF"))
					fg = palette(c).blue
				} else if b.Hovered() {
					b.Background(palette(c).ice)
				}
				b.OnClick(func() { d.DoubleResolution = i == 1 }).Children(func() {
					if active {
						icon(c, "check", 15, fg)
					}
					txt(c, name, 13.4, 570, fg)
				})
			}
		})
		txt(c, "2× 会增加内存和显卡负载。低分辨率素材的细节提升有限。", 12.5, 480, palette(c).muted)
		line(c)
		txt(c, "ARTEMIS 资源", 14, 610, palette(c).ink)
		for _, row := range [][3]string{{"基础归档", "baseArchive", d.Archive}, {"附加补丁", "patch", d.ExtraArchive}} {
			ui.Row(c).Gap(10).Children(func() {
				txt(c, row[0], 13, 520, palette(c).body).Width(65)
				name := "未加载"
				if row[2] != "" {
					name = filepath.Base(row[2])
				}
				txt(c, name, 12.7, 480, palette(c).muted).Grow(1).MinWidth(0).Tooltip(row[2])
				if row[1] == "patch" && row[2] != "" {
					ico(c, "close", "取消加载补丁", 15, palette(c).muted).OnClick(func() { d.ExtraArchive = "" })
				}
				action(c, "", "选择"+row[0], false).OnClick(func() { a.chooseFile(row[1]) })
			})
		}
		txt(c, "仅加载游戏根目录中的 PFS 文件。EXE 汉化请使用 Wine。", 12.5, 470, palette(c).muted)
	})
	ui.Row(c).Padding(14, 25).Background(palette(c).ice).Gap(10).Justify(ui.End).Children(func() {
		action(c, "", "取消", false).OnClick(func() { a.sheet = "detail" })
		action(c, "check", "保存更改", true).OnClick(func() {
			if sameFile(d.Archive, d.ExtraArchive) {
				a.message = "请为附加补丁选择另一份资源"
				return
			}
			next := *g
			next.Archive = d.Archive
			next.ExtraArchive = d.ExtraArchive
			next.DoubleResolution = d.DoubleResolution
			if a.saveGame(g, next) {
				a.sheet = "detail"
			}
		})
	})
}
