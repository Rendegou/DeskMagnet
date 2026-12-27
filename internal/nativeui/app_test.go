package nativeui

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"deskmagnet/internal/config"
	"deskmagnet/internal/desktop"
	"deskmagnet/internal/driveindex"
	"deskmagnet/internal/search"
)

type organizeCall struct {
	ID     string
	Cat    string
	Pinned bool
}

type stubBackend struct {
	snap           desktop.Snapshot
	cfg            config.Settings
	drives         []driveindex.DriveStatus
	eng            *search.Engine
	styleCalls     int
	driveSetCalls  int
	organizeCalls  []organizeCall
	dismissCalls   [][]string
	dismissCount   int
	recordingCalls []bool
	visitCalls     []string
}

func newStubBackend() *stubBackend {
	snap := desktop.Snapshot{
		DesktopPath: `C:\Users\Test\Desktop`,
		Items: []desktop.DesktopItem{
			{ID: "app1", Name: "The Binding of Isaac", Path: `C:\Users\Test\Desktop\isaac.lnk`, Kind: desktop.KindApp, Category: "game"},
			{ID: "app2", Name: "Google Chrome", Path: `C:\Users\Test\Desktop\chrome.lnk`, Kind: desktop.KindApp, Category: "daily"},
			{ID: "file1", Name: "Report.pdf", Path: `C:\Users\Test\Desktop\Report.pdf`, Kind: desktop.KindFile, Ext: "PDF", Category: "file"},
		},
		Folders: []desktop.FolderEntry{
			{ID: "f1", Name: "Study", Path: `C:\Users\Test\Desktop\Study`, Color: "#8B5CF6", DarkColor: "#7C3AED", Stamp: "book", ItemCount: 3},
		},
		TotalCount: 3,
	}
	eng := search.NewEngine()
	eng.Rebuild(snap)
	return &stubBackend{
		snap: snap,
		cfg:  config.DefaultSettings(),
		drives: []driveindex.DriveStatus{
			{Letter: "C", Label: "Windows", State: "off"},
			{Letter: "D", Label: "Data", Enabled: true, State: "ready", FileCount: 12000, IndexBytes: 4 << 20},
		},
		eng: eng,
	}
}

func (s *stubBackend) Bootstrap() BootstrapState {
	return BootstrapState{
		Snapshot:   s.snap,
		Settings:   s.cfg,
		Theme:      ThemeState{Mode: s.cfg.Theme, Resolved: "dark"},
		AppVersion: "1.1.5",
		Drives:     s.drives,
	}
}
func (s *stubBackend) Refresh() (desktop.Snapshot, error) { return s.snap, nil }
func (s *stubBackend) Search(view, category, query string) search.SearchResponse {
	return s.eng.Query(view, category, query)
}
func (s *stubBackend) SearchDrives(string, int, string, func() bool) driveindex.DriveSearchResponse {
	return driveindex.DriveSearchResponse{}
}
func (s *stubBackend) GetDriveStatuses() []driveindex.DriveStatus { return s.drives }
func (s *stubBackend) SetDriveEnabled(letter string, enabled bool) ([]driveindex.DriveStatus, error) {
	s.driveSetCalls++
	for i := range s.drives {
		if s.drives[i].Letter == letter {
			s.drives[i].Enabled = enabled
		}
	}
	return s.drives, nil
}
func (s *stubBackend) RebuildDriveIndex(string) {}
func (s *stubBackend) ListDirectory(p string) (desktop.DirectoryListing, error) {
	return desktop.DirectoryListing{Path: p, Name: "Study"}, nil
}
func (s *stubBackend) RenameFolder(p, n string) (string, error)  { return p, nil }
func (s *stubBackend) LaunchItem(string) error                   { return nil }
func (s *stubBackend) OpenFolderInExplorer(string) error         { return nil }
func (s *stubBackend) OpenPath(string) error                     { return nil }
func (s *stubBackend) RevealItem(string) error                   { return nil }
func (s *stubBackend) RevealPath(string) error                   { return nil }
func (s *stubBackend) CopyPath(string) error                     { return nil }
func (s *stubBackend) CopyRawPath(string) error                  { return nil }
func (s *stubBackend) TrashItem(string) (bool, error)            { return false, nil }
func (s *stubBackend) OpenSystem(string) error                   { return nil }
func (s *stubBackend) RunSystemAction(string) error              { return nil }
func (s *stubBackend) GetRecycleBinInfo() desktop.RecycleBinInfo { return desktop.RecycleBinInfo{} }
func (s *stubBackend) EmptyRecycleBin() (bool, error)            { return false, nil }
func (s *stubBackend) HidePanel()                                {}
func (s *stubBackend) ResetPosition()                            {}
func (s *stubBackend) UpdateSettings(next config.Settings) (SettingsResult, error) {
	s.cfg = next
	return SettingsResult{Settings: next, Theme: ThemeState{Mode: next.Theme, Resolved: "dark"}, HotkeyActive: true}, nil
}
func (s *stubBackend) SetHotkeyRecording(on bool) {
	s.recordingCalls = append(s.recordingCalls, on)
}
func (s *stubBackend) SetRailExpanded(bool) error { return nil }
func (s *stubBackend) DismissNewItems(ids []string) error {
	s.dismissCalls = append(s.dismissCalls, ids)
	s.dismissCount++
	return nil
}
func (s *stubBackend) OrganizeNewItem(id, cat string, pinned bool) error {
	s.organizeCalls = append(s.organizeCalls, organizeCall{ID: id, Cat: cat, Pinned: pinned})
	return nil
}
func (s *stubBackend) VisitFolder(id string) error {
	s.visitCalls = append(s.visitCalls, id)
	return nil
}
func (s *stubBackend) SetFolderStyle(string, string, string) error { s.styleCalls++; return nil }
func (s *stubBackend) TogglePin(string) (bool, error)              { return true, nil }
func (s *stubBackend) SetItemCategory(string, string) error        { return nil }
func (s *stubBackend) GetIconPNG(context.Context, string, string, string, string) ([]byte, error) {
	return nil, nil
}
func (s *stubBackend) CheckUpdate() (UpdateInfo, error) { return UpdateInfo{}, nil }
func (s *stubBackend) DownloadUpdate(string) error      { return nil }
func (s *stubBackend) UpdateProgress() UpdateProgress   { return UpdateProgress{} }
func (s *stubBackend) InstallUpdate() error             { return nil }
func (s *stubBackend) Quit()                            {}

func TestNativeGPUViewNavigationAndSettings(t *testing.T) {
	sb := newStubBackend()
	ctrl := NewController(sb)
	tt := ui.NewTester(ctrl.View, 912, 576)

	ctrl.OnVisibility(true)
	tt.Frame()

	if !tt.HasText("Google Chrome") {
		t.Fatal("expected Google Chrome tile on initial app tab")
	}
	if !tt.HasText("Study") {
		t.Fatal("expected Study folder in left rail")
	}

	// Verify right-click custom clamped context menu on folder opens with embedded 3D enamel palette and zero clipping
	if err := tt.RightClick("Study"); err != nil {
		t.Fatalf("right-click Study: %v", err)
	}
	tt.Frame()
	if !tt.HasText("冰箱贴色盘") || !tt.HasText("重命名文件夹…") || !tt.HasText("移至回收站…") {
		t.Fatal("expected folder right-click context menu with embedded 3D enamel palette and all items visible")
	}
	if topBox, ok := tt.Find("在资源管理器中打开"); !ok || topBox.Y < 0 {
		t.Fatalf("expected top folder menu item inside viewport, got ok=%v box=%+v", ok, topBox)
	}
	if botBox, ok := tt.Find("移至回收站…"); !ok || botBox.Y+botBox.H > 576 {
		t.Fatalf("expected bottom folder menu item inside 576px viewport with zero scroll, got ok=%v box=%+v", ok, botBox)
	}
	if sb.styleCalls != 0 {
		t.Fatalf("opening folder context menu must not mutate folder style, got %d calls", sb.styleCalls)
	}
	ctrl.closeContextMenu()
	tt.Frame()

	// Switch to File tab and verify Report.pdf renders
	if err := tt.Click("文件"); err != nil {
		t.Fatalf("click file tab: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Report.pdf") {
		t.Fatal("expected Report.pdf on file tab")
	}

	// Switch to Settings and cycle through all 4 tabs
	ctrl.setView("__settings__")
	tt.Frame()
	if !tt.HasText("呼出与收起快捷键") {
		t.Fatal("expected General settings tab")
	}

	if err := tt.Click("外观与桌面"); err != nil {
		t.Fatalf("click appearance tab: %v", err)
	}
	tt.Frame()
	if !tt.HasText("快捷方式图标风格") {
		t.Fatal("expected Appearance settings tab")
	}

	if err := tt.Click("磁盘索引"); err != nil {
		t.Fatalf("click drives tab: %v", err)
	}
	tt.Frame()
	if !tt.HasText("过滤开发缓存与系统冗余目录") {
		t.Fatal("expected Drives settings tab")
	}

	if err := tt.Click("语言与更新"); err != nil {
		t.Fatalf("click updates tab: %v", err)
	}
	tt.Frame()
	if !tt.HasText("界面语言") || !tt.HasText("DESKMAGNET") || !tt.HasText("检查更新") {
		t.Fatal("expected Language & Updates Hero settings tab")
	}

	// Open Folder Customizer dialog
	ctrl.editingFolderID.Set("f1")
	tt.Frame()
	if !tt.HasText("自定义贴纸") {
		t.Fatal("expected Folder Customizer dialog")
	}
	ctrl.editingFolderID.Set("")
	tt.Frame()

	// Open New Custom Tag dialog
	ctrl.tagCreatorOpen.Set(true)
	tt.Frame()
	if !tt.HasText("新建标签") {
		t.Fatal("expected New Custom Tag dialog")
	}
	ctrl.tagCreatorOpen.Set(false)
	tt.Frame()

	// Open Folder Rename dialog and verify live preview
	ctrl.renamingFolder.Set(`C:\Users\Test\Desktop\Study`)
	tt.Frame()
	if !tt.HasText("重命名文件夹") || !tt.HasText("→") {
		t.Fatal("expected Folder Rename dialog with path preview")
	}
	ctrl.renamingFolder.Set("")
	tt.Frame()

	// Verify bilingual release notes parser
	raw := "## 简体中文\n- 优化一\n- 优化二\n## English\n- Improvement A\n- Improvement B\n"
	if got := parseLocalizedNotes(raw, "zh"); got != "优化一 · 优化二" {
		t.Fatalf("zh notes mismatch: %q", got)
	}
	if got := parseLocalizedNotes(raw, "en"); got != "Improvement A · Improvement B" {
		t.Fatalf("en notes mismatch: %q", got)
	}
}

func TestTagDragReorder(t *testing.T) {
	sb := newStubBackend()
	ctrl := NewController(sb)
	tt := ui.NewTester(ctrl.View, 912, 576)

	ctrl.OnVisibility(true)
	tt.Frame()

	// Let the island open animation settle before measuring window-space bounds.
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	devBox, ok := tt.Find("开发")
	if !ok {
		t.Fatal("expected 开发 tag pill bounds")
	}
	gameBox, ok := tt.Find("游戏")
	if !ok {
		t.Fatal("expected 游戏 tag pill bounds")
	}

	t.Logf("devBox=%+v gameBox=%+v devPill=%+v gamePill=%+v", devBox, gameBox, ctrl.tagPillEls["dev"].LayoutBounds(), ctrl.tagPillEls["game"].LayoutBounds())
	from := ui.Point{X: devBox.X + devBox.W/2, Y: devBox.Y + devBox.H/2}
	// Drag past 游戏's horizontal center so magnet drag (02) inserts 开发 after 游戏.
	to := ui.Point{X: gameBox.X + gameBox.W - 2, Y: gameBox.Y + gameBox.H/2}
	tt.Drag(from, to)
	tt.Frame()

	got := ctrl.tags.Peek()
	if len(got) < 4 || got[0].ID == "dev" || got[len(got)-1].ID != "dev" {
		t.Fatalf("expected 'dev' tag dragged to end, got order: %+v", got)
	}
}

func TestSettingsAllTabsAndControls(t *testing.T) {
	sb := newStubBackend()
	ctrl := NewController(sb)
	tt := ui.NewTester(ctrl.View, 912, 576)

	ctrl.OnVisibility(true)
	ctrl.setView("__settings__")
	tt.Frame()

	// Tab 0: General & Hotkey presets + scope choice pills
	if err := tt.Click("Ctrl+K"); err != nil {
		t.Fatalf("click Ctrl+K preset: %v", err)
	}
	tt.Frame()
	if ctrl.settings.Peek().Hotkey != "Ctrl+K" {
		t.Fatalf("expected Hotkey=Ctrl+K, got %q", ctrl.settings.Peek().Hotkey)
	}
	if err := tt.Click("全局界面"); err != nil {
		t.Fatalf("click 全局界面: %v", err)
	}
	tt.Frame()
	if ctrl.settings.Peek().HotkeyScope != config.ScopeGlobal {
		t.Fatalf("expected ScopeGlobal, got %q", ctrl.settings.Peek().HotkeyScope)
	}

	// Tab 1: Appearance theme + icon style choice pills
	if err := tt.Click("外观与桌面"); err != nil {
		t.Fatalf("click 外观与桌面: %v", err)
	}
	tt.Frame()
	if err := tt.Click("浅色"); err != nil {
		t.Fatalf("click 浅色: %v", err)
	}
	tt.Frame()
	if ctrl.settings.Peek().Theme != config.ThemeLight {
		t.Fatalf("expected ThemeLight, got %q", ctrl.settings.Peek().Theme)
	}
	if err := tt.Click("原生直出"); err != nil {
		t.Fatalf("click 原生直出: %v", err)
	}
	tt.Frame()
	if ctrl.settings.Peek().IconStyle != config.IconStyleNative {
		t.Fatalf("expected IconStyleNative, got %q", ctrl.settings.Peek().IconStyle)
	}

	// Tab 2: Drives tab must NOT trigger spurious SetDriveEnabled on mount
	if err := tt.Click("磁盘索引"); err != nil {
		t.Fatalf("click 磁盘索引: %v", err)
	}
	tt.Frame()
	if sb.driveSetCalls != 0 {
		t.Fatalf("opening Drives tab must not call SetDriveEnabled on mount, got %d", sb.driveSetCalls)
	}

	// Tab 3: Language & Updates live language switch
	if err := tt.Click("语言与更新"); err != nil {
		t.Fatalf("click 语言与更新: %v", err)
	}
	tt.Frame()
	if err := tt.Click("English"); err != nil {
		t.Fatalf("click English: %v", err)
	}
	tt.Frame()
	if ctrl.settings.Peek().Language != "en" || !tt.HasText("Preferences") {
		t.Fatalf("expected live English switch, lang=%q", ctrl.settings.Peek().Language)
	}
	if err := tt.Click("简体中文"); err != nil {
		t.Fatalf("click 简体中文: %v", err)
	}
	tt.Frame()
	if ctrl.settings.Peek().Language != "zh" || !tt.HasText("偏好设置") {
		t.Fatalf("expected live Chinese switch, lang=%q", ctrl.settings.Peek().Language)
	}
}

func TestPageSlideAndTagFlipTransitions(t *testing.T) {
	items := make([]desktop.DesktopItem, 0, 26)
	for i := 0; i < 26; i++ {
		cat := "daily"
		if i%3 == 0 {
			cat = "dev"
		}
		items = append(items, desktop.DesktopItem{
			ID:       fmt.Sprintf("item-%02d", i),
			Name:     fmt.Sprintf("App-%02d", i),
			Path:     fmt.Sprintf(`C:\Users\Test\Desktop\App-%02d.lnk`, i),
			Kind:     desktop.KindApp,
			Category: cat,
		})
	}
	stub := newStubBackend()
	stub.snap.Items = items
	stub.snap.TotalCount = len(items)
	stub.eng.Rebuild(stub.snap)
	ctrl := NewController(stub)
	tt := ui.NewTester(ctrl.View, 912, 576)
	ctrl.OnVisibility(true)
	ctrl.refreshResults()
	tt.Frame()

	// Page flip next -> pageSlideSeq increments with dir +1
	seq0 := ctrl.pageSlideSeq.Peek()
	ctrl.flipPage(1)
	tt.Frame()
	if ctrl.page.Peek() != 1 || ctrl.pageSlideDir != 1 || ctrl.pageSlideSeq.Peek() != seq0+1 {
		t.Fatalf("expected forward page slide, got page=%d dir=%d seq=%d", ctrl.page.Peek(), ctrl.pageSlideDir, ctrl.pageSlideSeq.Peek())
	}
	if !tt.HasText("App-20") {
		t.Fatalf("expected page 2 tile App-20 visible")
	}

	// Page flip prev -> pageSlideSeq increments with dir -1
	ctrl.flipPage(-1)
	tt.Frame()
	if ctrl.page.Peek() != 0 || ctrl.pageSlideDir != -1 || ctrl.pageSlideSeq.Peek() != seq0+2 {
		t.Fatalf("expected backward page slide, got page=%d dir=%d seq=%d", ctrl.page.Peek(), ctrl.pageSlideDir, ctrl.pageSlideSeq.Peek())
	}

	// Tag switch keeps pageSlideSeq intact so keyed ui.For runs live FLIP Position glide
	seqBeforeTag := ctrl.pageSlideSeq.Peek()
	if err := tt.Click("开发"); err != nil {
		t.Fatalf("click 开发 tag: %v", err)
	}
	tt.Frame()
	if ctrl.category.Peek() != "dev" {
		t.Fatalf("expected dev category, got %q", ctrl.category.Peek())
	}
	if ctrl.pageSlideSeq.Peek() != seqBeforeTag {
		t.Fatalf("tag switch must keep pageSlideSeq stable for FLIP glide, got %d vs %d", ctrl.pageSlideSeq.Peek(), seqBeforeTag)
	}
	if !tt.HasText("App-00") || !tt.HasText("App-03") {
		t.Fatalf("expected dev tiles visible after FLIP tag switch")
	}
}

func (s *stubBackend) ApplyCategories(changes, expected config.Categories) (config.Categories, error) {
	previous := config.Categories{}
	for id := range changes {
		previous[id] = ""
	}
	return previous, nil
}
