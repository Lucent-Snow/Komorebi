package main

import (
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Lucent-Snow/Komorebi/internal/gamedir"
	"github.com/Lucent-Snow/Komorebi/internal/playtest"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type App struct {
	win                   *mygo.Window
	lib                   *Library
	rt                    Runtime
	page, query, selected string
	progressOpen          bool
	search                ui.Handle
	scroller              ui.ScrollState
	viewport              shelfViewport
	sheet                 string
	sheetOpen             bool
	draft                 Game
	steam                 steamDraft
	busy                  string
	scanJob               *scanJob
	message               string
	ready                 map[string]bool
	checks                readiness
	results               shelfResults
	coreErr               string
	images                map[string]*photo
	loadingImage          bool
	pickingImage          *imagePick
	stamp                 uint64
	active                *playing
	testProfile           bool
}

// Keep unvalidated input out of the library, including while a background
// scan can still change the executable associated with the open sheet.
type steamDraft struct {
	executable string
	enabled    bool
	appID      string
	lookup     *steamLookup
}

func (d steamDraft) value(g Game) (uint32, bool) {
	if !d.enabled || d.appID == "" || d.executable != g.Executable || !g.steamEligible() {
		return 0, true
	}
	id, err := strconv.ParseUint(d.appID, 10, 32)
	return uint32(id), err == nil && id > 0 && id <= maxSteamAppID
}

type playing struct {
	ID, Mode    string
	Since       time.Time
	PID         int
	Hidden      bool
	stopWaiting func()
	unconfirmed bool
	trial       playtest.Session
}

func newApp(l *Library, r Runtime) *App {
	a := appState(l, r)
	a.refresh()
	return a
}

func appState(l *Library, r Runtime) *App {
	return &App{coreErr: "校验中", lib: l, rt: r, page: "library", images: map[string]*photo{}}
}

func newWindowApp(l *Library, r Runtime) *App {
	a := appState(l, r)
	a.checks.onMain = mygo.RunOnMain
	a.ready = make(map[string]bool, len(l.Games))
	for _, g := range l.Games {
		a.ready[g.ID] = g.fileTarget().path != ""
	}
	return a
}

func (a *App) show() {
	if a.win == nil {
		return
	}
	if a.win.IsMinimized() {
		a.win.Restore()
	}
	a.win.Show()
	a.win.Focus()
	mygo.App.Focus()
}

func (a *App) persist() {
	a.save()
}

func (a *App) save() bool {
	a.results = shelfResults{}
	if err := a.lib.save(a.rt.Data); err != nil {
		a.message = "无法写入游戏库 · " + err.Error()
		return false
	}
	return true
}

// Keep the open sheet and its draft intact if the atomic write fails.
func (a *App) saveGame(g *Game, next Game) bool {
	old := *g
	*g = next
	if !a.save() {
		*g = old
		return false
	}
	if old.fileTarget() != g.fileTarget() {
		a.refreshLinks([]*Game{g})
	}
	return true
}

func (a *App) removeGame(id string) bool {
	if a.testProfile {
		return false
	}
	old := *a.lib
	// Library.remove compacts both slices in place.
	a.lib.Games = slices.Clone(old.Games)
	a.lib.History = slices.Clone(old.History)
	a.lib.remove(id)
	if !a.save() {
		*a.lib = old
		return false
	}
	delete(a.ready, id)
	return true
}

func (a *App) navigate(page string) {
	a.page = page
	a.query = ""
	a.selected = ""
	a.sheetOpen = false
	a.scroller.Y = 0
}

func (a *App) openSheet(kind string, g *Game) {
	a.pickingImage = nil
	a.sheet = kind
	a.sheetOpen = true
	if g != nil {
		a.selected = g.ID
		a.draft = *g
		a.loadSteamDraft()
	}
}

func (a *App) favorite(g *Game) {
	next := *g
	next.Favorite = !next.Favorite
	a.saveGame(g, next)
}

func (a *App) setProgress(g *Game, state int) {
	next := *g
	next.State = state
	a.saveGame(g, next)
}

func (a *App) feature(g *Game) {
	old, filtered := a.lib.Pinned, a.lib.InstalledOnly
	if old == g.ID {
		a.lib.Pinned = ""
	} else {
		a.lib.Pinned = g.ID
		a.lib.InstalledOnly = false
	}
	if !a.save() {
		a.lib.Pinned, a.lib.InstalledOnly = old, filtered
		return
	}
	if old != g.ID {
		a.navigate("library")
	}
}

func (a *App) featureLabel(g *Game) string {
	if a.lib.Pinned == g.ID {
		return "取消固定主图"
	}
	return "设为首页主图"
}

func (a *App) switching(g *Game, mode string) {
	if a.active != nil && a.active.ID == g.ID {
		a.message = "游戏退出后可以更换运行方式"
		return
	}
	next := *g
	next.Mode = mode
	a.saveGame(g, next)
}

func (a *App) apply() {
	if a.pickingImage != nil {
		return
	}
	g := a.lib.game(a.draft.ID)
	if g == nil {
		return
	}
	t := strings.TrimSpace(a.draft.Title)
	if t == "" {
		a.message = "请填写游戏名称"
		return
	}
	next := *g
	next.Title = t
	next.Original = strings.TrimSpace(a.draft.Original)
	next.Brand = strings.TrimSpace(a.draft.Brand)
	next.Note = strings.TrimSpace(a.draft.Note)
	next.Cover = a.draft.Cover
	next.Banner = a.draft.Banner
	if g.Alternate == "" {
		next.Executable = a.draft.Executable
		next.WineLocale = a.draft.WineLocale
		if !a.testProfile && g.Prefix == "" {
			next.Wine32 = a.draft.Wine32 && next.Executable != ""
			id, ok := a.steam.value(next)
			if !ok {
				a.message = "Steam AppID 无效，请重新关联目录"
				return
			}
			next.SteamAppID = id
			changed := next.Wine32 != g.Wine32 || id != g.SteamAppID || id != 0 && next.Executable != g.Executable
			if changed && a.active != nil && a.active.ID == g.ID {
				a.message = "请退出游戏后再切换兼容环境"
				return
			}
		}
	}
	if a.saveGame(g, next) {
		a.sheet = "detail"
	}
}

func (a *App) askFolder(target string) {
	if a.testProfile {
		a.message = fixedTrial
		return
	}
	if a.busy != "" || a.active != nil {
		return
	}
	opts := mygo.OpenDialogOptions{Parent: a.win, Directory: true, Multiple: target == "", Title: "选择解压后的游戏文件夹", ButtonLabel: "添加游戏", Message: "直接使用原目录，也可以选择存放多款游戏的上级文件夹。"}
	if target != "" {
		opts.Title = "关联本机游戏"
		opts.ButtonLabel = "关联"
		opts.Message = "选择包含游戏主程序或资源文件的目录。已有进度和游玩记录会保留。"
	}
	go func() {
		paths, err := mygo.Dialog.Open(opts)
		a.win.Update(func() {
			if err != nil {
				a.message = err.Error()
			} else if len(paths) > 0 {
				a.scan(paths, target)
			}
		})
	}()
}

func (a *App) chooseFile(kind string) {
	opts := mygo.OpenDialogOptions{Parent: a.win, ButtonLabel: "选择"}
	switch kind {
	case "cover", "hero":
		opts.Title = "选择本机图片"
		opts.Filters = []mygo.FileFilter{{Name: "图片", Extensions: []string{"png", "jpg", "jpeg", "webp"}}}
		a.pickImage(a.win, kind == "hero", func() ([]string, error) { return mygo.Dialog.Open(opts) })
		return
	case "baseArchive", "patch":
		opts.Title = "选择游戏目录内的 PFS 文件"
		opts.DefaultPath = a.draft.Folder
		opts.Filters = []mygo.FileFilter{{Name: "PFS 资源", Extensions: []string{"pfs"}}}
	case "exe":
		opts.Title = "选择游戏启动程序"
		opts.DefaultPath = a.draft.Folder
		opts.Filters = []mygo.FileFilter{{Name: "Windows 主程序", Extensions: []string{"exe"}}}
	case "wine":
		opts.Title = "选择 Wine 应用或可执行文件"
		opts.Message = "只选择你信任的 Wine 程序。"
	}
	go func() {
		paths, err := mygo.Dialog.Open(opts)
		a.win.Update(func() {
			if err != nil {
				a.message = err.Error()
				return
			}
			if len(paths) == 0 {
				return
			}
			path := canonical(paths[0])
			switch kind {
			case "wine":
				a.setWine(path)
			case "baseArchive", "patch":
				if !sameFile(filepath.Dir(path), a.draft.Folder) || !gamedir.HasHeader(path, "pf8") {
					a.message = "请选择同一游戏目录内的 PF8 资源"
					return
				}
				if kind == "baseArchive" {
					a.draft.Archive = path
				} else {
					a.draft.ExtraArchive = path
				}
			case "exe":
				if !sameFile(filepath.Dir(path), a.draft.Folder) || !gamedir.HasHeader(path, "MZ") {
					a.message = "请选择同一游戏目录下的 .exe"
					return
				}
				a.selectDraftExecutable(path)
			}
		})
	}()
}

func (a *App) selectDraftExecutable(path string) {
	if a.draft.Executable != path {
		a.draft.Executable = path
		a.draft.SteamAppID = 0
		a.loadSteamDraft()
	}
}

func (a *App) scan(paths []string, target string) {
	if a.testProfile {
		a.message = fixedTrial
		return
	}
	if a.busy != "" || a.active != nil {
		a.message = "请先结束当前操作或游戏"
		return
	}
	job := a.beginScan()
	rt, win := a.rt, a.win
	go func() {
		result := discoverContext(job.ctx, paths)
		var last time.Time
		rt.probeBatch(job.ctx, result.Items, func(done, total int) {
			// Each Window.Update redraws the shelf. Coalesce short probes.
			if done < total && time.Since(last) < 100*time.Millisecond {
				return
			}
			last = time.Now()
			win.Update(func() { a.scanProgress(job, done, total) })
		})
		win.Update(func() { a.finishScan(job, result, target) })
	}()
}

func (a *App) integrate(result Scan, target string) {
	if len(result.Items) == 0 {
		a.message = "没有找到游戏，请选择含 .exe、PF8 资源或 .app 的目录"
		if len(result.Problems) > 0 {
			a.message = "读取失败 · " + result.Problems[0]
		}
		return
	}
	if target != "" && len(result.Items) != 1 {
		a.message = "发现多款游戏，请直接选择其中一款的目录"
		return
	}
	// Import can replace an existing association, or prepend new records.
	// Save one complete batch and restore existing pointer identities on error.
	previous := *a.lib
	previousGames := make([]Game, len(previous.Games))
	for i, g := range previous.Games {
		previousGames[i] = *g
	}
	var folders importFolders
	if len(result.Items) > 1 {
		folders = make(importFolders, len(previous.Games)+len(result.Items))
	}
	var linked []*Game
	for _, item := range result.Items {
		g, changed, err := a.lib.addInBatch(item, target, folders)
		if err != nil {
			if target == "" && len(result.Items) > 1 {
				result.Skipped++
				continue
			}
			a.message = err.Error()
			return
		}
		if changed {
			linked = append(linked, g)
		}
	}
	if len(linked) == 0 {
		a.message = "游戏已在库中"
		if result.Skipped > 0 {
			a.message = "没有新增游戏，部分项目已跳过"
		}
		return
	}
	first := linked[0]
	showImported := target == "" && !a.sheetOpen
	if showImported {
		a.lib.InstalledOnly = false
		a.lib.Featured = first.ID
	}
	if !a.save() {
		*a.lib = previous
		for i, g := range previous.Games {
			*g = previousGames[i]
		}
		return
	}
	// Existing games are updated in place. Refresh only the open draft's
	// links, and only after the new association was saved successfully.
	if a.sheetOpen && (a.sheet == "edit" || a.sheet == "render") {
		for i, g := range previous.Games {
			if g.ID == a.draft.ID {
				a.followRelink(&previousGames[i], g)
				break
			}
		}
	}
	a.refreshLinks(linked)
	if showImported {
		a.navigate("library")
	} else if target != "" && (!a.sheetOpen || a.sheet == "detail" && a.selected == target) {
		a.openSheet("detail", first)
	}
	a.message = fmt.Sprintf("已关联 %d 款本机游戏", len(linked))
	if result.Skipped > 0 || len(result.Problems) > 0 {
		a.message += " · 部分项目已跳过"
	}
}

// Program and archive selections belong to one folder. Custom artwork can
// live anywhere. Leave notes and all other unsaved preferences untouched.
func (a *App) followRelink(old, linked *Game) {
	d := &a.draft
	moved := old.Folder != linked.Folder
	if moved || old.Alternate != linked.Alternate || d.Executable == old.Executable {
		a.selectDraftExecutable(linked.Executable)
	}
	if moved || d.Archive == old.Archive {
		d.Archive = linked.Archive
	}
	if moved || d.ExtraArchive == old.ExtraArchive {
		d.ExtraArchive = linked.ExtraArchive
	}
	if d.Cover == old.Cover {
		d.Cover = linked.Cover
	}
	if d.Banner == old.Banner {
		d.Banner = linked.Banner
	}
	d.Folder, d.Application, d.Alternate, d.Prefix = linked.Folder, linked.Application, linked.Alternate, linked.Prefix
	d.ArtID, d.Mode, d.Engine, d.Probe = linked.ArtID, linked.Mode, linked.Engine, linked.Probe
	if moved || !d.steamEligible() {
		d.SteamAppID = 0
		a.loadSteamDraft()
	}
}

func (a *App) backup(g *Game, dir string) {
	if a.busy != "" || a.active != nil {
		a.message = "请先退出游戏再备份"
		return
	}
	if a.testProfile {
		if err := a.rt.validateTrial(*g); err != nil {
			a.message = err.Error()
			return
		}
	}
	a.busy = "正在备份…"
	game := *g
	go func() {
		path, err := a.rt.backupAt(game, dir, time.Now())
		a.win.Update(func() {
			a.busy = ""
			if err != nil {
				a.message = err.Error()
			} else {
				a.message = "存档备份已保存"
				mygo.Shell.ShowItemInFolder(path)
			}
		})
	}()
}

func (a *App) setWine(path string) {
	exe := wineProgram(path)
	if exe == "" {
		a.message = "未识别到 Wine 可执行文件"
		return
	}
	old := a.lib.WinePath
	a.lib.WinePath = exe
	if !a.save() {
		a.lib.WinePath = old
		return
	}
	if a.sheetOpen && a.sheet == "setupWine" {
		a.sheet = "confirm"
	}
}

func (a *App) launch(g *Game, confirmed bool) {
	if a.active != nil {
		a.message = "已有一款游戏在运行"
		return
	}
	if a.busy != "" {
		return
	}
	if !g.files() {
		a.askFolder(g.ID)
		return
	}
	if g.Mode == wine && !g.Wine32 && !a.steamSelected(g) && !program(a.lib.WinePath) {
		a.openSheet("setupWine", g)
		return
	}
	if g.Mode == wine && !confirmed && g.Alternate == "" {
		a.openSheet("confirm", g)
		return
	}
	a.beginGame(*g)
}

func (a *App) window() {
	title := "木漏日 · Komorebi"
	if a.testProfile {
		title = "木漏日 · 实测副本 " + filepath.Base(filepath.Dir(a.rt.Data))
		if a.active == nil {
			a.message = "实测副本 · 请选择启动路线，使用新存档位"
		}
	}
	a.win = mygo.NewWindow(mygo.WindowOptions{Title: title, Width: 1230, Height: 818, MinWidth: 920, MinHeight: 625, TitleBarStyle: mygo.TitleBarHidden, TrafficLightPosition: &mygo.Point{X: 19, Y: 17}, StateKey: "library-v1", Content: ui.View(a.view)})
	a.win.OnFileDrop(func(e *mygo.FileDropEvent) {
		paths := append([]string(nil), e.Paths...)
		a.win.Update(func() {
			if !a.sheetOpen {
				a.scan(paths, "")
			} else {
				a.message = "关闭弹窗后即可拖入游戏"
			}
		})
	})
	a.win.OnFocus(a.refresh)
	a.win.OnClose(func(e *mygo.CloseEvent) {
		if a.mustWait() {
			a.cancelScan()
			e.PreventDefault()
			a.win.Minimize()
		}
	})
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if a.mustWait() {
			a.cancelScan()
			e.PreventDefault()
			a.show()
			a.win.Update(func() { a.message = "请先退出游戏或等待当前操作完成" })
		}
	})
	a.win.Show()
	a.win.Focus()
	a.refresh()
	go func() {
		err := a.rt.verify()
		a.win.Update(func() {
			if err != nil {
				a.coreErr = err.Error()
			} else {
				a.coreErr = ""
			}
		})
	}()
}

func defaultPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	return filepath.Join(dir, "Komorebi")
}

func main() {
	profile := flag.String("profile", defaultPath(), "本地游戏库路径")
	index := flag.String("catalog", "", "从本机作品清单建立未关联条目")
	art := flag.String("art", "", "本机封面目录")
	local := flag.String("local", "", "关联本机游戏目录")
	bench := flag.String("compat", "", "使用已配置的中文兼容环境")
	verify := flag.Bool("verify", false, "验证播放器和内核")
	trial := flag.Bool("playtest", false, "记录独立副本的启动路线")
	flag.Parse()
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	dir := canonical(*profile)
	if dir == "" {
		log.Fatal("无效的游戏库目录")
	}
	rt := runtimeFor(exe, dir)
	if *verify {
		if err = rt.verify(); err != nil {
			log.Fatal(err)
		}
		fmt.Println("KomorebiPlayer + ARTEMIS · SHA-256 OK")
		return
	}
	importing := *index != "" || *local != ""
	if *trial && importing || !*trial && playtest.PreparedProfile(dir) {
		log.Fatal("实测副本不支持重新导入，请使用 compat play 打开")
	}
	if !importing {
		name := "木漏日"
		if dir != canonical(defaultPath()) {
			digest := sha256.Sum256([]byte(dir))
			name += fmt.Sprintf("-%x", digest[:5])
		}
		mygo.App.SetName(name)
		if !mygo.App.RequestSingleInstanceLock() {
			return
		}
	}
	lock, err := lockProfile(dir)
	var l *Library
	if err == nil {
		defer lock.Close()
		works, err = loadTitles(dir)
		if err != nil {
			log.Print(err)
		}
		l, err = loadLibrary(dir)
	}
	if importing {
		if err != nil {
			log.Fatal(err)
		}
		if err = importCatalog(l, rt, *index, *art, *local, *bench); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("作品 %d\n", len(l.Games))
		return
	}
	var pending playtest.Session
	if err == nil && *trial {
		if len(l.Games) != 1 {
			err = errors.New(fixedTrial)
		} else {
			err = rt.validateTrial(*l.Games[0])
			if err == nil {
				pending, err = playtest.Pending(rt.Data, l.Games[0].ID)
			}
		}
	}
	if err != nil {
		mygo.App.WhenReady(func() {
			_, _ = mygo.Dialog.Message(mygo.MessageOptions{Type: mygo.MessageError, Message: "无法加载游戏库，原文件已保留", Detail: errors.Join(err, errors.New(dir)).Error()})
			mygo.App.Quit()
		})
	} else {
		a := newWindowApp(l, rt)
		a.testProfile = *trial
		a.restorePending(pending)
		mygo.App.OnSecondInstance(func([]string, string) { a.show() })
		mygo.App.WhenReady(a.window)
	}
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func reveal(g *Game) {
	if g.Mode == mac {
		mygo.Shell.ShowItemInFolder(g.Application)
		return
	}
	dir := g.Folder
	if g.Mode == wine {
		dir = g.wineFolder()
	}
	if directory(dir) {
		_ = mygo.Shell.OpenPath(dir)
	}
}
