package main

import (
	"archive/zip"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Lucent-Snow/Komorebi/internal/artemis"
)

type Runtime struct{ Player, Core, Data string }

func runtimeFor(exe, dir string) Runtime {
	base := filepath.Dir(filepath.Dir(exe))
	return Runtime{filepath.Join(base, "Helpers", "KomorebiPlayer"), filepath.Join(base, "Resources", "Art3m1s", artemis.Name), dir}
}

func (r Runtime) verify() error { return artemis.Verify(r.Player, r.Core) }
func pathPart(s string) bool {
	return s != "" && s != "." && s != ".." && filepath.Base(s) == s && !strings.ContainsAny(s, "\\:")
}

func (g *Game) modeTitle(mode string) string {
	switch mode {
	case native:
		if g.Alternate != "" {
			return "原生 · 日文"
		}
		return "原生 · ShinkiEMU"
	case wine:
		if g.Alternate != "" {
			return "Wine · 中文"
		}
		return "Wine · Windows"
	case mac:
		return "macOS 应用"
	}
	return "待关联"
}

func (g *Game) saveDir(mode string) string {
	if g.Folder == "" {
		return ""
	}
	switch mode {
	case native:
		return filepath.Join(g.Folder, "savedata")
	case wine:
		if g.Alternate != "" && g.Prefix != "" && pathPart(g.Brand) && pathPart(g.Original) {
			entries, _ := os.ReadDir(filepath.Join(g.Prefix, "drive_c", "users"))
			for _, d := range entries {
				path := filepath.Join(g.Prefix, "drive_c", "users", d.Name(), "AppData/Roaming", g.Brand, g.Original)
				if directory(path) {
					return path
				}
			}
		}
		for _, n := range []string{"savedata", "saves", "save", "game/saves"} {
			path := filepath.Join(g.wineFolder(), n)
			if directory(path) {
				return path
			}
		}
	}
	return ""
}

func (r Runtime) command(g Game, wineBin string) (*exec.Cmd, error) {
	if !g.files() {
		return nil, errors.New("原来的游戏文件已移动或不可用，请重新关联目录")
	}
	var cmd *exec.Cmd
	switch g.Mode {
	case native:
		if err := r.verify(); err != nil {
			return nil, err
		}
		if !magic(g.Archive, "pf8") {
			return nil, errors.New("找不到完整的 PF8 资源，请检查游戏目录")
		}
		if !sameFile(filepath.Dir(g.Archive), g.Folder) {
			return nil, errors.New("基础资源文件须放在游戏根目录")
		}
		scale := "1"
		if g.DoubleResolution {
			scale = "2"
		}
		patch := ""
		if g.ExtraArchive != "" {
			if !sameFile(filepath.Dir(g.ExtraArchive), g.Folder) || !regular(g.ExtraArchive) || sameFile(g.Archive, g.ExtraArchive) {
				return nil, errors.New("附加资源已移动，请重新选择或清除")
			}
			patch = filepath.Base(g.ExtraArchive)
		}
		cmd = exec.Command(r.Player, r.Core, g.Folder, g.Title, scale, filepath.Base(g.Archive), patch)
		cmd.Dir = g.Folder
	case wine:
		if !program(wineBin) || !filepath.IsAbs(wineBin) {
			return nil, errors.New("请先在设置中选择本机的 Wine 程序")
		}
		if !magic(g.Executable, "MZ") {
			return nil, errors.New("请选择 Windows 游戏主程序")
		}
		prefix := g.Prefix
		if g.Alternate != "" {
			if !sameFile(filepath.Join(prefix, "dosdevices", "t:"), g.Alternate) || !sameFile(filepath.Dir(g.Executable), g.Alternate) || !pathPart(filepath.Base(g.Executable)) || !suffix(g.Executable, ".exe") {
				return nil, errors.New("中文版本的 T 盘映射或游戏文件已更改，请检查兼容环境")
			}
			cmd = exec.Command(wineBin, "explorer", "/desktop=Komorebi,1280x800", `T:\`+filepath.Base(g.Executable))
		} else {
			if prefix == "" {
				prefix = filepath.Join(r.Data, "Wine", "default")
			}
			if err := os.MkdirAll(prefix, 0700); err != nil {
				return nil, err
			}
			cmd = exec.Command(wineBin, g.Executable)
		}
		cmd.Dir = g.wineFolder()
		cmd.Env = append(cmd.Environ(), "WINEPREFIX="+prefix, "LC_ALL=zh_CN.UTF-8", "LANG=zh_CN.UTF-8", "GRAPHICS_BACKEND=wine")
	case mac:
		if !suffix(g.Application, ".app") || !filepath.IsAbs(g.Application) {
			return nil, errors.New("无效的 macOS 应用")
		}
		cmd = exec.Command("/usr/bin/open", "-W", g.Application)
	default:
		return nil, errors.New("请先选择启动方式")
	}
	return cmd, nil
}

// Keep backups outside the game folder. Only regular, physically contained files
// are included. No restoration or deletion is done by the launcher.
func (r Runtime) backup(g Game, now time.Time) (string, error) {
	dir := g.saveDir(g.Mode)
	if dir == "" || !directory(dir) {
		return "", errors.New("尚未检测到这个版本的存档目录")
	}
	stat, err := os.Lstat(dir)
	if err != nil || !stat.IsDir() {
		return "", errors.New("无法备份链接目录")
	}
	out := filepath.Join(r.Data, "Backups", g.ID, g.Mode+"-"+now.Format("20060102-150405.000")+".zip")
	err = atomicFile(out, func(dst io.Writer) error {
		z := zip.NewWriter(dst)
		count := 0
		var size int64
		e := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !d.Type().IsRegular() {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			size += info.Size()
			count++
			if size > 512<<20 || count > 10000 {
				return errors.New("存档目录超过 512 MB 或 10000 个文件，请在 Finder 中确认内容")
			}
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			h, err := zip.FileInfoHeader(info)
			if err != nil {
				return err
			}
			h.Name = filepath.ToSlash(rel)
			h.Method = zip.Deflate
			w, err := z.CreateHeader(h)
			if err != nil {
				return err
			}
			file, err := os.Open(path)
			if err != nil {
				return err
			}
			defer file.Close()
			_, err = io.CopyN(w, file, info.Size())
			return err
		})
		if e != nil {
			return e
		}
		if count == 0 {
			return errors.New("暂时没有可备份的存档")
		}
		return z.Close()
	})
	return out, err
}

func wineProgram(path string) string {
	if suffix(path, ".app") {
		for _, p := range []string{"Contents/MacOS/wine", "Contents/Resources/wine/bin/wine", "Contents/SharedSupport/CrossOver/bin/wine"} {
			f := filepath.Join(path, p)
			if program(f) {
				return f
			}
		}
		return ""
	}
	if program(path) && strings.HasPrefix(strings.ToLower(filepath.Base(path)), "wine") {
		return path
	}
	return ""
}
