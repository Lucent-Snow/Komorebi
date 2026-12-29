package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *App) bitmap(path string) *ui.Bitmap {
	return a.requestImage(path, false, nil)
}

func TestArtworkSizesAndReuse(t *testing.T) {
	path := sampleArtwork(t, 1800, 2700)
	g := &Game{Cover: path, Banner: path}
	a := newApp(&Library{}, Runtime{})
	poster := a.art(g, false)
	if poster == nil {
		t.Fatal("missing poster")
	}
	if w, h := poster.Size(); w != 600 || h != 900 || a.images[path].bytes != 4*w*h {
		t.Fatalf("poster %dx%d, weight %d", w, h, a.images[path].bytes)
	}
	for range 8 {
		a.trimImages()
		if a.art(g, false) != poster {
			t.Fatal("a visible poster was replaced")
		}
	}
	banner := a.art(g, true)
	if banner == nil {
		t.Fatal("missing banner")
	}
	if w, h := banner.Size(); w != 1706 || h != 2560 || a.art(g, false) != banner {
		t.Fatalf("shared banner %dx%d", w, h)
	}
	for range imageFrames + 1 {
		a.trimImages()
	}
	if len(a.images) != 0 {
		t.Fatal("unused banner retained")
	}
}

func TestArtworkFallbackAndLimits(t *testing.T) {
	dir := t.TempDir()
	path := put(t, dir, "cover.png", "invalid")
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 12, 18))); err != nil {
		t.Fatal(err)
	}
	put(t, dir, "Artwork/101-library_600x900.jpg", data.String())
	a := newApp(&Library{}, Runtime{Data: dir})
	g := &Game{Cover: path, ArtID: "101"}
	fallback := a.art(g, false)
	if fallback == nil {
		t.Fatal("missing fallback")
	}
	if w, h := fallback.Size(); w != 12 || h != 18 {
		t.Fatalf("fallback enlarged to %dx%d", w, h)
	}
	miss := a.images[path]
	if a.bitmap(path) != nil || miss == nil || miss != a.images[path] || a.bitmap(dir) != nil {
		t.Fatal("invalid image or directory accepted, or miss not cached")
	}

	padded := put(t, dir, "padded.png", data.String())
	if err := os.Truncate(padded, 24<<20); err != nil {
		t.Fatal(err)
	}
	if a.bitmap(padded) != nil {
		t.Fatal("accepted a 24 MiB file")
	}

	// Increase just the JPEG dimensions in its header, without a large fixture.
	jpeg, err := os.ReadFile(sampleArtwork(t, 8, 8))
	if err != nil {
		t.Fatal(err)
	}
	i := bytes.Index(jpeg, []byte{0xff, 0xc0})
	if i < 0 {
		t.Fatal("missing JPEG frame header")
	}
	binary.BigEndian.PutUint16(jpeg[i+5:], 4001)
	binary.BigEndian.PutUint16(jpeg[i+7:], 4000)
	if _, _, err := image.DecodeConfig(bytes.NewReader(jpeg)); err != nil {
		t.Fatal(err)
	}
	if a.bitmap(put(t, dir, "too-big.jpg", string(jpeg))) != nil {
		t.Fatal("accepted more than 16 million pixels")
	}
}

func TestArtworkPNGAlpha(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 20, 1800))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+3] = 128, 128
	}
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	p := readPhoto(put(t, t.TempDir(), "cover.jpg", data.String()), false)
	screen := ui.Render(func(c *ui.Context) { ui.Image(c, p.bitmap).Size(10, 900) }, 10, 900, 1)
	// Half-transparent red over the tester's white window.
	if c := screen.RGBAAt(5, 450); c.R != 255 || c.G != 127 || c.B != 127 {
		t.Fatalf("scaled transparent PNG %v", c)
	}
}

func TestArtworkBudget(t *testing.T) {
	a := &App{stamp: 4, images: map[string]*photo{
		"stale": {tick: 0},
		"old":   {tick: 1, bytes: 8 << 20},
		"warm":  {tick: 2, bytes: 4 << 20},
		"hot":   {tick: 4, bytes: imageBudget - (4 << 20)},
	}}
	a.trimImages()
	if len(a.images) != 2 || a.images["warm"] == nil || a.images["hot"] == nil {
		t.Fatal("did not evict expired and oldest entries first")
	}
	a.images["hot"].tick = a.stamp
	a.images["extra"] = &photo{tick: a.stamp, bytes: 8 << 20}
	a.trimImages()
	if len(a.images) != 2 || a.images["hot"] == nil || a.images["extra"] == nil {
		t.Fatal("over-budget viewport would evict itself")
	}
}

// Run updates explicitly to simulate a scroll, reselection or close while the
// worker is decoding. Only the test goroutine touches the cache.
type fakeArtworkWindow struct {
	closed  atomic.Bool
	updates chan func()
}

func (w *fakeArtworkWindow) IsDestroyed() bool { return w.closed.Load() }
func (w *fakeArtworkWindow) Update(fn func())  { w.updates <- fn }
func (w *fakeArtworkWindow) next(t *testing.T) func() {
	t.Helper()
	select {
	case fn := <-w.updates:
		return fn
	case <-time.After(5 * time.Second):
		t.Fatal("missing artwork update")
		return nil
	}
}

func TestArtworkWorker(t *testing.T) {
	w := &fakeArtworkWindow{updates: make(chan func(), 1)}
	a := newApp(&Library{}, Runtime{})
	first, second := sampleArtwork(t, 64, 96), sampleArtwork(t, 32, 48)
	if a.requestImage(first, false, w) != nil || a.requestImage(second, false, w) != nil || len(a.images) != 1 {
		t.Fatal("unexpected synchronous or queued work")
	}
	delete(a.images, first)
	selected := a.bitmap(first)
	w.next(t)()
	if a.loadingImage || a.bitmap(first) != selected {
		t.Fatal("worker replaced an explicit selection")
	}
	a.requestImage(second, false, w)
	w.next(t)()
	a.trimImages()
	if a.requestImage(second, false, w) == nil || a.images[second].releaseAt <= a.stamp {
		t.Fatal("poster unavailable or released before first draw")
	}
	missing := filepath.Join(t.TempDir(), "missing.png")
	a.requestImage(missing, false, w)
	w.next(t)()
	if a.requestImage(missing, false, w) != nil || a.loadingImage {
		t.Fatal("failed decode was immediately retried")
	}

	delete(a.images, first)
	a.requestImage(first, false, w)
	late := w.next(t)
	w.closed.Store(true)
	late()
	if a.images[first].bitmap != nil || a.loadingImage {
		t.Fatal("worker installed a late result on a closed window")
	}
}

func TestImagePickFollowsTheEdit(t *testing.T) {
	first, second := newGame(Work{Title: "first"}), newGame(Work{Title: "second"})
	a := newApp(&Library{Version: schema, Games: []*Game{first, second}}, Runtime{Data: t.TempDir()})
	w := &fakeArtworkWindow{updates: make(chan func(), 1)}
	path := canonical(sampleArtwork(t, 1024, 512))
	selectImage := func() ([]string, error) { return []string{path}, nil }
	a.openSheet("edit", first)
	a.pickImage(w, false, selectImage)
	late := w.next(t)
	a.draft.Title = "unfinished"
	a.apply()
	if a.sheet != "edit" || a.pickingImage == nil || first.Title != "first" || a.draft.Cover != "" {
		t.Fatal("committed or mutated the draft before validation")
	}
	a.openSheet("edit", second)
	a.pickImage(w, true, selectImage)
	late()
	if a.pickingImage == nil || a.draft.Cover != "" || a.images[path] != nil {
		t.Fatal("an old request changed another game")
	}
	a.draft.Note = "typed while decoding"
	w.next(t)()
	if a.pickingImage != nil || a.draft.Note == "" || a.draft.Banner != path || second.Banner != "" {
		t.Fatal("failed to merge the banner into the active draft")
	}
	if p := a.images[path]; p == nil || !p.wide || p.bitmap == nil || p.releaseAt <= a.stamp {
		t.Fatal("selected banner was not cached")
	}
	a.apply()
	if second.Banner != path || second.Note != "typed while decoding" || first.Banner != "" {
		t.Fatal("wrong selection persisted")
	}
}

func TestImagePickCancelledOrReopened(t *testing.T) {
	g := newGame(Work{Title: "book"})
	g.Cover = "original.png"
	a := newApp(&Library{Version: schema, Games: []*Game{g}}, Runtime{Data: t.TempDir()})
	w := &fakeArtworkWindow{updates: make(chan func(), 1)}
	path := canonical(sampleArtwork(t, 24, 36))
	selectImage := func() ([]string, error) { return []string{path}, nil }
	a.openSheet("edit", g)
	a.pickImage(w, false, selectImage)
	late := w.next(t)
	a.openSheet("edit", g)
	late()
	if a.draft.Cover != g.Cover || a.pickingImage != nil {
		t.Fatal("first edit leaked into reopened draft")
	}
	a.pickImage(w, false, func() ([]string, error) { return nil, nil })
	w.next(t)()
	if a.message != "" || a.draft.Cover != g.Cover || a.pickingImage != nil {
		t.Fatal("picker cancellation changed the draft")
	}
	missing := filepath.Join(t.TempDir(), "missing.png")
	a.pickImage(w, false, func() ([]string, error) { return []string{missing}, nil })
	w.next(t)()
	if a.message == "" || a.draft.Cover != g.Cover || a.pickingImage != nil {
		t.Fatal("failed selection replaced the original")
	}
	a.pickImage(w, false, selectImage)
	late = w.next(t)
	a.sheetOpen = false
	late()
	if a.draft.Cover != g.Cover || a.images[path] != nil {
		t.Fatal("late image changed a closed sheet")
	}
	a.openSheet("edit", g)
	a.pickImage(w, false, selectImage)
	w.next(t)()
	if a.draft.Cover != path || a.images[path] == nil || g.Cover == path {
		t.Fatal("cover did not stay in the draft")
	}
}
