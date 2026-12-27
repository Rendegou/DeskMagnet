package nativeui

import (
	"fmt"
	"math/rand"
	"os"
	"slices"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"deskmagnet/internal/desktop"
	"deskmagnet/internal/driveindex"
	"deskmagnet/internal/search"
	"github.com/egoist/mygo/ui"
)

// Precomputed results isolate UI work. No engine, filesystem or icon workers
// are involved in the measured frames.
func frameResults(n int) []search.SearchResult {
	r := make([]search.SearchResult, n)
	for i := range r {
		name := fmt.Sprintf("测试报告-%06d.pdf", n-i)
		r[i] = search.SearchResult{DesktopItem: desktop.DesktopItem{ID: name, Name: name, Path: "T:/docs/" + name, Kind: desktop.KindFile, Category: "disk", Ext: "PDF", Size: int64(i)}}
	}
	return r
}

func frameFixture(t testing.TB) (*Controller, *ui.Tester, []search.SearchResult, []search.SearchResult) {
	b := newStubBackend()
	b.cfg.AutoCheck = false
	b.drives = nil
	c := NewController(b)
	tt := ui.NewTester(c.View, 912, 576)
	t.Cleanup(tt.Close)
	c.OnVisibility(true)
	tt.Frame()
	a := frameResults(200)
	next := slices.Clone(a)
	for i := range next {
		next[i].Score += 100
		next[i].HighlightTo++
	}
	c.setListMode(true)
	c.results.Set(a)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	return c, tt, a, next
}

func TestRetainedResultFrame(t *testing.T) {
	c, tt, a, next := frameFixture(t)
	before := tt.Stats()
	c.results.Set(next)
	tt.Frame()
	after := tt.Stats()
	t.Logf("score-only: nodes=%d text shapes=%d measured=%d painted=%d", after.Made-before.Made, after.Shaped-before.Shaped, after.Measured-before.Measured, after.Painted-before.Painted)
	if c.results.Peek()[0].Score != next[0].Score {
		t.Fatal("stale score")
	}
	a = slices.Clone(a)
	a[0], a[1] = a[1], a[0]
	c.results.Set(a)
	tt.Frame()
	moved := tt.Stats()
	t.Logf("reorder: nodes=%d text shapes=%d", moved.Made-after.Made, moved.Shaped-after.Shaped)
	if moved.Made != before.Made || after.Shaped != before.Shaped {
		t.Error("retained rows or pager rebuilt")
	}
	tt.Advance(400 * time.Millisecond)
	r0, ok := tt.Find(a[0].Name)
	r1, ok2 := tt.Find(a[1].Name)
	if !ok || !ok2 || r0.Y >= r1.Y {
		t.Fatal("stale order", r0, r1)
	}
	a = slices.Clone(a)
	a[0].Size = 4096
	a[0].Path = "T:/moved/report.pdf"
	c.results.Set(a)
	tt.Frame()
	if !tt.HasText(a[0].Path) || !tt.HasText("4.0 KB") {
		t.Fatal("stale row content")
	}
}

func BenchmarkRetainedResultFrame(b *testing.B) {
	c, tt, a, next := frameFixture(b)
	before := tt.Stats()
	b.ReportAllocs()
	for b.Loop() {
		a, next = next, a
		c.results.Set(a)
		tt.Frame()
	}
	b.ReportMetric(float64(tt.Stats().Made-before.Made)/float64(b.N), "nodes/op")
}

type preparedBackend struct {
	*stubBackend
	rows []search.SearchResult
}

func (b *preparedBackend) Search(view, category, q string) search.SearchResponse {
	if q == "" {
		return b.stubBackend.Search(view, category, q)
	}
	return search.SearchResponse{Items: b.rows, Total: len(b.rows)}
}

func TestPreparedSearchFrame(t *testing.T) {
	b := &preparedBackend{stubBackend: newStubBackend(), rows: frameResults(20000)}
	b.drives = nil
	b.cfg.AutoCheck = false
	c := NewController(b)
	tt := ui.NewTester(c.View, 912, 576)
	defer tt.Close()
	c.OnVisibility(true)
	tt.Frame()
	tt.Advance(time.Second)
	c.typeTab.Set(ResultTypeFile)
	c.order.Set("name")
	start := time.Now()
	tt.Type("测")
	tt.Frame()
	tt.Frame()
	t.Logf("dispatch through two frames, 20k precomputed rows: %v", time.Since(start))
	deadline := time.Now().Add(3 * time.Second)
	for len(c.results.Peek()) != len(b.rows) && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
	if len(c.results.Peek()) != len(b.rows) || c.results.Peek()[0].Name != b.rows[len(b.rows)-1].Name {
		t.Fatal("missing or unordered results", c.query.Peek(), len(c.results.Peek()))
	}
	t.Logf("input to sorted result frame: %v", time.Since(start))
}

func awaitDesktopFrame(t *testing.T, c *Controller, tt *ui.Tester) {
	t.Helper()
	end := time.Now().Add(2 * time.Second)
	for c.holding || c.searchDebounceCancel != nil {
		if time.Now().After(end) {
			t.Fatal("desktop result timed out")
		}
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
}

func TestOffscreenResultUpdates(t *testing.T) {
	c, tt, _, next := frameFixture(t)
	next[7].Name = "下一页的新项目"
	before := tt.Stats()
	c.results.Set(next)
	tt.Frame()
	if tt.Stats().Made != before.Made {
		t.Fatal("invisible page caused a remake")
	}
	c.flipPage(1)
	tt.Frame()
	if !tt.HasText(next[7].Name) {
		t.Fatal("stale second page")
	}
	if c.visibleResultIndex(next[0].ID) != -1 || c.visibleResultIndex(next[7].ID) != 7 {
		t.Fatal("click crossed page boundary")
	}
}

func TestSortPermutationMatchesStableOrdering(t *testing.T) {
	rng := rand.New(rand.NewSource(9))
	for _, n := range []int{0, 1, 7, 203, 513} {
		original := frameResults(n)
		for i := range original {
			item := &original[i]
			item.Size = int64(rng.Intn(8) - 1)
			item.Name = fmt.Sprintf("a%d", rng.Intn(30))
			item.Path = fmt.Sprintf("T:/%d", rng.Intn(20))
			if i%13 == 0 {
				item.Kind = desktop.KindFolder
			}
		}
		key := func(a search.SearchResult) driveindex.Key {
			return driveindex.Key{Name: a.Name, Path: a.Path, Size: a.Size, Known: a.Size >= 0, Dir: a.Kind == desktop.KindFolder}
		}
		for _, order := range []string{"name", "-name", "size", "-size"} {
			got, want := slices.Clone(original), slices.Clone(original)
			sortResults(got, order)
			slices.SortStableFunc(want, func(a, b search.SearchResult) int { return driveindex.Compare(order, key(a), key(b)) })
			if !slices.Equal(got, want) {
				t.Fatal("ordering changed", n, order)
			}
		}
	}
}

type stalledBackend struct {
	*stubBackend
	started, launched chan string
	release           chan struct{}
	timedOut          chan string
}

func (b *stalledBackend) Search(view, category, q string) search.SearchResponse {
	if q == "" {
		return b.stubBackend.Search(view, category, q)
	}
	b.started <- q
	select {
	case <-b.release:
	case <-time.After(2 * time.Second):
		b.timedOut <- q
	}
	return search.SearchResponse{Items: []search.SearchResult{{DesktopItem: desktop.DesktopItem{ID: q, Name: q, Kind: desktop.KindApp}}}}
}
func (b *stalledBackend) LaunchItem(id string) error { b.launched <- id; return nil }

func TestTypingWhileDesktopBlocked(t *testing.T) {
	b := &stalledBackend{stubBackend: newStubBackend(), started: make(chan string, 10), launched: make(chan string, 10), release: make(chan struct{}), timedOut: make(chan string, 10)}
	b.drives = nil
	b.cfg.AutoCheck = false
	c := NewController(b)
	tt := ui.NewTester(c.View, 912, 576)
	defer tt.Close()
	c.OnVisibility(true)
	tt.Frame()
	tt.Advance(time.Second)
	for i, ch := range []string{"a", "b", "c", "d", "e"} {
		tt.Type(ch)
		tt.Frame()
		if i < 2 {
			select {
			case q := <-b.started:
				if q != "abcde"[:i+1] {
					t.Fatal(q)
				}
			case <-time.After(time.Second):
				t.Fatal("missing background job")
			}
		}
		if i == 0 {
			tt.Key(0, ui.KeyEnter)
		}
	}
	if c.query.Peek() != "abcde" || !c.holding || len(b.started) > 0 || len(b.launched) > 0 || len(b.timedOut) > 0 {
		t.Fatal("input blocked, stale activation, or unbounded search", c.query.Peek())
	}
	tt.Key(0, ui.KeyEnter)
	close(b.release)
	awaitDesktopFrame(t, c, tt)
	select {
	case id := <-b.launched:
		if id != "abcde" {
			t.Fatal("wrong launch", id)
		}
	case <-time.After(time.Second):
		t.Fatal("lost pending Enter")
	}
	if len(b.started) != 1 || <-b.started != "abcde" || len(b.launched) != 0 || c.results.Peek()[0].ID != "abcde" {
		t.Fatal("did not coalesce superseded input")
	}
}

// Windows wall clock granularity can exceed the entire frame under test.
func frameClock(t *testing.T) func() time.Duration {
	t.Helper()
	k := syscall.NewLazyDLL("kernel32.dll")
	var freq int64
	if ok, _, _ := k.NewProc("QueryPerformanceFrequency").Call(uintptr(unsafe.Pointer(&freq))); ok == 0 || freq < 1 {
		t.Fatal("missing performance counter")
	}
	counter := k.NewProc("QueryPerformanceCounter")
	var origin int64
	counter.Call(uintptr(unsafe.Pointer(&origin)))
	return func() time.Duration {
		var n int64
		counter.Call(uintptr(unsafe.Pointer(&n)))
		return time.Duration(float64(n-origin) * float64(time.Second) / float64(freq))
	}
}

// Opt in on a quiet host. The deterministic tests above run on every build.
func TestSearchFrameBudget(t *testing.T) {
	if os.Getenv("DESK_PROFILE_FRAMES") != "1" {
		t.Skip("set DESK_PROFILE_FRAMES=1")
	}
	c, tt, a, next := frameFixture(t)
	now := frameClock(t)
	for _, mode := range []string{"score", "reorder", "replace"} {
		if mode == "reorder" {
			next = slices.Clone(a)
			next[0], next[1] = next[1], next[0]
		}
		if mode == "replace" {
			next = frameResults(400)[:200]
		}
		var samples []time.Duration
		before := tt.Stats()
		for range 300 {
			start := now()
			c.results.Set(next)
			tt.Frame()
			samples = append(samples, now()-start)
			a, next = next, a
		}
		slices.Sort(samples)
		t.Logf("%s P50 %v P95 %v P99 %v max %v nodes %d", mode, samples[149], samples[284], samples[296], samples[299], tt.Stats().Made-before.Made)
		if samples[284] > time.Second/120 || samples[296] > time.Second/60 {
			t.Errorf("%s exceeded tester budget", mode)
		}
	}
}
