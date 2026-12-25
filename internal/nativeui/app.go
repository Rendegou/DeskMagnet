package nativeui

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"deskmagnet/internal/config"
	"deskmagnet/internal/desktop"
	"deskmagnet/internal/driveindex"
	"deskmagnet/internal/search"
)

const (
	pageSizeFull       = 20 // 5 cols x 4 rows — strictly zero scrollbars
	pageSizeInbox      = 15 // 5 cols x 3 rows when inbox drawer is open
	railFoldersPerPage = 4  // Home + 4 folders + pager + system dock -> zero scrollbars
	wheelCooldown      = 180 * time.Millisecond
)

// DirViewState represents one directory opened in-app.
type DirViewState struct {
	Path    string
	Name    string
	Loading bool
	Error   string
	Listing desktop.DirectoryListing
	Filter  string
}

// UpdateUIState tracks in-app GitHub Release updater state.
type UpdateUIState struct {
	Phase    string // "idle" | "checking" | "latest" | "available" | "downloading" | "ready" | "installing" | "failed"
	Info     UpdateInfo
	Progress UpdateProgress
	Error    string
}

// RailTooltipState describes the collapsed-rail floating hover bubble.
type RailTooltipState struct {
	Visible  bool
	Title    string
	Sub      string
	AnchorY  float32
}

// Controller owns all reactive state and builds DeskMagnet's GPU-native Direct3D 11 view.
type TagGhostState struct {
	Visible  bool
	Settling bool
	TagID    string
	Label    string
	ColorHex string
	X, Y     float32
	W, H     float32
}

type TagRippleState struct {
	Visible  bool
	Expanded bool
	ColorHex string
	X, Y     float32
	W, H     float32
}

type Controller struct {
	backend Backend
	postMu  sync.Mutex
	postFn  func(func())

	// Reactive signals read by GPU-native UI bindings
	panelOpen   *ui.Signal[bool]
	snapshot    *ui.Signal[desktop.Snapshot]
	settings    *ui.Signal[config.Settings]
	theme       *ui.Signal[ThemeState]
	drives      *ui.Signal[[]driveindex.DriveStatus]
	hotkeyError *ui.Signal[string]
	appVersion  string

	railExpanded *ui.Signal[bool]
	railPage     *ui.Signal[int]
	railTooltip  *ui.Signal[RailTooltipState]
	activeView   *ui.Signal[string] // "all" | folder.ID | "__settings__"
	settingsTab  *ui.Signal[int]    // 0=general, 1=appearance, 2=drives, 3=updates
	category     *ui.Signal[string] // "all" | tag.ID
	tags         *ui.Signal[[]config.DesktopTag]
	typeTab      *ui.Signal[ResultType]
	query        *ui.Signal[string]
	page         *ui.Signal[int]
	pageSlideSeq *ui.Signal[uint64]
	pageSlideDir int
	selectedIdx  *ui.Signal[int]
	kbdNav       *ui.Signal[bool]
	inboxOpen    *ui.Signal[bool]
	inboxIdx     *ui.Signal[int]

	tagCreatorOpen *ui.Signal[bool]
	dragTagID      *ui.Signal[string]
	dragOverTagID  *ui.Signal[string]
	tagGhost       *ui.Signal[TagGhostState]
	tagRipple      *ui.Signal[TagRippleState]
	tagLandedID    *ui.Signal[string]
	tagPillEls     map[string]ui.Element
	suppressTagClk time.Time
	tagLandSeq     atomic.Uint64

	results      *ui.Signal[[]search.SearchResult]
	drivePending *ui.Signal[bool]
	driveMerged  *ui.Signal[bool]

	dirView   *ui.Signal[*DirViewState]
	dirStack  []*DirViewState
	dirFilter *ui.Signal[string]

	editingFolderID *ui.Signal[string]
	renamingFolder  *ui.Signal[string] // path being renamed on disk
	ctxMenu         *ui.Signal[*ContextMenuState]
	toastText       *ui.Signal[string]
	updateState     *ui.Signal[UpdateUIState]
	shortcutSig     *ui.Signal[ui.KeyShortcut]

	rootEl      ui.Element
	searchInput ui.Element
	icons       *IconCache

	railWheelAt time.Time
	gridWheelAt time.Time

	searchSeq   atomic.Uint64
	toastSeq    atomic.Uint64
	settingsSeq atomic.Uint64
	settingsMu  sync.Mutex
}

// NewController constructs the GPU-native DeskMagnet UI controller bound to backend.
func NewController(backend Backend) *Controller {
	_ = RegisterEmbeddedFonts()
	boot := backend.Bootstrap()
	savedKey, _ := ui.ParseKeyShortcut(boot.Settings.Hotkey)
	tags := boot.Settings.DesktopTags
	if len(tags) == 0 {
		tags = config.DefaultDesktopTags()
	}

	c := &Controller{
		backend:         backend,
		panelOpen:       ui.NewSignal(false),
		snapshot:        ui.NewSignalFunc(boot.Snapshot, nil),
		settings:        ui.NewSignalFunc(boot.Settings, nil),
		theme:           ui.NewSignal(boot.Theme),
		drives:          ui.NewSignalFunc(boot.Drives, nil),
		hotkeyError:     ui.NewSignal(boot.HotkeyError),
		appVersion:      boot.AppVersion,
		railExpanded:    ui.NewSignal(boot.Settings.RailExpanded),
		railPage:        ui.NewSignal(0),
		railTooltip:     ui.NewSignal(RailTooltipState{}),
		activeView:      ui.NewSignal("all"),
		settingsTab:     ui.NewSignal(0),
		category:        ui.NewSignal("all"),
		tags:            ui.NewSignalFunc(slices.Clone(tags), nil),
		typeTab:         ui.NewSignal(ResultTypeApp),
		query:           ui.NewSignal(""),
		page:            ui.NewSignal(0),
		pageSlideSeq:    ui.NewSignal(uint64(0)),
		selectedIdx:     ui.NewSignal(0),
		kbdNav:          ui.NewSignal(false),
		inboxOpen:       ui.NewSignal(false),
		inboxIdx:        ui.NewSignal(0),
		tagCreatorOpen:  ui.NewSignal(false),
		dragTagID:       ui.NewSignal(""),
		dragOverTagID:   ui.NewSignal(""),
		tagGhost:        ui.NewSignal(TagGhostState{}),
		tagRipple:       ui.NewSignal(TagRippleState{}),
		tagLandedID:     ui.NewSignal(""),
		tagPillEls:      make(map[string]ui.Element, 8),
		results:         ui.NewSignalFunc([]search.SearchResult(nil), nil),
		drivePending:    ui.NewSignal(false),
		driveMerged:     ui.NewSignal(false),
		dirView:         ui.NewSignalFunc[*DirViewState](nil, nil),
		dirFilter:       ui.NewSignal(""),
		editingFolderID: ui.NewSignal(""),
		renamingFolder:  ui.NewSignal(""),
		ctxMenu:         ui.NewSignalFunc[*ContextMenuState](nil, nil),
		toastText:       ui.NewSignal(""),
		updateState:     ui.NewSignalFunc(UpdateUIState{Phase: "idle"}, nil),
		shortcutSig:     ui.NewSignal(savedKey),
	}
	c.icons = NewIconCache(backend, c.Post)
	return c
}

// Post safely dispatches fn onto the mygo UI main thread from any goroutine.
func (c *Controller) Post(fn func()) {
	c.postMu.Lock()
	p := c.postFn
	c.postMu.Unlock()
	if p != nil {
		p(fn)
	}
}

func (c *Controller) isDark() bool {
	return c.theme.Get().Resolved == "dark"
}

func (c *Controller) isDarkPeek() bool {
	return c.theme.Peek().Resolved == "dark"
}

func (c *Controller) t(zh string) string {
	return tr(c.settings.Get().Language, zh)
}

func (c *Controller) tPeek(zh string) string {
	return tr(c.settings.Peek().Language, zh)
}

func (c *Controller) tagLabel(tag config.DesktopTag) string {
	if tag.Builtin {
		if tag.ID == "ai" {
			return "AI"
		}
		return c.t(tag.Name)
	}
	return tag.Name
}

func (c *Controller) tagLabelPeek(tag config.DesktopTag) string {
	if tag.Builtin {
		if tag.ID == "ai" {
			return "AI"
		}
		return c.tPeek(tag.Name)
	}
	return tag.Name
}

func (c *Controller) persistTags(next []config.DesktopTag) {
	cloned := slices.Clone(next)
	c.tags.Set(cloned)
	c.updateSettings(func(cfg *config.Settings) {
		cfg.DesktopTags = cloned
	}, "")
}

func (c *Controller) tagByID(tid string, peek bool) (config.DesktopTag, bool) {
	var tags []config.DesktopTag
	if peek {
		tags = c.tags.Peek()
	} else {
		tags = c.tags.Get()
	}
	for _, t := range tags {
		if t.ID == tid {
			return t, true
		}
	}
	return config.DesktopTag{}, false
}

func (c *Controller) updateTagOrderForPointer(dragID string, pointerCenterX float32) {
	cur := c.tags.Peek()
	if len(cur) < 2 {
		return
	}
	siblings := make([]string, 0, len(cur)-1)
	byID := make(map[string]config.DesktopTag, len(cur))
	oldOrder := make([]string, len(cur))
	for i, t := range cur {
		oldOrder[i] = t.ID
		byID[t.ID] = t
		if t.ID != dragID {
			siblings = append(siblings, t.ID)
		}
	}
	insertIdx := 0
	for insertIdx < len(siblings) {
		el, ok := c.tagPillEls[siblings[insertIdx]]
		if !ok || !el.Valid() {
			break
		}
		r := el.LayoutBounds()
		if r.X+r.W/2 >= pointerCenterX {
			break
		}
		insertIdx++
	}
	nextIDs := make([]string, 0, len(cur))
	nextIDs = append(nextIDs, siblings[:insertIdx]...)
	nextIDs = append(nextIDs, dragID)
	nextIDs = append(nextIDs, siblings[insertIdx:]...)

	changed := false
	for i := range nextIDs {
		if nextIDs[i] != oldOrder[i] {
			changed = true
			break
		}
	}
	if !changed {
		return
	}
	next := make([]config.DesktopTag, 0, len(nextIDs))
	for _, id := range nextIDs {
		if t, ok := byID[id]; ok {
			next = append(next, t)
		}
	}
	c.tags.Set(next)
}

func (c *Controller) finishMagneticTagDrag(tid string, slot ui.Rect, colorHex string) {
	c.persistTags(c.tags.Peek())
	curGhost := c.tagGhost.Peek()
	seq := c.tagLandSeq.Add(1)

	if curGhost.Visible && slot.W > 0 {
		// 磁吸归位：ghost glides back into the exact target slot with slight magnetic snap
		curGhost.Settling = true
		curGhost.X = slot.X
		curGhost.Y = slot.Y
		curGhost.W = slot.W
		curGhost.H = slot.H
		c.tagGhost.Set(curGhost)
		time.AfterFunc(175*time.Millisecond, func() {
			c.Post(func() {
				if c.tagLandSeq.Load() != seq {
					return
				}
				c.tagGhost.Set(TagGhostState{})
				c.dragTagID.Set("")
				c.dragOverTagID.Set("")
				c.triggerTagLandAndRipple(tid, slot, colorHex, seq)
			})
		})
		return
	}

	c.tagGhost.Set(TagGhostState{})
	c.dragTagID.Set("")
	c.dragOverTagID.Set("")
	if slot.W > 0 {
		c.triggerTagLandAndRipple(tid, slot, colorHex, seq)
	}
}

func (c *Controller) triggerTagLandAndRipple(tid string, slot ui.Rect, colorHex string, seq uint64) {
	c.tagLandedID.Set(tid)
	if colorHex == "" {
		colorHex = "#A78BFA"
	}
	c.tagRipple.Set(TagRippleState{
		Visible:  true,
		Expanded: false,
		ColorHex: colorHex,
		X:        slot.X,
		Y:        slot.Y,
		W:        slot.W,
		H:        slot.H,
	})
	time.AfterFunc(16*time.Millisecond, func() {
		c.Post(func() {
			if c.tagLandSeq.Load() != seq {
				return
			}
			r := c.tagRipple.Peek()
			if r.Visible {
				r.Expanded = true
				c.tagRipple.Set(r)
			}
		})
	})
	time.AfterFunc(220*time.Millisecond, func() {
		c.Post(func() {
			if c.tagLandedID.Peek() == tid {
				c.tagLandedID.Set("")
			}
		})
	})
	time.AfterFunc(390*time.Millisecond, func() {
		c.Post(func() {
			if c.tagLandSeq.Load() == seq {
				c.tagRipple.Set(TagRippleState{})
			}
		})
	})
}

func (c *Controller) reorderTag(fromID, toID string, persist bool) {
	if fromID == "" || toID == "" || fromID == toID {
		return
	}
	cur := slices.Clone(c.tags.Peek())
	fromIdx := slices.IndexFunc(cur, func(t config.DesktopTag) bool { return t.ID == fromID })
	toIdx := slices.IndexFunc(cur, func(t config.DesktopTag) bool { return t.ID == toID })
	if fromIdx < 0 || toIdx < 0 || fromIdx == toIdx {
		return
	}
	moved := cur[fromIdx]
	cur = slices.Delete(cur, fromIdx, fromIdx+1)
	cur = slices.Insert(cur, toIdx, moved)
	if persist {
		c.persistTags(cur)
	} else {
		c.tags.Set(cur)
	}
}

func (c *Controller) ClearIconCache() {
	if c.icons != nil {
		c.icons.Clear()
	}
}

func (c *Controller) OnSnapshot(snap desktop.Snapshot) {
	c.Post(func() {
		c.snapshot.Set(snap)
		c.refreshResults()
	})
}

func (c *Controller) OnSettings(cfg config.Settings) {
	c.Post(func() {
		c.settings.Set(cfg)
		c.railExpanded.Set(cfg.RailExpanded)
		if len(cfg.DesktopTags) > 0 {
			c.tags.Set(slices.Clone(cfg.DesktopTags))
		}
		if ks, err := ui.ParseKeyShortcut(cfg.Hotkey); err == nil {
			c.shortcutSig.Set(ks)
		}
	})
}

func (c *Controller) OnTheme(ts ThemeState) {
	c.Post(func() {
		c.theme.Set(ts)
	})
}

func (c *Controller) OnDrives(statuses []driveindex.DriveStatus) {
	c.Post(func() {
		c.drives.Set(statuses)
		if strings.TrimSpace(c.query.Peek()) != "" {
			c.refreshResults()
		}
	})
}

func (c *Controller) OnVisibility(open bool) {
	c.Post(func() {
		c.panelOpen.Set(open)
		if open {
			c.refreshResults()
			if c.activeView.Peek() != "__settings__" && c.searchInput.Valid() {
				c.searchInput.Focus()
			}
		} else {
			c.editingFolderID.Set("")
			c.renamingFolder.Set("")
			c.tagCreatorOpen.Set(false)
			c.ctxMenu.Set(nil)
			c.railTooltip.Set(RailTooltipState{})
		}
	})
}

func (c *Controller) OnToast(msg string) {
	c.Post(func() {
		c.showToast(msg)
	})
}

func (c *Controller) OnEditFolder(id string) {
	c.Post(func() {
		c.editingFolderID.Set(id)
	})
}

func (c *Controller) showToast(msg string) {
	if msg == "" {
		return
	}
	seq := c.toastSeq.Add(1)
	c.toastText.Set(msg)
	go func() {
		time.Sleep(2400 * time.Millisecond)
		if c.toastSeq.Load() == seq {
			c.Post(func() {
				if c.toastSeq.Load() == seq {
					c.toastText.Set("")
				}
			})
		}
	}()
}

func (c *Controller) pageSize() int {
	if c.inboxOpen.Get() && c.activeView.Get() == "all" && c.dirView.Get() == nil && len(c.newItems()) > 0 {
		return pageSizeInbox
	}
	return pageSizeFull
}

func (c *Controller) pageSizePeek() int {
	if c.inboxOpen.Peek() && c.activeView.Peek() == "all" && c.dirView.Peek() == nil && len(c.newItemsPeek()) > 0 {
		return pageSizeInbox
	}
	return pageSizeFull
}

func (c *Controller) newItems() []desktop.DesktopItem {
	snap := c.snapshot.Get()
	var out []desktop.DesktopItem
	for _, it := range snap.Items {
		if it.IsNew {
			out = append(out, it)
		}
	}
	return out
}

func (c *Controller) newItemsPeek() []desktop.DesktopItem {
	snap := c.snapshot.Peek()
	var out []desktop.DesktopItem
	for _, it := range snap.Items {
		if it.IsNew {
			out = append(out, it)
		}
	}
	return out
}

func (c *Controller) refreshResults() {
	view := c.activeView.Peek()
	if view == "__settings__" {
		return
	}
	cat := c.category.Peek()
	q := c.query.Peek()
	typ := c.typeTab.Peek()
	drives := c.drives.Peek()

	resp := c.backend.Search(view, cat, q)
	desktopFiltered := resp.Items
	if view == "all" && cat == "all" {
		desktopFiltered = FilterDesktopResultsByType(resp.Items, typ)
	}
	c.results.Set(desktopFiltered)
	c.driveMerged.Set(false)
	c.drivePending.Set(false)

	maxPage := max(0, (len(desktopFiltered)-1)/c.pageSizePeek())
	if c.page.Peek() > maxPage {
		c.page.Set(0)
	}
	if len(desktopFiltered) == 0 {
		c.selectedIdx.Set(0)
	} else if c.selectedIdx.Peek() >= len(desktopFiltered) {
		c.selectedIdx.Set(0)
	}

	seq := c.searchSeq.Add(1)
	if ShouldSearchDrives(view, cat, q, drives) {
		c.drivePending.Set(true)
		baseResults := slices.Clone(desktopFiltered)
		enrich := typ == ResultTypeApp
		go func() {
			driveResp := c.backend.SearchDrives(q, DriveResultLimit, enrich)
			if c.searchSeq.Load() != seq {
				return
			}
			merged := MergeDriveResults(baseResults, &driveResp, typ)
			c.Post(func() {
				if c.searchSeq.Load() != seq {
					return
				}
				c.drivePending.Set(false)
				c.driveMerged.Set(true)
				c.results.Set(merged)
			})
		}()
	}
}

func (c *Controller) setView(view string) {
	c.dirView.Set(nil)
	c.dirStack = nil
	c.dirFilter.Set("")
	c.activeView.Set(view)
	c.page.Set(0)
	c.selectedIdx.Set(0)
	c.railTooltip.Set(RailTooltipState{})
	if view != "all" && view != "__settings__" {
		go func() { _ = c.backend.VisitFolder(view) }()
	}
	if view != "__settings__" {
		c.refreshResults()
	}
}

func (c *Controller) openDirectory(path, name string) {
	if cur := c.dirView.Peek(); cur != nil {
		c.dirStack = append(c.dirStack, cur)
	}
	c.dirFilter.Set("")
	c.page.Set(0)
	c.selectedIdx.Set(0)
	loading := &DirViewState{Path: path, Name: name, Loading: true}
	c.dirView.Set(loading)

	go func() {
		listing, err := c.backend.ListDirectory(path)
		c.Post(func() {
			cur := c.dirView.Peek()
			if cur == nil || cur.Path != path {
				return
			}
			if err != nil {
				c.dirView.Set(&DirViewState{Path: path, Name: name, Error: err.Error()})
				return
			}
			c.dirView.Set(&DirViewState{Path: listing.Path, Name: listing.Name, Listing: listing})
		})
	}()
}

func (c *Controller) leaveDirectory(backToRoot bool) {
	if backToRoot || len(c.dirStack) == 0 {
		c.dirStack = nil
		c.dirView.Set(nil)
		c.dirFilter.Set("")
		c.page.Set(0)
		c.selectedIdx.Set(0)
		c.kbdNav.Set(false)
		c.refreshResults()
		return
	}
	prev := c.dirStack[len(c.dirStack)-1]
	c.dirStack = c.dirStack[:len(c.dirStack)-1]
	c.dirFilter.Set("")
	c.page.Set(0)
	c.selectedIdx.Set(0)
	c.dirView.Set(prev)
}

func (c *Controller) updateSettings(mutate func(*config.Settings), toastMsg string) {
	next := c.settings.Peek()
	mutate(&next)
	// Optimistic instant update on UI thread so choice pills & switches react in 0ms
	// and rapid consecutive clicks never read stale state.
	c.settings.Set(next)
	seq := c.settingsSeq.Add(1)

	go func() {
		c.settingsMu.Lock()
		res, err := c.backend.UpdateSettings(next)
		c.settingsMu.Unlock()

		c.Post(func() {
			if err != nil {
				c.showToast(err.Error())
				return
			}
			// Ignore out-of-date responses if a newer setting change was already issued.
			if c.settingsSeq.Load() != seq {
				return
			}
			c.settings.Set(res.Settings)
			c.theme.Set(res.Theme)
			c.hotkeyError.Set(res.HotkeyError)
			if len(res.Settings.DesktopTags) > 0 {
				c.tags.Set(slices.Clone(res.Settings.DesktopTags))
			}
			if ks, kerr := ui.ParseKeyShortcut(res.Settings.Hotkey); kerr == nil {
				c.shortcutSig.Set(ks)
			}
			if toastMsg != "" {
				c.showToast(toastMsg)
			}
		})
	}()
}

func (c *Controller) moveSelection(delta int) {
	if c.activeView.Peek() == "__settings__" {
		return
	}
	c.kbdNav.Set(true)
	if dv := c.dirView.Peek(); dv != nil {
		entries := c.filteredDirEntries(dv, c.dirFilter.Peek())
		if len(entries) == 0 {
			return
		}
		ps := pageSizeFull
		next := max(0, min(len(entries)-1, c.selectedIdx.Peek()+delta))
		c.selectedIdx.Set(next)
		c.setPageAnimated(next / ps)
		return
	}
	res := c.results.Peek()
	if len(res) == 0 {
		return
	}
	ps := c.pageSizePeek()
	next := max(0, min(len(res)-1, c.selectedIdx.Peek()+delta))
	c.selectedIdx.Set(next)
	c.setPageAnimated(next / ps)
}

func (c *Controller) setPageAnimated(target int) {
	cur := c.page.Peek()
	if target == cur {
		return
	}
	if target > cur {
		c.pageSlideDir = 1
	} else {
		c.pageSlideDir = -1
	}
	c.page.Set(target)
	c.pageSlideSeq.Set(c.pageSlideSeq.Peek() + 1)
}

func (c *Controller) flipPage(delta int) {
	if c.activeView.Peek() == "__settings__" {
		return
	}
	total := len(c.results.Peek())
	ps := c.pageSizePeek()
	if dv := c.dirView.Peek(); dv != nil {
		total = len(c.filteredDirEntries(dv, c.dirFilter.Peek()))
		ps = pageSizeFull
	}
	totalPages := max(1, (total+ps-1)/ps)
	next := max(0, min(totalPages-1, c.page.Peek()+delta))
	if next != c.page.Peek() {
		c.setPageAnimated(next)
		c.selectedIdx.Set(next * ps)
	}
}

func (c *Controller) goToPage(target int) {
	if c.activeView.Peek() == "__settings__" {
		return
	}
	total := len(c.results.Peek())
	ps := c.pageSizePeek()
	if dv := c.dirView.Peek(); dv != nil {
		total = len(c.filteredDirEntries(dv, c.dirFilter.Peek()))
		ps = pageSizeFull
	}
	totalPages := max(1, (total+ps-1)/ps)
	next := max(0, min(totalPages-1, target))
	if next != c.page.Peek() {
		c.setPageAnimated(next)
		c.selectedIdx.Set(next * ps)
	}
}

func (c *Controller) activateSelected() {
	if c.activeView.Peek() == "__settings__" {
		return
	}
	if dv := c.dirView.Peek(); dv != nil {
		entries := c.filteredDirEntries(dv, c.dirFilter.Peek())
		idx := c.selectedIdx.Peek()
		if idx < 0 || idx >= len(entries) {
			return
		}
		e := entries[idx]
		if e.IsDir {
			c.openDirectory(e.Path, e.Name)
		} else {
			go func() { _ = c.backend.OpenPath(e.Path) }()
		}
		return
	}
	res := c.results.Peek()
	idx := c.selectedIdx.Peek()
	if idx < 0 || idx >= len(res) {
		return
	}
	c.activateItem(res[idx])
}

func (c *Controller) activateItem(it search.SearchResult) {
	if it.Category == "disk" {
		if it.Kind == "folder" {
			c.openDirectory(it.Path, it.Name)
		} else {
			go func() { _ = c.backend.OpenPath(it.Path) }()
		}
		return
	}
	if it.Kind == "folder" {
		c.openDirectory(it.Path, it.Name)
		return
	}
	go func() { _ = c.backend.LaunchItem(it.ID) }()
}

func (c *Controller) handleEscape() {
	if c.ctxMenu.Peek() != nil {
		c.ctxMenu.Set(nil)
		return
	}
	if c.tagCreatorOpen.Peek() {
		c.tagCreatorOpen.Set(false)
		return
	}
	if c.editingFolderID.Peek() != "" {
		c.editingFolderID.Set("")
		return
	}
	if c.renamingFolder.Peek() != "" {
		c.renamingFolder.Set("")
		return
	}
	if c.dirView.Peek() != nil {
		if c.dirFilter.Peek() != "" {
			c.dirFilter.Set("")
			c.page.Set(0)
			return
		}
		c.leaveDirectory(false)
		return
	}
	if c.query.Peek() != "" {
		c.query.Set("")
		c.refreshResults()
		return
	}
	if c.activeView.Peek() != "all" {
		c.setView("all")
		return
	}
	c.backend.HidePanel()
}

// View builds DeskMagnet's GPU-native Direct3D 11 interface once on window mount.
func (c *Controller) View() {
	ctx := ui.Current()
	c.postMu.Lock()
	c.postFn = ctx.Post
	c.postMu.Unlock()

	if latest := c.backend.Bootstrap(); len(latest.Snapshot.Items) > 0 || len(latest.Snapshot.Folders) > 0 {
		c.snapshot.Set(latest.Snapshot)
		c.drives.Set(latest.Drives)
		if len(latest.Settings.DesktopTags) > 0 {
			c.tags.Set(slices.Clone(latest.Settings.DesktopTags))
		}
	}

	ctx.SetMenuPresentation(ui.PopoverMenus)
	ctx.Root().Style(
		s.Background(s.Transparent),
		s.Font(PrimaryFontStack),
		s.FontSize(FsUI),
		s.LineHeight(LhBody),
		s.FontFeatures("tnum"),
		s.Pretty(true),
		s.TextColor(ColTextPrimary),
	)

	ui.Watch(c.query.Get, func(q, prev string) {
		if q != prev {
			c.page.Set(0)
			c.selectedIdx.Set(0)
			c.refreshResults()
		}
	})
	ui.Watch(c.dirFilter.Get, func(f, prev string) {
		if f != prev {
			c.page.Set(0)
			c.selectedIdx.Set(0)
		}
	})

	ui.Shortcut(0, ui.KeyEscape, c.handleEscape)
	ui.Shortcut(0, ui.KeyTab, func() {
		c.toggleRail()
	})
	ui.Shortcut(0, ui.KeySlash, func() {
		if c.searchInput.Valid() && c.activeView.Peek() != "__settings__" {
			c.searchInput.Focus()
		}
	})
	ui.Shortcut(0, ui.KeyDown, func() { c.moveSelection(5) })
	ui.Shortcut(0, ui.KeyUp, func() { c.moveSelection(-5) })
	ui.Shortcut(0, ui.KeyRight, func() {
		if c.searchInput.Valid() && c.searchInput.Focused() && c.query.Peek() != "" {
			return
		}
		c.moveSelection(1)
	})
	ui.Shortcut(0, ui.KeyLeft, func() {
		if c.searchInput.Valid() && c.searchInput.Focused() && c.query.Peek() != "" {
			return
		}
		c.moveSelection(-1)
	})
	ui.Shortcut(0, ui.KeyPageDown, func() { c.flipPage(1) })
	ui.Shortcut(0, ui.KeyPageUp, func() { c.flipPage(-1) })
	ui.Shortcut(0, ui.KeyEnter, c.activateSelected)

	c.refreshResults()

	if c.settings.Peek().AutoCheck {
		go func() {
			time.Sleep(4 * time.Second)
			info, err := c.backend.CheckUpdate()
			if err == nil && info.Version != "" {
				c.Post(func() {
					c.updateState.Set(UpdateUIState{Phase: "available", Info: info})
				})
			}
		}()
	}

	c.rootEl = ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(s.Transparent),
	).Children(func() {
		ui.Box().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Padding(U8),
			s.Background(s.Transparent),
		).Children(func() {
			// Floating Matte Island Shell (30px radius matching --u30, crisp inset border)
			ui.Row().Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Radius(U30),
				s.Background(ColIslandBg),
				s.BorderWidth(1),
				s.BorderColor(ColIslandBorder),
				s.Overflow(s.Clip),
				s.Align(s.Stretch),
				ui.Animate(&ui.Transition{Animation: AnimFast, Opacity: true, Pose: true}),
				s.When(func() bool { return !c.panelOpen.Get() }, s.Opacity(0.01), s.Y(-U8), s.Scale(0.985)),
			).Children(func() {
				c.buildRail()
				c.buildStage()
			})

			// Collapsed-rail floating tooltip bubble (rendered above shell so never clipped)
			c.buildRailTooltipOverlay()

			// Modals & Toast overlays
			c.buildTagCreatorDialog()
			c.buildFolderCustomizerDialog()
			c.buildFolderRenameDialog()
			c.buildToast()
		})

		// Window-space magnetic tag drag ghost, landing ripple & custom clamped context menus
		c.buildTagDragOverlay()
		c.buildContextMenuOverlay()
	})
}

func (c *Controller) toggleRail() {
	next := !c.railExpanded.Peek()
	c.railExpanded.Set(next)
	c.railTooltip.Set(RailTooltipState{})
	go func() { _ = c.backend.SetRailExpanded(next) }()
}

func (c *Controller) buildToast() {
	ui.Show(func() bool { return c.toastText.Get() != "" }, func() {
		ui.Box().PassThrough(true).Style(
			s.Position(s.Absolute),
			s.Bottom(U20),
			s.Left(0),
			s.Right(0),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Children(func() {
			ui.Box().Style(
				s.Padding(U8, U16),
				s.Radius(PillRadius),
				s.Background(ColToastBg),
				s.Shadow(s.BoxShadow{Y: U4, Blur: U16, Color: ColPopoverShadow}),
				ui.Animate(&ui.Transition{Animation: AnimFast}),
				s.Enter(s.Opacity(0), s.Y(U8), s.Scale(0.95)),
				s.Exit(s.Opacity(0), s.Y(U4)),
			).Children(func() {
				ui.Text(c.toastText).Style(
					s.FontSize(FsUI),
					s.FontWeight(s.Medium),
					s.TextColor(ColToastFg),
				)
			})
		})
	})
}

func (c *Controller) formatScopePill() string {
	cfg := c.settings.Get()
	lang := cfg.Language
	scope := tr(lang, "仅桌面")
	if cfg.HotkeyScope == config.ScopeGlobal {
		if cfg.DisableInGames {
			scope = tr(lang, "全局 · 避开游戏")
		} else {
			scope = tr(lang, "全局")
		}
	}
	return fmt.Sprintf("%s · %s", cfg.Hotkey, scope)
}

var _ = mygo.ThemeSystem
