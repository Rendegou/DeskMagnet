package driveindex

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestUnknownAndTies(t *testing.T) {
	for _, o := range []string{"size", "-size"} {
		a, b, c := Key{Known: true}, Key{}, Key{Dir: true}
		if Compare(o, a, b) >= 0 || Compare(o, b, c) >= 0 {
			t.Fatal(o)
		}
		if Compare(o, Key{Known: true, Path: "a"}, Key{Known: true, Path: "b"}) >= 0 {
			t.Fatal(o)
		}
	}
	if pathPenalty([]byte("A:\\dist")) == 0 || pathPenalty([]byte("A:\\distribution")) != 0 {
		t.Fatal("penalty")
	}
}
func TestGlobalOrdering(t *testing.T) {
	var es []rawEntry
	for i := 0; i < 12000; i++ {
		es = append(es, rawEntry{name: fmt.Sprintf("doc%d.txt", i), known: true, size: int64(i) << 32})
	}
	es = append(es, rawEntry{name: "docUnknown.txt"}, rawEntry{name: "docFolder", isDir: true})
	p := filepath.Join(t.TempDir(), "A.idx")
	if _, e := writeIndexFile(p, []string{"A:\\docs"}, es, 1); e != nil {
		t.Fatal(e)
	}
	idx, e := openMappedIndex(p)
	if e != nil {
		t.Fatal(e)
	}
	defer idx.Close()
	check := func(q, order, want string, total int) {
		t.Helper()
		a, n := idx.searchWithAbort([][]byte{[]byte(q)}, 200, nil, "|"+order)
		if n != total || len(a) == 0 || a[0].name != want {
			t.Fatalf("%s %s %d %v", q, order, n, a[:min(1, len(a))])
		}
	}
	check("doc", "-size", "doc11999.txt", 12002)
	check("doc11999", "name", "doc11999.txt", 1)
	check("doc", "size", "doc0.txt", 12002)
	check("doc", "-name", "docUnknown.txt", 12002)
	idx.recordEntry("A:\\docs\\doc0.txt", false, deltaEntry{known: true, size: 1 << 60})
	check("doc", "-size", "doc0.txt", 12002)
	idx.recordRemove("A:\\docs\\doc0.txt")
	check("doc", "-size", "doc11999.txt", 12001)
	if Natural("a2", "A10") >= 0 || Natural("a0002", "A2") != 0 {
		t.Fatal("numeric")
	}
}

var counter = syscall.NewLazyDLL("kernel32.dll").NewProc("QueryPerformanceCounter")

func ticks() int64 { var t int64; counter.Call(uintptr(unsafe.Pointer(&t))); return t }
func TestMillionProfile(t *testing.T) {
	if testing.Short() || os.Getenv("DESK_PROFILE") != "1" {
		t.Skip("opt in with DESK_PROFILE=1")
	}
	file := filepath.Join(t.TempDir(), "test.idx")
	w, e := newStreamingIndexWriter(file)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Abort()
	entries := make([]rawEntry, 1000)
	start := time.Now()
	for j := range 1000 {
		for i := range entries {
			entries[i] = rawEntry{name: fmt.Sprintf("report-%06d.txt", j*1000+i), known: true, size: int64(i)}
		}
		if e = w.WriteDirBatch(fmt.Sprintf("T:\\d%d", j), entries); e != nil {
			t.Fatal(e)
		}
	}
	bytes, _, _, e := w.Finalize(1)
	if e != nil {
		t.Fatal(e)
	}
	t.Log("build", time.Since(start), "bytes", bytes)
	idx, e := openMappedIndex(file)
	if e != nil {
		t.Fatal(e)
	}
	defer idx.Close()
	m := fixtureManager(filepath.Dir(file), filepath.Dir(file))
	m.drives["T"].idx = idx
	opts := (Filter{Fuzzy: true}).Encode("file", "")
	cpu := func() int64 {
		h, _ := syscall.GetCurrentProcess()
		var a, b, k, u syscall.Filetime
		if err := syscall.GetProcessTimes(h, &a, &b, &k, &u); err != nil {
			t.Fatal(err)
		}
		return k.Nanoseconds() + u.Nanoseconds()
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	idleDir := t.TempDir()
	go watchDriveSubtree(ctx, idleDir, func(uint32, string) {}, func() {})
	runtime.GC()
	time.Sleep(100 * time.Millisecond)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	c0 := cpu()
	time.Sleep(time.Second)
	c1 := cpu()
	runtime.ReadMemStats(&after)
	t.Log("idle 1s process CPU", time.Duration(c1-c0), "heap", after.HeapAlloc, "alloc delta", after.TotalAlloc-before.TotalAlloc, "GC", after.NumGC-before.NumGC)
	for _, q := range []string{"missing", "report-753", "report"} {
		var samples []time.Duration
		for i := 0; i < 22; i++ {
			start := ticks()
			r := m.Search(q, 200, false, opts)
			var freq int64
			syscall.NewLazyDLL("kernel32.dll").NewProc("QueryPerformanceFrequency").Call(uintptr(unsafe.Pointer(&freq)))
			d := time.Duration((ticks() - start) * 1e9 / freq)
			if i == 0 {
				t.Log("manager", q, "first", d, r.Total)
			} else {
				samples = append(samples, d)
			}
		}
		slices.Sort(samples)
		t.Log("manager", q, "cache p95", samples[19])
	}
	for _, q := range []string{"report-753", "report-7532", "missing", "report"} {
		var ms []time.Duration
		var freq int64
		syscall.NewLazyDLL("kernel32.dll").NewProc("QueryPerformanceFrequency").Call(uintptr(unsafe.Pointer(&freq)))
		var a, b runtime.MemStats
		runtime.ReadMemStats(&a)
		for i := 0; i < 22; i++ {
			start := ticks()
			_, n := idx.search([][]byte{[]byte(q)}, 200)
			d := time.Duration((ticks() - start) * 1e9 / freq)
			if i == 0 {
				t.Log(q, n, "first", d)
			} else {
				ms = append(ms, d)
			}
		}
		runtime.ReadMemStats(&b)
		slices.Sort(ms)
		t.Log(q, "p50", ms[10], "p95", ms[19], "B/op", (b.TotalAlloc-a.TotalAlloc)/22)
	}
}
