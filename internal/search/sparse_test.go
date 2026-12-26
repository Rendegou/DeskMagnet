package search

import (
	"deskmagnet/internal/desktop"
	"fmt"
	"testing"
)

func BenchmarkDesktopQuery(b *testing.B) {
	s := desktop.Snapshot{}
	for i := 0; i < 1000; i++ {
		s.Items = append(s.Items, desktop.DesktopItem{ID: fmt.Sprint(i), Name: fmt.Sprintf("项目文档_Report_%04d.pdf", i), Ext: "PDF", Kind: desktop.KindFile, Category: "file"})
	}
	e := NewEngine()
	e.Rebuild(s)
	for q, want := range map[string]int{"report": 1000, "qzxzz": 0, "_0389": 1} {
		b.Run(q, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				r := e.Query("all", "all", q)
				if len(r.Items) != want || r.Items == nil {
					b.Fatal(r.Total)
				}
			}
		})
	}
}
