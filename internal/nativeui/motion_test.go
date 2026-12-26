package nativeui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"deskmagnet/internal/desktop"
)

// TestTagCreatorFlyAndLand covers a new tag's full motion chain: the creator
// card opens anchored near "+", submitting an empty name shakes without
// creating, a valid name spawns the flying chip, and once the chip lands the
// tag pill is persisted and "+" re-appears.
func TestTagCreatorFlyAndLand(t *testing.T) {
	sb := newStubBackend()
	ctrl := NewController(sb)
	tt := ui.NewTester(ctrl.View, 912, 576)

	ctrl.OnVisibility(true)
	tt.Advance(600 * time.Millisecond)
	tt.Frame()

	before := len(ctrl.tags.Peek())
	if err := tt.Click("开发"); err != nil {
		t.Fatalf("click tag before creating: %v", err)
	}
	tt.Frame()

	ctrl.openTagCreator()
	tt.Frame()
	if !tt.HasText("新建标签") {
		t.Fatal("expected tag creator card")
	}

	// Empty name: shake only, no new tag, card stays open.
	if err := tt.Click("添加"); err != nil {
		t.Fatalf("click add with empty name: %v", err)
	}
	tt.Frame()
	if ctrl.tagCreatorOpen.Peek() != true || len(ctrl.tags.Peek()) != before {
		t.Fatalf("empty submit must keep creator open and tags unchanged, open=%v tags=%d", ctrl.tagCreatorOpen.Peek(), len(ctrl.tags.Peek()))
	}

	// Valid name: creates the tag, closes the card, hides "+" while the chip flies.
	ctrl.tagCreatorName.Set("临时")
	tt.Frame()
	if err := tt.Click("添加"); err != nil {
		t.Fatalf("click add: %v", err)
	}
	tt.Frame()
	got := ctrl.tags.Peek()
	if len(got) != before+1 {
		t.Fatalf("expected new tag persisted, got %d tags", len(got))
	}
	if ctrl.tagCreatorOpen.Peek() {
		t.Fatal("creator card should close after submit")
	}
	if ctrl.tagAddVisible.Peek() {
		t.Fatal("expected + button hidden while flying chip is in flight")
	}
	if fly := ctrl.tagFly.Peek(); !fly.Visible {
		t.Fatal("expected tag fly overlay to spawn")
	}

	// Advance through measure -> 620ms flight -> landing feedback.
	for i := 0; i < 12; i++ {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	if ctrl.tagFly.Peek().Visible {
		t.Fatal("expected flying chip to finish")
	}
	if !ctrl.tagAddVisible.Peek() {
		t.Fatal("expected + button restored after landing")
	}
	if ctrl.category.Peek() != got[len(got)-1].ID {
		t.Fatalf("expected new tag selected after landing, category=%q", ctrl.category.Peek())
	}
}

// TestInboxDrawerQuickOrganize verifies the drawer pills, pinning and
// "全部已阅" wiring against the stub backend.
func TestInboxDrawerQuickOrganize(t *testing.T) {
	sb := newStubBackend()
	sb.snap.Items = append(sb.snap.Items,
		desktop.DesktopItem{ID: "new1", Name: "NewTool", Path: `C:/Users/Test/Desktop/NewTool.lnk`, Kind: desktop.KindApp, Category: "file", IsNew: true},
		desktop.DesktopItem{ID: "new2", Name: "NewGame", Path: `C:/Users/Test/Desktop/NewGame.lnk`, Kind: desktop.KindApp, Category: "game", IsNew: true},
	)
	sb.snap.TotalCount = len(sb.snap.Items)
	sb.eng.Rebuild(sb.snap)

	ctrl := NewController(sb)
	tt := ui.NewTester(ctrl.View, 912, 576)
	ctrl.OnVisibility(true)
	tt.Advance(600 * time.Millisecond)
	tt.Frame()

	if err := tt.Click("新增 2"); err != nil {
		t.Fatalf("click inbox pill: %v", err)
	}
	tt.Frame()
	if !ctrl.inboxOpen.Peek() {
		t.Fatal("expected inbox drawer open")
	}
	if !tt.HasText("快速归类") || !tt.HasText("NewTool") {
		t.Fatalf("expected inbox drawer content, texts=%v", tt.Texts())
	}
	// Nav next updates index and shows the second new item.
	if err := tt.Click("查看目录"); err == nil {
		t.Fatal("non-folder item must not show 查看目录")
	}
	ctrl.inboxIdx.Set(1)
	tt.Frame()
	if !tt.HasText("NewGame") {
		t.Fatal("expected second new item after navigation")
	}
	// Pin chip calls OrganizeNewItem(id, cat, !pinned).
	if err := tt.Click("置顶"); err != nil {
		t.Fatalf("click pin chip: %v", err)
	}
	tt.Frame()
	deadline := time.Now().Add(2 * time.Second)
	for len(sb.organizeCalls) == 0 && time.Now().Before(deadline) {
		tt.Frame()
	}
	if len(sb.organizeCalls) == 0 {
		t.Fatal("expected OrganizeNewItem from pin chip")
	}
	call := sb.organizeCalls[0]
	if call.ID != "new2" || !call.Pinned {
		t.Fatalf("unexpected pin call: %+v", call)
	}

	// 全部已阅 dismisses all with nil filter, closes the drawer.
	if err := tt.Click("全部已阅"); err != nil {
		t.Fatalf("click dismiss all: %v", err)
	}
	tt.Frame()
	if ctrl.inboxOpen.Peek() {
		t.Fatal("expected drawer closed after dismiss all")
	}
	deadline = time.Now().Add(2 * time.Second)
	for sb.dismissCount == 0 && time.Now().Before(deadline) {
		tt.Frame()
	}
	if sb.dismissCount == 0 {
		t.Fatal("expected DismissNewItems call")
	}
	if ids := sb.dismissCalls[0]; ids != nil {
		t.Fatalf("dismiss all should pass nil ids, got %v", ids)
	}
}

// TestKeyboardWrapAndSearchArrows checks in-page wrapping and that arrows in
// the search box do not flip pages unless Alt is held.
func TestKeyboardWrapAndSearchArrows(t *testing.T) {
	sb := newStubBackend()
	items := make([]desktop.DesktopItem, 0, 26)
	for i := 0; i < 26; i++ {
		items = append(items, desktop.DesktopItem{
			ID:       fmt.Sprintf("k-%02d", i),
			Name:     fmt.Sprintf("Key-%02d", i),
			Path:     fmt.Sprintf(`C://Users//Test//Desktop//Key-%02d.lnk`, i),
			Kind:     desktop.KindApp,
			Category: "dev",
		})
	}
	sb.snap.Items = items
	sb.snap.TotalCount = len(items)
	sb.eng.Rebuild(sb.snap)
	ctrl := NewController(sb)
	tt := ui.NewTester(ctrl.View, 912, 576)
	ctrl.OnVisibility(true)
	tt.Advance(600 * time.Millisecond)
	tt.Frame()

	count := len(ctrl.results.Peek())
	if count < 3 {
		t.Fatalf("need at least 3 results, got %d", count)
	}
	if ctrl.category.Peek() != "all" || ctrl.typeTab.Peek() != ResultTypeApp {
		t.Fatalf("unexpected initial filters: category=%q type=%q", ctrl.category.Peek(), ctrl.typeTab.Peek())
	}
	ps := ctrl.pageSizePeek()
	pageCount := min(ps, count)

	ctrl.selectedIdx.Set(0)
	ctrl.kbdNav.Set(false)
	tt.Frame()
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if ctrl.selectedIdx.Peek() != pageCount-5 {
		t.Fatalf("ArrowUp should wrap to last row in the same column (%d), got %d", pageCount-5, ctrl.selectedIdx.Peek())
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if ctrl.selectedIdx.Peek() != 0 {
		t.Fatalf("ArrowDown should wrap to first item, got %d", ctrl.selectedIdx.Peek())
	}

	// Focus search: plain arrows must not flip page, Alt+arrows do.
	if !ctrl.searchInput.Valid() {
		t.Fatal("search input should be built")
	}
	ctrl.searchInput.Focus()
	tt.Frame()
	seq0 := ctrl.pageSlideSeq.Peek()
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if ctrl.page.Peek() != 0 || ctrl.pageSlideSeq.Peek() != seq0 {
		t.Fatalf("plain ArrowRight inside search must not flip, page=%d seq=%d", ctrl.page.Peek(), ctrl.pageSlideSeq.Peek())
	}
	tt.Key(ui.Alt, ui.KeyRight)
	tt.Frame()
	if ctrl.page.Peek() != 1 {
		t.Fatalf("Alt+ArrowRight should flip page, got %d", ctrl.page.Peek())
	}
}
