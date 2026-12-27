//go:build windows && desk_profile

package nativeui

import (
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"deskmagnet/internal/driveindex"
	"github.com/egoist/mygo/ui"
)

type replayBackend struct {
	*stubBackend
	m     *driveindex.Manager
	calls atomic.Int64
}

func (b *replayBackend) SearchDrives(q string, limit int, kind string, canceled func() bool) driveindex.DriveSearchResponse {
	r := b.m.SearchInteractive(q, limit, kind, canceled)
	b.calls.Add(1)
	return r
}

// TestRealIndexFrameReplay uses a simulated UI clock, stub desktop and no GPU presentation.
func TestRealIndexFrameReplay(t *testing.T) {
	m := driveindex.ProfileManager(t)
	b := &replayBackend{stubBackend: newStubBackend(), m: m}
	b.cfg.AutoCheck = false
	c := NewController(b)
	tt := ui.NewTester(c.View, 912, 576)
	c.OnVisibility(true)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	for _, mode := range []ResultType{ResultTypeApp, ResultTypeFile} {
		c.query.Set("")
		tt.Frame()
		c.typeTab.Set(mode)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		for pass := 0; pass < 2; pass++ {
			var samples []time.Duration
			var peak uint64
			var ms runtime.MemStats
			for _, q := range driveindex.ProfileQueries() {
				n := b.calls.Load()
				start := time.Now()
				last := start
				c.query.Set(q)
				tt.Frame()
				for (b.calls.Load() == n || c.drivePending.Peek() || !c.driveMerged.Peek()) && time.Since(start) < 2*time.Minute {
					time.Sleep(time.Millisecond)
					now := time.Now()
					tt.Advance(now.Sub(last))
					last = now
					tt.Frame()
				}
				tt.Frame()
				elapsed := time.Since(start)
				if !c.driveMerged.Peek() || c.drivePending.Peek() || b.calls.Load() == n {
					t.Fatal("timeout", mode, q)
				}
				samples = append(samples, elapsed)
				runtime.ReadMemStats(&ms)
				peak = max(peak, ms.HeapAlloc)
				if pass == 0 {
					t.Logf("%s %s %v count %d", mode, q, elapsed, len(c.results.Peek()))
				}
			}
			slices.Sort(samples)
			t.Logf("%s pass %d P50 %v max %v heapSampleMax %.1fMiB", mode, pass, samples[(len(samples)-1)/2], samples[len(samples)-1], float64(peak)/(1<<20))
		}
	}
	c.OnVisibility(false)
	tt.Frame()
}
