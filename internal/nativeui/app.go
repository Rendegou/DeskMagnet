package nativeui

import (
	"fmt"
	"path/filepath"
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
	lower     []string
	filtered  []desktop.DirectoryEntry
	filterKey string
	Path      string
	Name      string
	Loading   bool
	Error     string
	Listing   desktop.DirectoryListing
	Filter    string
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
	Visible bool
	Title   string
	Sub     string
	AnchorY float32
}

// Controller owns all reactive state and builds DeskMagnet's GPU-native Direct3D 11 view.
type TagGhostState struct {
	Visible  bool
	Settling bool
	TagID    string
	Label    string
	ColorHex string
	X, Y     float32 // current lerped top-left in window coordinates
	TX, TY   float32 // pointer target top-left
	W, H     float32
	Scale    float32
	Rot      float32
}

type TagRippleState struct {
	Visible  bool
	Expanded bool
	ColorHex string
	X, Y     float32
	W, H     float32
}

// TagFlyState drives the flying chip spawned after a tag is created.
type TagFlyState struct {
	Visible  bool
	Phase    string // "wait" (measuring target slot) | "fly"
	TagID    string
	Label    string
	ColorHex string
	StartX   float32 // creator color dot center
	StartY   float32
	EndX     float32 // target pill top-left once measured
	EndY     float32
	FlyW     float32
	FlyH     float32
	ID       uint64
}

// TagSparkBurst is the 8-particle ring emitted when a new tag lands.
type TagSparkBurst struct {
	Visible  bool
	ColorHex string
	CX, CY   float32
	Seed     uint64
	ID       uint64
}

// InboxCategory represents a quick-organize destination.
type InboxCategory struct {
	ID    string
	Zh    string
	Color string
}

type Controller struct {
	inboxItems          *ui.Signal[[]desktop.DesktopItem]
	returningFromSearch bool
	listMode            *ui.Signal[bool]
	holding             bool
	desktopJobs         desktopQueue
	renameFile          string
	filters             *filterEditor
	order               *ui.Signal[string]
	tools               fileTools
	batch               batchState
	ruleEditor          *ruleEditor
	backend             Backend
	postMu              sync.Mutex
	postFn              func(func())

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
	tileEnterSeq *ui.Signal[uint64] // remounts the grid for stagger pop-in on panel open / view switch
	selectedIdx  *ui.Signal[int]
	kbdNav       *ui.Signal[bool]
	inboxOpen    *ui.Signal[bool]
	inboxIdx     *ui.Signal[int]

	railSlideSeq *ui.Signal[uint64]
	railSlideDir int
	railHover    *ui.Signal[string]

	tagCreatorOpen   *ui.Signal[bool]
	tagCreatorName   *ui.Signal[string]
	tagCreatorSwatch *ui.Signal[int]
	tagAddVisible    *ui.Signal[bool]
	tagCreatorInput  ui.Element
	tagCreatorDotEl  ui.Element
	tagAddEl         ui.Element
	tagStripEl       ui.Element
	shakeAnim        *ui.Animated
	swatchBounce     *ui.Animated
	dragTagID        *ui.Signal[string]
	dragOverTagID    *ui.Signal[string]
	tileDrag         *ui.Signal[tileGesture]
	suppressTile     string
	undoCategory     *categoryChange
	tagGhost         *ui.Signal[TagGhostState]
	tagRipple        *ui.Signal[TagRippleState]
	tagLandedID      *ui.Signal[string]
	tagPillEls       map[string]ui.Element
	suppressTagClk   time.Time
	tagLandSeq       atomic.Uint64
	tagFly           *ui.Signal[TagFlyState]
	tagSparks        *ui.Signal[TagSparkBurst]
	ghostSeq         atomic.Uint64

	recordingHotkey *ui.Signal[bool]

	results      resultList
	drivePending *ui.Signal[bool]
	driveTotal   *ui.Signal[int]
	driveMerged  *ui.Signal[bool]

	dirView           *ui.Signal[*DirViewState]
	dirStack          []navLocation
	dirInput          *ui.TextInputElement
	restoringFilter   *string
	pendingActivation uint64
	dirFilter         *ui.Signal[string]

	editingFolderID *ui.Signal[string]
	renamingFolder  *ui.Signal[string] // path being renamed on disk
	ctxMenu         *ui.Signal[*ContextMenuState]
	toastText       *ui.Signal[string]
	updateState     *ui.Signal[UpdateUIState]
	shortcutSig     *ui.Signal[ui.KeyShortcut]

	uiCtx       *ui.Context
	rootEl      ui.Element
	padEl       ui.Element
	searchInput *ui.TextInputElement
	icons       *IconCache

	searchDebounceCancel func()
	iconDelayCancel      func()
	searchIconsReady     *ui.Signal[bool]
	refineCancel         func()
	composePending       bool

	railWheelAt time.Time
	gridWheelAt time.Time

	searchSeq     atomic.Uint64
	toastSeq      atomic.Uint64
	savedSettings config.Settings
	settingsSeq   atomic.Uint64
	settingsMu    sync.Mutex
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
		searchIconsReady: ui.NewSignal(true),
		inboxItems:       ui.NewSignalFunc(inboxItemsFrom(boot.Snapshot), nil),
		listMode:         ui.NewSignal(false),
		savedSettings:    boot.Settings, backend: backend,
		panelOpen:        ui.NewSignal(false),
		snapshot:         ui.NewSignalFunc(boot.Snapshot, nil),
		settings:         ui.NewSignalFunc(boot.Settings, nil),
		theme:            ui.NewSignal(boot.Theme),
		drives:           ui.NewSignalFunc(boot.Drives, nil),
		hotkeyError:      ui.NewSignal(boot.HotkeyError),
		appVersion:       boot.AppVersion,
		railExpanded:     ui.NewSignal(boot.Settings.RailExpanded),
		railPage:         ui.NewSignal(0),
		railTooltip:      ui.NewSignal(RailTooltipState{}),
		activeView:       ui.NewSignal("all"),
		settingsTab:      ui.NewSignal(0),
		category:         ui.NewSignal("all"),
		tags:             ui.NewSignalFunc(slices.Clone(tags), nil),
		typeTab:          ui.NewSignal(ResultTypeApp),
		query:            ui.NewSignal(""),
		page:             ui.NewSignal(0),
		pageSlideSeq:     ui.NewSignal(uint64(0)),
		tileEnterSeq:     ui.NewSignal(uint64(0)),
		railSlideSeq:     ui.NewSignal(uint64(0)),
		railHover:        ui.NewSignal(""),
		selectedIdx:      ui.NewSignal(0),
		kbdNav:           ui.NewSignal(false),
		inboxOpen:        ui.NewSignal(false),
		inboxIdx:         ui.NewSignal(0),
		tagCreatorOpen:   ui.NewSignal(false),
		tagCreatorName:   ui.NewSignal(""),
		tagCreatorSwatch: ui.NewSignal(0),
		tagAddVisible:    ui.NewSignal(true),
		dragTagID:        ui.NewSignal(""),
		dragOverTagID:    ui.NewSignal(""),
		tileDrag:         ui.NewSignal(tileGesture{}),
		tagGhost:         ui.NewSignal(TagGhostState{}),
		tagRipple:        ui.NewSignal(TagRippleState{}),
		tagLandedID:      ui.NewSignal(""),
		tagFly:           ui.NewSignal(TagFlyState{}),
		tagSparks:        ui.NewSignal(TagSparkBurst{}),
		recordingHotkey:  ui.NewSignal(false),
		tagPillEls:       make(map[string]ui.Element, 8),
		drivePending:     ui.NewSignal(false),
		driveTotal:       ui.NewSignal(0), driveMerged: ui.NewSignal(false),
		dirView:         ui.NewSignalFunc[*DirViewState](nil, nil),
		dirFilter:       ui.NewSignal(""),
		editingFolderID: ui.NewSignal(""),
		renamingFolder:  ui.NewSignal(""),
		ctxMenu:         ui.NewSignalFunc[*ContextMenuState](nil, nil),
		toastText:       ui.NewSignal(""),
		updateState:     ui.NewSignalFunc(UpdateUIState{Phase: "idle"}, nil),
		shortcutSig:     ui.NewSignal(savedKey),
	}
	c.results = resultList{owner: c, revision: ui.NewSignal(uint64(0))}
	c.tools = newFileTools()
	c.filters = newFilters()
	c.order = ui.NewSignal("")
	c.batch = newBatch()
	c.ruleEditor = newRuleEditor()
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

// startTagGhostFollow lerps the floating ghost toward its pointer target each
// frame (0.55 position, 0.30 scale) like the original magnetic drag loop.
func (c *Controller) startTagGhostFollow() {
	seq := c.ghostSeq.Add(1)
	var tick func()
	tick = func() {
		if c.ghostSeq.Load() != seq {
			return
		}
		g := c.tagGhost.Peek()
		if !g.Visible || g.Settling {
			return
		}
		g.X += (g.TX - g.X) * 0.55
		g.Y += (g.TY - g.Y) * 0.55
		g.Scale += (1.045 - g.Scale) * 0.30
		g.Rot += (0 - g.Rot) * 0.35
		c.tagGhost.Set(g)
		c.after(16*time.Millisecond, tick)
	}
	c.after(16*time.Millisecond, tick)
}

// settleTagGhost eases the ghost into its slot over 480ms with --spring-settle
// (cubic-bezier(0.16,1.12,0.26,1)) then clears it and plays landing feedback.
func (c *Controller) settleTagGhost(tid string, slot ui.Rect, colorHex string, seq uint64) {
	if c.reduceMotion() {
		c.tagGhost.Set(TagGhostState{})
		c.dragTagID.Set("")
		c.dragOverTagID.Set("")
		c.triggerTagLandAndRipple(tid, slot, colorHex, seq, false)
		return
	}
	ease := ui.CubicBezier(0.16, 1.12, 0.26, 1)
	const dur = 480 * time.Millisecond
	const step = 16 * time.Millisecond
	start := c.tagGhost.Peek()
	start.Settling = true
	sx, sy, ss := start.X, start.Y, start.Scale
	if ss == 0 {
		ss = 1.045
	}
	tx, ty := slot.X, slot.Y
	var elapsed time.Duration
	var stepFn func()
	stepFn = func() {
		if c.tagLandSeq.Load() != seq {
			return
		}
		elapsed += step
		p := float32(elapsed) / float32(dur)
		if p >= 1 {
			p = 1
		}
		e := ease(p)
		// cubic-bezier(0.16,1.12,0.26,1) overshoots past 1 near the end, so the
		// scale settles from 1.045 slightly under 1 and bounces back to rest.
		sc := ss + (1.0-ss)*e
		g := c.tagGhost.Peek()
		g.X = sx + (tx-sx)*e
		g.Y = sy + (ty-sy)*e
		g.Scale = sc
		g.Settling = true
		c.tagGhost.Set(g)
		if p < 1 {
			c.after(step, stepFn)
			return
		}
		c.tagGhost.Set(TagGhostState{})
		c.dragTagID.Set("")
		c.dragOverTagID.Set("")
		c.triggerTagLandAndRipple(tid, slot, colorHex, seq, false)
	}
	c.after(step, stepFn)
}

func (c *Controller) finishMagneticTagDrag(tid string, slot ui.Rect, colorHex string) {
	c.persistTags(c.tags.Peek())
	curGhost := c.tagGhost.Peek()
	seq := c.tagLandSeq.Add(1)

	if curGhost.Visible && slot.W > 0 {
		// Magnetic snap back: ease the ghost into the exact slot, then land.
		curGhost.Settling = true
		curGhost.TX = slot.X
		curGhost.TY = slot.Y
		curGhost.W = slot.W
		curGhost.H = slot.H
		c.tagGhost.Set(curGhost)
		c.settleTagGhost(tid, slot, colorHex, seq)
		return
	}

	c.ghostSeq.Add(1)
	c.tagGhost.Set(TagGhostState{})
	c.dragTagID.Set("")
	c.dragOverTagID.Set("")
	if slot.W > 0 {
		c.triggerTagLandAndRipple(tid, slot, colorHex, seq, false)
	}
}

// triggerTagLandAndRipple plays the landing bounce, expanding colored ring and
// (for newly created tags) the 8-particle spark burst.
func (c *Controller) triggerTagLandAndRipple(tid string, slot ui.Rect, colorHex string, seq uint64, withSparks bool) {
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
	c.after(16*time.Millisecond, func() {
		if c.tagLandSeq.Load() != seq {
			return
		}
		r := c.tagRipple.Peek()
		if r.Visible {
			r.Expanded = true
			c.tagRipple.Set(r)
		}
	})
	c.after(380*time.Millisecond, func() {
		if c.tagLandedID.Peek() == tid {
			c.tagLandedID.Set("")
		}
	})
	c.after(560*time.Millisecond, func() {
		if c.tagLandSeq.Load() == seq {
			c.tagRipple.Set(TagRippleState{})
		}
	})
	if withSparks && !c.reduceMotion() {
		id := seq
		c.tagSparks.Set(TagSparkBurst{
			Visible:  true,
			ColorHex: colorHex,
			CX:       slot.X + slot.W/2,
			CY:       slot.Y + slot.H/2,
			Seed:     seq,
			ID:       id,
		})
		c.after(760*time.Millisecond, func() {
			if c.tagSparks.Peek().ID == id {
				c.tagSparks.Set(TagSparkBurst{})
			}
		})
	}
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
		c.inboxItems.Set(inboxItemsFrom(snap))
		// Keep the inbox cursor inside the remaining new items.
		if items := c.inboxItems.Peek(); len(items) == 0 {
			c.inboxIdx.Set(0)
		} else if idx := c.inboxIdx.Peek(); idx >= len(items) {
			c.inboxIdx.Set(len(items) - 1)
		}
		// Close the folder customizer if its folder vanished from the desktop.
		if id := c.editingFolderID.Peek(); id != "" {
			found := false
			for _, f := range snap.Folders {
				if f.ID == id {
					found = true
					break
				}
			}
			if !found {
				c.editingFolderID.Set("")
			}
		}
		// Return to "all" when the active folder disappeared.
		if v := c.activeView.Peek(); v != "all" && v != "__settings__" {
			found := false
			for _, f := range snap.Folders {
				if f.ID == v {
					found = true
					break
				}
			}
			if !found {
				c.setView("all")
				return
			}
		}
		if c.panelOpen.Peek() && c.activeView.Peek() != "__settings__" {
			c.refreshResults()
		}
	})
}

func (c *Controller) OnSettings(cfg config.Settings) {
	c.Post(func() {
		c.savedSettings = cfg
		c.settings.Set(cfg)
		c.railExpanded.Set(cfg.RailExpanded)
		if len(cfg.DesktopTags) > 0 {
			c.tags.Set(slices.Clone(cfg.DesktopTags))
		}
		if ks, err := ui.ParseKeyShortcut(cfg.Hotkey); err == nil {
			c.shortcutSig.Set(ks)
		}
		if !c.panelOpen.Peek() || c.activeView.Peek() == "__settings__" {
			// Settings view binds directly; nothing else to refresh.
			return
		}
		c.refreshResults()
	})
}

func (c *Controller) OnTheme(ts ThemeState) {
	c.Post(func() {
		c.theme.Set(ts)
	})
}

func (c *Controller) OnDrives(statuses []driveindex.DriveStatus) {
	c.Post(func() {
		changed := !slices.Equal(ReadyDriveLetters(c.drives.Peek()), ReadyDriveLetters(statuses))
		c.drives.Set(statuses)
		if changed && c.panelOpen.Peek() && (c.filters.active.Peek() || strings.TrimSpace(c.query.Peek()) != "") {
			c.refreshResults()
		}
	})
}

func (c *Controller) OnVisibility(open bool) {
	c.Post(func() {
		c.panelOpen.Set(open)
		if open {
			c.tileEnterSeq.Set(c.tileEnterSeq.Peek() + 1)
			c.pageSlideDir = 0
			if c.activeView.Peek() != "__settings__" {
				c.refreshResults()
			}
			if c.activeView.Peek() != "__settings__" && c.searchInput.Valid() {
				c.searchInput.Focus()
			}
		} else {
			c.cancelSearch()
			c.resetTileDrag()
			c.closeTools()
			c.batch.close()
			c.stopHotkeyRecording()
			c.editingFolderID.Set("")
			c.renamingFolder.Set("")
			c.closeTagCreator()
			c.ctxMenu.Set(nil)
			c.railTooltip.Set(RailTooltipState{})
			c.railHover.Set("")
			c.ghostSeq.Add(1)
			c.tagLandSeq.Add(1)
			c.tagGhost.Set(TagGhostState{})
			c.tagFly.Set(TagFlyState{})
			c.tagRipple.Set(TagRippleState{})
			c.tagLandedID.Set("")
			c.tagSparks.Set(TagSparkBurst{})
			c.dragTagID.Set("")
			c.dragOverTagID.Set("")
			c.tagAddVisible.Set(true)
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
	if c.dirView.Get() == nil && c.listMode.Get() {
		if c.inboxOpen.Get() && c.activeView.Get() == "all" && len(c.newItems()) > 0 {
			return 5
		}
		return 7
	}
	if c.inboxOpen.Get() && c.activeView.Get() == "all" && c.dirView.Get() == nil && len(c.newItems()) > 0 {
		return pageSizeInbox
	}
	return pageSizeFull
}

func (c *Controller) pageSizePeek() int {
	if c.dirView.Peek() == nil && c.listMode.Peek() {
		if c.inboxOpen.Peek() && c.activeView.Peek() == "all" && len(c.newItemsPeek()) > 0 {
			return 5
		}
		return 7
	}
	if c.inboxOpen.Peek() && c.activeView.Peek() == "all" && c.dirView.Peek() == nil && len(c.newItemsPeek()) > 0 {
		return pageSizeInbox
	}
	return pageSizeFull
}

func inboxItemsFrom(snap desktop.Snapshot) []desktop.DesktopItem {
	var out []desktop.DesktopItem
	for _, it := range snap.Items {
		if it.IsNew {
			out = append(out, it)
		}
	}
	for _, f := range snap.Folders {
		if !f.IsNew {
			continue
		}
		out = append(out, desktop.DesktopItem{
			ID:            f.ID,
			Name:          f.Name,
			RawName:       f.Name,
			Path:          f.Path,
			Kind:          desktop.KindFolder,
			Ext:           "DIR",
			Category:      "folder",
			FolderColor:   f.Color,
			FolderDark:    f.DarkColor,
			FolderStamp:   f.Stamp,
			FolderBadge:   f.Badge,
			BadgeColor:    f.Color,
			ItemCount:     f.ItemCount,
			Pinned:        f.Pinned,
			LaunchCount:   f.LaunchCount,
			LastLaunched:  f.LastLaunched,
			ModTime:       f.ModTime,
			IsNew:         true,
			UseNativeIcon: false,
		})
	}
	return out
}

func (c *Controller) newItems() []desktop.DesktopItem {
	return c.inboxItems.Get()
}

func (c *Controller) newItemsPeek() []desktop.DesktopItem {
	return c.inboxItems.Peek()
}

func (c *Controller) inboxItemAt(items []desktop.DesktopItem, idx int) (desktop.DesktopItem, int, bool) {
	if len(items) == 0 {
		return desktop.DesktopItem{}, 0, false
	}
	if idx < 0 {
		idx = 0
	}
	if idx >= len(items) {
		idx = len(items) - 1
	}
	return items[idx], idx, true
}

// Only change page direction when crossing the grid/list boundary.
func (c *Controller) setListMode(list bool) {
	if list == c.listMode.Peek() {
		return
	}
	c.returningFromSearch = !list
	c.pageSlideDir = 0
	c.listMode.Set(list)
}

func (c *Controller) refreshResults() {
	view := c.activeView.Peek()
	if view == "__settings__" || c.dirView.Peek() != nil {
		return
	}
	cat := c.category.Peek()
	q := c.query.Peek()
	typ := c.typeTab.Peek()
	drives := c.drives.Peek()

	seq := c.searchSeq.Add(1)
	cancelTimer(&c.refineCancel)
	cancelTimer(&c.iconDelayCancel)
	c.drivePending.Set(false)
	wasMerged := c.driveMerged.Peek()
	c.holding = false
	list := c.filters.active.Peek() || strings.TrimSpace(q) != ""
	publish := func() { c.holding = false; c.setListMode(list); c.driveMerged.Set(false) }

	if special, ok := c.specialResults(q); ok {
		publish()
		c.results.Set(special)
		c.selectedIdx.Set(0)
		c.page.Set(0)
		return
	}
	if tag, ok := c.tagByID(cat, true); view == "all" && ok && tag.Rule.Active() {
		publish()
		c.smartResults(tag.Rule, q, seq)
		return
	}
	opts := parseOptions(q, typ)
	typ = opts.typ
	searchCategory := cat
	if view == "all" && typ == ResultTypeFolder && cat == "all" && strings.TrimSpace(q) == "" {
		searchCategory = "folder"
	}
	searchView := view
	if view == "all" && (opts.custom || c.filters.active.Peek()) {
		searchView = search.IndexedView
	}
	filter, filtering, order := c.filters.applied, c.filters.active.Peek(), c.order.Peek()
	diskQuery := opts.driveQuery()
	if filtering && diskQuery == "" && q == "" {
		diskQuery = "*"
	}
	join := !opts.recent && !opts.today && ShouldSearchDrives(view, cat, diskQuery, drives)
	c.drivePending.Set(join)
	if join {
		c.searchIconsReady.Set(typ != ResultTypeApp)
	}
	load := func() []search.SearchResult {
		resp := c.backend.Search(searchView, searchCategory, opts.text)
		if c.searchSeq.Load() != seq {
			return nil
		}
		desktopFiltered := opts.filter(resp.Items, time.Now())
		owned := opts.custom
		if view == "all" && cat == "all" && (!opts.recent && !opts.today || opts.ext != "" || opts.explicitType) {
			desktopFiltered = FilterDesktopResultsByType(desktopFiltered, typ)
			owned = true
		}
		if !owned && (filtering || order != "") {
			desktopFiltered = slices.Clone(desktopFiltered)
		}
		if filtering {
			desktopFiltered = slices.DeleteFunc(desktopFiltered, func(it search.SearchResult) bool {
				return !filter.Accept([]byte(filepath.Dir(it.Path)), []byte(it.Name), it.Size, it.ModTime, it.Kind != desktop.KindFolder && it.Size >= 0)
			})
		}
		if order != "" && c.searchSeq.Load() == seq {
			sortResults(desktopFiltered, order)
		}
		return desktopFiltered
	}
	apply := func(items []search.SearchResult) {
		c.holding = join && len(c.results.Peek()) > 0 && (wasMerged || len(items) == 0)
		if c.holding {
			return
		}
		publish()
		c.results.Set(items)
		if c.page.Peek() > max(0, (len(items)-1)/c.pageSizePeek()) {
			c.page.Set(0)
		}
		if c.selectedIdx.Peek() >= len(items) {
			c.selectedIdx.Set(0)
		}
		if !join {
			c.finishActivation(seq)
		}
	}
	var drive func([]search.SearchResult)
	if join {
		filter.Fuzzy = filter.Regex == ""
		drive = func(items []search.SearchResult) {
			c.searchDrives(seq, items, typ, order, diskQuery, filter)
		}
	}
	c.prepareDesktop(seq, list || order != "", load, apply, drive)
}

func (c *Controller) searchDrives(seq uint64, baseResults []search.SearchResult, typ ResultType, order, diskQuery string, filter driveindex.Filter) {
	merge := func(resp driveindex.DriveSearchResponse) []search.SearchResult {
		return mergeOrderedResults(baseResults, &resp, typ, order)
	}
	go func() {
		if c.searchSeq.Load() != seq {
			return
		}
		kind := filter.Encode(string(typ), order)
		driveResp := c.backend.SearchDrives(diskQuery, DriveResultLimit, kind, func() bool { return c.searchSeq.Load() != seq })
		if c.searchSeq.Load() != seq {
			return
		}
		merged := merge(driveResp)
		c.Post(func() {
			if c.searchSeq.Load() != seq {
				return
			}
			c.drivePending.Set(false)
			c.driveTotal.Set(driveResp.Total)
			held := c.holding
			c.holding = false
			c.setListMode(true)
			c.driveMerged.Set(true)
			if held {
				c.page.Set(0)
				c.selectedIdx.Set(0)
			}
			selected := c.selectedIdx.Peek()
			if !held && selected >= 0 && selected < len(baseResults) {
				for i := range merged {
					if merged[i].ID == baseResults[selected].ID {
						c.selectedIdx.Set(i)
						c.page.Set(i / c.pageSizePeek())
						break
					}
				}
			}
			c.results.Set(merged)
			if typ == ResultTypeApp && len(merged) > 0 {
				c.iconDelayCancel = c.after(65*time.Millisecond, func() {
					c.iconDelayCancel = nil
					if c.searchSeq.Load() == seq {
						c.searchIconsReady.Set(true)
					}
				})
			}
			if !c.finishActivation(seq) && typ == ResultTypeApp && len(merged) > 1 && len(driveResp.Items) > 0 {
				c.refineWhenIdle(seq, driveResp, merge)
			}
		})
	}()
}

// Name and path deduplication has already run. Only read executable identities
// after typing stops. Never move a keyboard selection or an open context menu.
func (c *Controller) refineWhenIdle(seq uint64, resp driveindex.DriveSearchResponse, merge func(driveindex.DriveSearchResponse) []search.SearchResult) {
	stale := func() bool { return c.searchSeq.Load() != seq }
	busy := func() bool {
		return stale() || c.kbdNav.Peek() || c.ctxMenu.Peek() != nil || c.batch.active.Peek() || c.page.Peek() != 0 || c.tileDrag.Peek().id != ""
	}
	c.refineCancel = c.after(350*time.Millisecond, func() {
		c.refineCancel = nil
		if busy() {
			return
		}
		go func() {
			refined, ok := driveindex.RefineApplications(resp, stale)
			if !ok {
				return
			}
			next := merge(refined)
			c.Post(func() {
				if busy() {
					return
				}
				current, sel := c.results.Peek(), c.selectedIdx.Peek()
				if len(next) < len(current) && sel >= 0 && sel < len(next) && current[sel].ID == next[sel].ID {
					c.results.Set(next)
				}
			})
		}()
	})
}

func (c *Controller) cancelSearch() {
	c.holding = false
	c.searchSeq.Add(1)
	cancelTimer(&c.refineCancel)
	c.pendingActivation = 0
	cancelTimer(&c.searchDebounceCancel)
	cancelTimer(&c.iconDelayCancel)
	c.drivePending.Set(false)
}
func (c *Controller) scheduleSearch() {
	// A second UI timer for disk search would cost another whole frame.
	c.searchDebounceCancel = c.after(3*time.Millisecond+diskDelay(c.query.Peek()), func() {
		c.searchDebounceCancel = nil
		c.refreshResults()
	})
}
func (c *Controller) clearSearchNow() {
	cancelTimer(&c.searchDebounceCancel)
	c.refreshResults()
}

func (c *Controller) onQueryInput(q, prev string) {
	if q == prev {
		return
	}
	c.cancelSearch()
	c.page.Set(0)
	c.selectedIdx.Set(0)
	c.kbdNav.Set(false)
	if c.searchInput.Valid() && c.searchInput.Composing() {
		c.composePending = true
		return
	}
	if q == "" {
		c.clearSearchNow()
		return
	}
	c.scheduleSearch()
}

func (c *Controller) ensureFolderRailPage(folderID string) {
	folders := c.snapshot.Peek().Folders
	idx := slices.IndexFunc(folders, func(f desktop.FolderEntry) bool { return f.ID == folderID })
	if idx < 0 {
		return
	}
	target := idx / railFoldersPerPage
	if target != c.railPage.Peek() {
		c.setRailPage(target)
	}
}

func (c *Controller) setRailPage(target int) {
	cur := c.railPage.Peek()
	if target == cur {
		return
	}
	if target > cur {
		c.railSlideDir = 1
	} else {
		c.railSlideDir = -1
	}
	c.railPage.Set(target)
	c.railSlideSeq.Set(c.railSlideSeq.Peek() + 1)
}

func (c *Controller) stopHotkeyRecording() {
	if c.recordingHotkey.Peek() {
		c.recordingHotkey.Set(false)
		c.backend.SetHotkeyRecording(false)
	}
}

func (c *Controller) setView(view string) {
	c.batch.close()
	c.ruleEditor.id.Set("")
	c.closeTools()
	if c.activeView.Peek() == view && c.dirView.Peek() == nil {
		return
	}
	c.stopHotkeyRecording()
	c.closeTagCreator()
	c.ctxMenu.Set(nil)
	c.editingFolderID.Set("")
	c.renamingFolder.Set("")

	c.cancelSearch()
	c.dirView.Set(nil)
	c.dirStack = nil
	c.dirFilter.Set("")
	c.activeView.Set(view)
	c.query.Set("")
	c.page.Set(0)
	c.pageSlideDir = 0
	c.selectedIdx.Set(0)
	c.kbdNav.Set(false)
	c.railTooltip.Set(RailTooltipState{})
	c.tileEnterSeq.Set(c.tileEnterSeq.Peek() + 1)
	if view != "all" && view != "__settings__" {
		go func() { _ = c.backend.VisitFolder(view) }()
	}
	if view != "__settings__" {
		c.clearSearchNow()
	}
}

func (c *Controller) openDirectory(path, name string) {
	if dv := c.dirView.Peek(); dv != nil && dv.Loading {
		return
	}
	c.dirStack = append(c.dirStack, navLocation{c.dirView.Peek(), c.dirFilter.Peek(), c.page.Peek(), c.selectedIdx.Peek(), c.kbdNav.Peek()})
	c.cancelSearch()
	c.dirFilter.Set("")
	c.page.Set(0)
	c.selectedIdx.Set(0)
	loading := &DirViewState{Path: path, Name: name, Loading: true}
	c.dirView.Set(loading)

	go func() {
		listing, err := c.backend.ListDirectory(path)
		c.Post(func() {
			cur := c.dirView.Peek()
			if cur != loading {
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
	var prev navLocation
	if n := len(c.dirStack); n > 0 {
		i := n - 1
		if backToRoot {
			i = 0
		}
		prev = c.dirStack[i]
		clear(c.dirStack[i:])
		c.dirStack = c.dirStack[:i]
	}
	c.dirView.Set(prev.view)
	if c.dirFilter.Peek() != prev.filter {
		c.restoringFilter = &prev.filter
		c.dirFilter.Set(prev.filter)
	}
	c.page.Set(prev.page)
	c.selectedIdx.Set(prev.selected)
	c.kbdNav.Set(prev.keyboard)
	if prev.view == nil && !c.driveMerged.Peek() {
		c.refreshResults()
	}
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
		if c.settingsSeq.Load() != seq {
			c.settingsMu.Unlock()
			return
		}
		res, err := c.backend.UpdateSettings(next)
		c.settingsMu.Unlock()

		c.Post(func() {
			if err != nil {
				if c.settingsSeq.Load() == seq {
					c.settings.Set(c.savedSettings)
					c.showToast(err.Error())
				}
				return
			}
			c.savedSettings = res.Settings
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

// moveSelection moves the keyboard highlight within the current page,
// wrapping top/bottom like the original WebView2 grid.
func (c *Controller) moveSelection(delta int) {
	if c.blockNavigation() {
		return
	}
	c.kbdNav.Set(true)
	if dv := c.dirView.Peek(); dv != nil {
		entries := c.filteredDirEntries(dv, c.dirFilter.Peek())
		if len(entries) == 0 {
			return
		}
		ps := pageSizeFull
		pageStart := min(c.page.Peek()*ps, max(0, len(entries)-1))
		count := min(ps, len(entries)-pageStart)
		if count <= 0 {
			return
		}
		local := min(max(0, c.selectedIdx.Peek()-pageStart), count-1)
		local = gridStep(local, count, delta)
		c.selectedIdx.Set(pageStart + local)
		return
	}
	res := c.results.Peek()
	if len(res) == 0 {
		return
	}
	ps := c.pageSizePeek()
	if ps <= 7 && (delta == 5 || delta == -5) {
		delta /= 5
	}
	pageStart := min(c.page.Peek()*ps, max(0, len(res)-1))
	count := min(ps, len(res)-pageStart)
	if count <= 0 {
		return
	}
	local := min(max(0, c.selectedIdx.Peek()-pageStart), count-1)
	local = gridStep(local, count, delta)
	c.selectedIdx.Set(pageStart + local)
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
	if c.blockNavigation() {
		return
	}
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
	if c.blockNavigation() {
		return
	}
	if c.searchDebounceCancel != nil {
		c.clearSearchNow()
	}
	if c.holding || c.drivePending.Peek() && len(c.results.Peek()) == 0 {
		c.pendingActivation = c.searchSeq.Load()
		return
	}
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
	if c.holding || c.searchDebounceCancel != nil {
		return
	}
	if c.batch.toggle(it) {
		return
	}
	if it.Category == "system" {
		go func() {
			if err := c.backend.RunSystemAction(it.ID); err != nil {
				c.OnToast(err.Error())
			}
		}()
		return
	}
	if it.Category == "calc" {
		if err := c.backend.CopyRawPath(it.Name); err != nil {
			c.showToast(err.Error())
		} else {
			c.showToast(c.tPeek("已复制") + " · " + it.Name)
		}
		return
	}
	if it.Category == "disk" || strings.HasPrefix(it.ID, "disk:") {
		if it.Kind == desktop.KindFolder {
			c.openDirectory(it.Path, it.Name)
			return
		}
		c.showToast(c.t("正在打开") + " · " + it.Name)
		go func() { _ = c.backend.OpenPath(it.Path) }()
		return
	}
	if it.Kind == desktop.KindFolder {
		// Top-level desktop folders enter the folder view and reveal their rail
		// page; nested folders open in the in-app directory browser.
		for _, f := range c.snapshot.Peek().Folders {
			if f.ID == it.ID {
				c.ensureFolderRailPage(f.ID)
				c.setView(f.ID)
				return
			}
		}
		c.openDirectory(it.Path, it.Name)
		return
	}
	if it.Kind == desktop.KindApp {
		c.showToast(c.t("正在打开") + " · " + it.Name)
	}
	go func() { _ = c.backend.LaunchItem(it.ID) }()
}

func (c *Controller) handleEscape() {
	if c.filters.open.Peek() {
		c.filters.open.Set(false)
		return
	}
	if c.tools.preview.Peek() != nil {
		c.stopPreview()
		return
	}
	if c.tools.open.Peek() {
		c.closeTools()
		return
	}
	if c.ruleEditor.id.Peek() != "" {
		c.ruleEditor.id.Set("")
		return
	}
	if c.batch.active.Peek() && c.ctxMenu.Peek() == nil {
		c.batch.close()
		return
	}
	if c.tileDrag.Peek().id != "" {
		c.resetTileDrag()
		return
	}
	if c.ctxMenu.Peek() != nil {
		c.ctxMenu.Set(nil)
		return
	}
	if c.editingFolderID.Peek() != "" {
		c.editingFolderID.Set("")
		return
	}
	if c.tagCreatorOpen.Peek() {
		c.closeTagCreator()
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
		c.clearSearchNow()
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
	c.uiCtx = ctx
	c.postMu.Lock()
	c.postFn = ctx.Post
	c.postMu.Unlock()

	c.shakeAnim = ui.NewAnimated(0, AnimSnap)
	c.swatchBounce = ui.NewAnimated(1, AnimSnap)

	if latest := c.backend.Bootstrap(); len(latest.Snapshot.Items) > 0 || len(latest.Snapshot.Folders) > 0 {
		c.snapshot.Set(latest.Snapshot)
		c.inboxItems.Set(inboxItemsFrom(latest.Snapshot))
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

	ui.Watch(c.query.Get, c.onQueryInput)
	ui.AfterFrame(func() {
		c.measureTagFly()
		// IME composition ended: release any query typed during composition.
		if c.composePending && c.searchInput != nil && c.searchInput.Valid() && !c.searchInput.Composing() {
			c.composePending = false
			c.clearSearchNow()
		}
	})
	ui.Watch(c.dirFilter.Get, func(f, prev string) {
		if saved := c.restoringFilter; saved != nil {
			c.restoringFilter = nil
			if f == *saved {
				return
			}
		}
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
		if c.blockNavigation() {
			return
		}
		if c.searchInput.Valid() && c.activeView.Peek() != "__settings__" && !c.searchInput.Focused() {
			c.searchInput.Focus()
		}
	})
	c.bindNavigation()
	ui.Shortcut(ui.Cmd, ui.KeyZ, c.undoLastCategory)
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
		s.When(func() bool { return c.dragTagID.Get() != "" }, s.Cursor(s.CursorGrabbing)),
	).Children(func() {
		c.padEl = ui.Box().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Padding(U8),
			s.Background(s.Transparent),
		).OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind != ui.PointerPress || ev.Button != 0 {
				return
			}
			b := c.padEl.LayoutBounds()
			if b.W <= 0 || b.H <= 0 {
				return
			}
			const pad = U8
			if ev.Window.X < b.X+pad || ev.Window.X > b.X+b.W-pad || ev.Window.Y < b.Y+pad || ev.Window.Y > b.Y+b.H-pad {
				c.backend.HidePanel()
			}
		}).Children(func() {
			// Floating Matte Island Shell: closed (-10px, 0.92/0.88, opacity 0, 0.2s
			// snappy) -> open (0, 0, 1, 0.36s spring-open), transform-origin top center.
			ui.Row().Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Radius(U30),
				s.Background(ColIslandBg),
				s.BorderWidth(1),
				s.BorderColor(ColIslandBorder),
				s.Overflow(s.Clip),
				s.Align(s.Stretch),
				s.Origin(0.5, 0),
				ui.Animate(&ui.Transition{Animation: AnimIslandClose, Opacity: true, Pose: true}),
				s.When(c.panelOpen.Get, ui.Animate(&ui.Transition{Animation: AnimIslandOpen, Opacity: true, Pose: true})),
				s.When(func() bool { return !c.panelOpen.Get() }, s.Opacity(0.01), s.Y(-U10), s.ScaleX(0.92), s.ScaleY(0.88)),
			).Children(func() {
				c.buildRail()
				c.buildStage()
			})

			// Collapsed-rail floating tooltip bubble (rendered above shell so never clipped)
			c.buildRailTooltipOverlay()

			// Toast & Rename dialog overlays
			c.buildFolderRenameDialog()
			c.buildToast()
		})

		// Window-space overlays (never clipped by the island's rounded overflow)
		c.buildTagCreatorOverlay()
		c.buildFolderCustomizerOverlay()
		c.buildTagDragOverlay()
		c.buildTagFlyOverlay()
		c.buildTagSparksOverlay()
		c.buildTileDragOverlay()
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
			s.Bottom(U16),
			s.Left(0),
			s.Right(0),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Children(func() {
			ui.Box().Style(
				s.Padding(U8, U16),
				s.Radius(PillRadius),
				s.Background(ColToastBg),
				s.Shadow(s.BoxShadow{Y: U12, Blur: U28, Color: s.RGBA(0, 0, 0, 0.22)}),
				ui.Animate(&ui.Transition{
					Animation:    AnimToast,
					Opacity:      true,
					Pose:         true,
					ExitDuration: 160 * time.Millisecond,
					ExitEase:     ui.EaseOut,
					ExitDelay:    -1,
				}),
				s.Enter(s.Opacity(0), s.Y(14), s.Scale(0.92)),
				s.Exit(s.Opacity(0), s.Y(8), s.Scale(0.96)),
			).Children(func() {
				ui.Text(c.toastText).Style(
					s.FontSize(FsUI),
					s.FontWeight(s.Semibold),
					s.TextColor(ColToastFg),
					s.NoWrap(true),
					s.MaxWidth(520),
					s.SingleLine(true),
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
