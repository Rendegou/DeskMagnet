//go:build windows && desk_profile

package driveindex

import (
	"hash/fnv"
	"io"
	"os"
	"runtime"
	"slices"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestTypingProfile(t *testing.T) {
	m := ProfileManager(t)
	var freq int64
	syscall.NewLazyDLL("kernel32.dll").NewProc("QueryPerformanceFrequency").Call(uintptr(unsafe.Pointer(&freq)))
	modes := []string{"app", "file"}
	if os.Getenv("DESK_PROFILE_PE") == "1" {
		modes = []string{"app", "enrich", "file"}
	}
	for _, mode := range modes {
		k := "app"
		if mode == "file" {
			k = "file"
		}
		opts := (Filter{Fuzzy: true}).Encode(k, "")
		var a, b runtime.MemStats
		runtime.ReadMemStats(&a)
		var times, hot []float64
		var maxHeap uint64
		digest := fnv.New64a()
		for pass := 0; pass < 3; pass++ {
			for _, q := range ProfileQueries() {
				m.searchCache = nil
				start := ticks()
				r := m.Search(q, 200, mode == "enrich", opts)
				ms := float64(ticks()-start) * 1000 / float64(freq)
				times = append(times, ms)
				start = ticks()
				cached := m.Search(q, 200, mode == "enrich", opts)
				hot = append(hot, float64(ticks()-start)*1000/float64(freq))
				if cached.Total != r.Total || len(cached.Items) != len(r.Items) {
					t.Fatal("invalid cached response")
				}
				for _, it := range r.Items {
					io.WriteString(digest, it.ID)
					digest.Write([]byte{0})
				}
				runtime.ReadMemStats(&b)
				maxHeap = max(maxHeap, b.HeapAlloc)
				if pass == 0 {
					t.Logf("%s %s hits=%d %.2fms", mode, q, r.Total, ms)
				}
			}
		}
		runtime.ReadMemStats(&b)
		slices.Sort(times)
		slices.Sort(hot)
		t.Logf("%s P50 %.3f P95 %.3f max %.3f ms B/pair %d GC %d heapSampleMax %.2f MiB hotP95 %.3f ms orderedIDs %x", mode, times[len(times)/2], times[(95*len(times)-1)/100], times[len(times)-1], (b.TotalAlloc-a.TotalAlloc)/uint64(len(times)), b.NumGC-a.NumGC, float64(maxHeap)/(1<<20), hot[(95*len(hot)-1)/100], digest.Sum64())
	}
}

func TestProfileBackgroundIdentities(t *testing.T) {
	if os.Getenv("DESK_PROFILE_PE") != "1" {
		t.Skip("opt in to local executable metadata reads with DESK_PROFILE_PE=1")
	}
	m := ProfileManager(t)
	current := func() bool { return false }
	kind := (Filter{Fuzzy: true}).Encode("app", "")
	for _, q := range []string{"c", "ch"} {
		r := m.SearchInteractive(q, 200, kind, current)
		var a, b runtime.MemStats
		runtime.ReadMemStats(&a)
		begin := time.Now()
		refined, ok := RefineApplications(r, current)
		elapsed := time.Since(begin)
		if !ok {
			t.Fatal("missing identity results")
		}
		runtime.ReadMemStats(&b)
		count := 0
		again := m.SearchInteractive(q, 200, kind, current)
		for i, it := range refined.Items {
			if it.App != nil {
				count++
			}
			if r.Items[i].App != nil || it.App != again.Items[i].App {
				t.Fatal("unsafe identity reuse")
			}
		}
		t.Logf("%s identities=%d elapsed=%v allocated=%d bytes", q, count, elapsed, b.TotalAlloc-a.TotalAlloc)
	}
}
