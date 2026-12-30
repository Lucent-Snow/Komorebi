package main

import (
	"cmp"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	textnorm "golang.org/x/text/unicode/norm"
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

// APFS can return decomposed kana even when the search field uses one rune.
func norm(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, textnorm.NFKC.String(s))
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
	Wine32           bool   `json:",omitempty"`
	WineLocale       string `json:",omitempty"`
	SteamAppID       uint32 `json:",omitempty"`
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

const maxSteamAppID = 1<<31 - 1

// A title with both native and Wine routes keeps its Wine settings when
// switching routes. The launch path still checks the actual file on disk.
func (g Game) steamEligible() bool {
	return g.Folder != "" && g.Application == "" && g.Alternate == "" &&
		g.Prefix == "" && suffix(g.Executable, ".exe")
}

type Play struct {
	GameID  string
	Mode    string
	Start   int64
	Seconds int64
}

type Library struct {
	// Built on demand. A saved edit invalidates all derived search text.
	search        []searchRow
	Version       int
	Games         []*Game
	History       []Play `json:",omitempty"`
	Featured      string `json:",omitempty"`
	Pinned        string `json:",omitempty"`
	WinePath      string `json:",omitempty"`
	PendingWine   string `json:",omitempty"`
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
	l.search = nil
	l.Games = slices.DeleteFunc(l.Games, func(g *Game) bool { return g.ID == id })
	l.History = slices.DeleteFunc(l.History, func(p Play) bool { return p.GameID == id })
	if l.Featured == id {
		l.Featured = ""
	}
	if l.Pinned == id {
		l.Pinned = ""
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
	if !ids[l.PendingWine] {
		l.PendingWine = ""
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
	l.search = nil
	if err := l.valid(); err != nil {
		return err
	}
	return atomicFile(filepath.Join(dir, "library.json"), func(w io.Writer) error {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(l)
	})
}

type searchRow struct {
	text    string
	compact string
}

// Aliases are loaded once at startup. Joining and normalizing a long note on
// every keystroke is expensive, especially on a Japanese or bilingual shelf.
func (l *Library) indexSearch() {
	if len(l.search) == len(l.Games) {
		return
	}
	aliases := make(map[string]string, len(works))
	for _, w := range works {
		aliases[w.ID] = strings.Join(w.Keys, " ")
	}
	l.search = make([]searchRow, len(l.Games))
	for i, g := range l.Games {
		l.search[i].text = strings.ToLower(strings.Join([]string{g.Title, g.Original, g.Brand, g.Note, g.Year, filepath.Base(g.Folder), aliases[g.ArtID]}, " "))
	}
}

func (l *Library) filtered(page, q string, ready map[string]bool) []*Game {
	order := l.Sort
	if page == "recent" {
		order = 1
	}
	words := strings.Fields(strings.ToLower(q))
	if page == "library" && !l.InstalledOnly && len(words) == 0 && order == 0 {
		// Callers draw the result without mutating its backing slice.
		return l.Games
	}
	var rows []*Game
	var folded []string
	if len(words) > 0 {
		l.indexSearch()
		for _, word := range words {
			folded = append(folded, norm(word))
		}
	}
	progress := -1
	if strings.HasPrefix(page, "s") {
		if len(page) != 2 || page[1] < '0' || int(page[1]-'0') >= len(states) {
			return nil
		}
		progress = int(page[1] - '0')
	}
	byTitle := make(map[*Game]string)
games:
	for idx, g := range l.Games {
		if page == "fav" && !g.Favorite || page == "recent" && g.Last == 0 || page == "local" && !ready[g.ID] || page == "library" && l.InstalledOnly && !ready[g.ID] {
			continue
		}
		if progress >= 0 && g.State != progress {
			continue
		}
		if len(words) > 0 {
			row := &l.search[idx]
			for i, word := range words {
				if strings.Contains(row.text, word) {
					continue
				}
				if row.compact == "" {
					row.compact = norm(row.text)
				}
				if folded[i] == "" || !strings.Contains(row.compact, folded[i]) {
					continue games
				}
			}
		}
		if order == 3 {
			byTitle[g] = strings.ToLower(g.Title)
		}
		rows = append(rows, g)
	}
	if order == 0 {
		return rows
	}
	slices.SortStableFunc(rows, func(a, b *Game) int {
		switch order {
		case 1:
			return cmp.Compare(b.Last, a.Last)
		case 2:
			return cmp.Compare(b.Added, a.Added)
		case 3:
			return strings.Compare(byTitle[a], byTitle[b])
		case 4:
			return cmp.Compare(b.Seconds, a.Seconds)
		}
		return 0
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
