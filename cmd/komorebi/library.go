package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
)

const (
	native = "core"
	wine   = "wine"
	mac    = "mac"
	schema = 1
)

var states = []string{"未分类", "想玩", "在玩", "已通关", "搁置"}
var sorts = []string{"书架顺序", "最近游玩", "最近添加", "游戏名称", "游玩时长"}
var modes = []string{native, wine, mac}

type Work struct {
	ID    string
	Title string
	Alt   string
	Brand string
	Year  string
	Keys  []string
}

func norm(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

func match(names ...string) Work {
	for _, name := range names {
		n := norm(name)
		if n == "" {
			continue
		}
		for _, w := range works {
			for _, key := range append([]string{w.Title, w.Alt}, w.Keys...) {
				if norm(key) == n {
					return w
				}
			}
		}
	}
	return Work{}
}

func byID(id string) Work {
	for _, w := range works {
		if w.ID == id {
			return w
		}
	}
	return Work{}
}

type Game struct {
	Engine           string `json:",omitempty"`
	Probe            string `json:",omitempty"`
	ID               string
	ArtID            string `json:",omitempty"`
	Title            string
	Original         string `json:",omitempty"`
	Brand            string `json:",omitempty"`
	Year             string `json:",omitempty"`
	Note             string `json:",omitempty"`
	Folder           string `json:",omitempty"`
	Executable       string `json:",omitempty"`
	WineLocale       string `json:",omitempty"`
	Application      string `json:",omitempty"`
	Archive          string `json:",omitempty"`
	ExtraArchive     string `json:",omitempty"`
	DoubleResolution bool   `json:",omitempty"`
	Cover            string `json:",omitempty"`
	Banner           string `json:",omitempty"`
	Mode             string `json:",omitempty"`
	// The optional, separately prepared Wine installation has an isolated save location.
	Alternate string `json:",omitempty"`
	Prefix    string `json:",omitempty"`
	Favorite  bool   `json:",omitempty"`
	State     int    `json:",omitempty"`
	Added     int64
	Last      int64 `json:",omitempty"`
	Seconds   int64 `json:",omitempty"`
}

type Play struct {
	GameID  string
	Mode    string
	Start   int64
	Seconds int64
}

type Library struct {
	Version       int
	Games         []*Game
	History       []Play `json:",omitempty"`
	Featured      string `json:",omitempty"`
	WinePath      string `json:",omitempty"`
	Sort          int    `json:",omitempty"`
	List          bool   `json:",omitempty"`
	Night         bool   `json:",omitempty"`
	Compact       bool   `json:",omitempty"`
	InstalledOnly bool   `json:",omitempty"`
	Minimize      bool   `json:",omitempty"`
}

func newGame(w Work) *Game {
	return &Game{ID: rand.Text(), Title: w.Title, ArtID: w.ID, Original: w.Alt, Brand: w.Brand, Year: w.Year, Added: time.Now().UnixNano()}
}

func (l *Library) game(id string) *Game {
	for _, g := range l.Games {
		if g.ID == id {
			return g
		}
	}
	return nil
}

func (l *Library) remove(id string) {
	l.Games = slices.DeleteFunc(l.Games, func(g *Game) bool { return g.ID == id })
	l.History = slices.DeleteFunc(l.History, func(p Play) bool { return p.GameID == id })
	if l.Featured == id {
		l.Featured = ""
	}
}

func (l *Library) finish(id, mode string, start time.Time, elapsed time.Duration) {
	g := l.game(id)
	if g == nil {
		return
	}
	seconds := max(int64(0), int64(elapsed.Seconds()))
	g.Seconds += seconds
	g.Last = start.Unix()
	if g.State == 0 || g.State == 1 {
		g.State = 2
	}
	l.Featured = g.ID
	l.History = append([]Play{{id, mode, start.Unix(), seconds}}, l.History...)
	if len(l.History) > 2000 {
		l.History = l.History[:2000]
	}
}

func (l *Library) valid() error {
	if l.Version != schema {
		return fmt.Errorf("无法识别的游戏库版本 %d", l.Version)
	}
	ids := map[string]bool{}
	for _, g := range l.Games {
		if g == nil || g.ID == "" || ids[g.ID] || strings.ContainsAny(g.ID, "/\\.") || strings.TrimSpace(g.Title) == "" {
			return errors.New("游戏库里有无法识别的记录")
		}
		ids[g.ID] = true
		if g.State < 0 || g.State >= len(states) {
			g.State = 0
		}
		if g.Mode != "" && !slices.Contains(modes, g.Mode) {
			g.Mode = ""
		}
		if g.ArtID != "" && !validArtID.MatchString(g.ArtID) {
			g.ArtID = ""
		}
	}
	if l.Sort < 0 || l.Sort >= len(sorts) {
		l.Sort = 0
	}
	return nil
}

func loadLibrary(dir string) (*Library, error) {
	p := filepath.Join(dir, "library.json")
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return &Library{Version: schema, Minimize: true}, nil
	}
	if err != nil {
		return nil, err
	}
	var l Library
	if err = json.Unmarshal(data, &l); err != nil {
		return nil, err
	}
	if err = l.valid(); err != nil {
		return nil, err
	}
	return &l, nil
}

func atomicFile(path string, fn func(io.Writer) error) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".write-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = fn(f); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	return err
}

func (l *Library) save(dir string) error {
	if err := l.valid(); err != nil {
		return err
	}
	return atomicFile(filepath.Join(dir, "library.json"), func(w io.Writer) error {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(l)
	})
}

func (l *Library) filtered(page, q string, ready map[string]bool) []*Game {
	var rows []*Game
	words := strings.Fields(strings.ToLower(q))
	for _, g := range l.Games {
		if page == "fav" && !g.Favorite || page == "recent" && g.Last == 0 || page == "local" && !ready[g.ID] || page == "library" && l.InstalledOnly && !ready[g.ID] {
			continue
		}
		if strings.HasPrefix(page, "s") && page != fmt.Sprintf("s%d", g.State) {
			continue
		}
		names := strings.ToLower(strings.Join([]string{g.Title, g.Original, g.Brand, g.Note, g.Year, filepath.Base(g.Folder), strings.Join(byID(g.ArtID).Keys, " ")}, " "))
		ok := true
		for _, word := range words {
			if !strings.Contains(names, word) && (norm(word) == "" || !strings.Contains(norm(names), norm(word))) {
				ok = false
				break
			}
		}
		if ok {
			rows = append(rows, g)
		}
	}
	sortMode := l.Sort
	if page == "recent" {
		sortMode = 1
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		switch sortMode {
		case 1:
			return a.Last > b.Last
		case 2:
			return a.Added > b.Added
		case 3:
			return strings.ToLower(a.Title) < strings.ToLower(b.Title)
		case 4:
			return a.Seconds > b.Seconds
		}
		return false
	})
	return rows
}

func clockText(s int64) string {
	if s < 60 {
		return fmt.Sprintf("%d 秒", s)
	}
	if s < 3600 {
		return fmt.Sprintf("%d 分钟", s/60)
	}
	return fmt.Sprintf("%d 小时 %d 分", s/3600, s%3600/60)
}

func dateText(t int64) string {
	if t <= 0 {
		return "尚未游玩"
	}
	tm := time.Unix(t, 0)
	now := time.Now()
	if now.Format("20060102") == tm.Format("20060102") {
		return "今天 " + tm.Format("15:04")
	}
	if now.AddDate(0, 0, -1).Format("20060102") == tm.Format("20060102") {
		return "昨天 " + tm.Format("15:04")
	}
	if tm.Year() == now.Year() {
		return tm.Format("1 月 2 日")
	}
	return tm.Format("2006/01/02")
}

func dayAndTime(timestamp int64) (string, string) {
	t := time.Unix(timestamp, 0)
	return t.Format("2006 年 1 月 2 日"), t.Format("15:04")
}
