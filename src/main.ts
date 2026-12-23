import "./styles/main.css";
import { changeLanguage, t } from "./i18n";
import { checkUpdate, renderUpdates } from "./updates";
import { deskApi } from "./api";
import {
  HOME_ICON,
  SYS_ICONS,
  kubaiIcon,
  makeFileMagnet,
  makeFolderMagnet,
  makeNativeMagnetIcon,
} from "./icons";
import type {
  DesktopItem,
  DesktopSnapshot,
  DriveSearchItem,
  DriveStatus,
  FolderEntry,
  HotkeyScope,
  IconStyle,
  SearchResult,
  Settings,
  ThemeMode,
  ThemeState,
} from "./types";

const PAGE_SIZE_FULL = 20; // 5 cols x 4 rows — strictly zero scrollbars
const PAGE_SIZE_INBOX = 15; // 5 cols x 3 rows when Plan B Inbox drawer is open — strictly zero scrollbars
const RAIL_FOLDERS_PER_PAGE = 4; // 88px short-label rail: Home + 4 folders + pager + system dock -> zero scrollbars

const CUSTOMIZER_EMOJIS = [
  "⭐", "💼", "🎓", "⚙️", "🗑️",
  "📚", "🚀", "🎮", "🔥", "💎",
  "📁", "🎨", "📊", "📝", "✨",
];

const FOLDER_PALETTE = [
  { key: "coral", get name() { return t("珊瑚红"); }, color: "#EF6461", dark: "#C84340" },
  { key: "terracotta", get name() { return t("赤陶橙"); }, color: "#E07A5F", dark: "#BA5A41" },
  { key: "amber", get name() { return t("琥珀金"); }, color: "#F59E0B", dark: "#D97706" },
  { key: "sage", get name() { return t("鼠尾草"); }, color: "#52B788", dark: "#3B946B" },
  { key: "emerald", get name() { return t("翡翠绿"); }, color: "#10B981", dark: "#059669" },
  { key: "sky", get name() { return t("天青蓝"); }, color: "#0EA5E9", dark: "#0284C7" },
  { key: "blue", get name() { return t("晴空蓝"); }, color: "#3B82F6", dark: "#2563EB" },
  { key: "indigo", get name() { return t("靛蓝"); }, color: "#6366F1", dark: "#4F46E5" },
  { key: "violet", get name() { return t("紫罗兰"); }, color: "#8B5CF6", dark: "#7C3AED" },
  { key: "rose", get name() { return t("蔷薇粉"); }, color: "#EC4899", dark: "#DB2777" },
  { key: "sand", get name() { return t("暖沙棕"); }, color: "#C2A878", dark: "#9E8457" },
  { key: "slate", get name() { return t("石板灰"); }, color: "#64748B", dark: "#475569" },
];

function matteHexFromHue(hue: number): string {
  // Calibrated matte architectural tone (S=64%, L=54%) so custom hues match DeskMagnet aesthetic
  const s = 0.64;
  const l = 0.54;
  const c = (1 - Math.abs(2 * l - 1)) * s;
  const x = c * (1 - Math.abs(((hue / 60) % 2) - 1));
  const m = l - c / 2;
  let r = 0, g = 0, b = 0;
  if (hue < 60) { r = c; g = x; }
  else if (hue < 120) { r = x; g = c; }
  else if (hue < 180) { g = c; b = x; }
  else if (hue < 240) { g = x; b = c; }
  else if (hue < 300) { r = x; b = c; }
  else { r = c; b = x; }
  const toHex = (v: number) => Math.round((v + m) * 255).toString(16).padStart(2, "0");
  return `#${toHex(r)}${toHex(g)}${toHex(b)}`.toUpperCase();
}

function hueFromHex(hex: string): number {
  const m = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i.exec(hex.trim());
  if (!m) return 210;
  const r = parseInt(m[1], 16) / 255;
  const g = parseInt(m[2], 16) / 255;
  const b = parseInt(m[3], 16) / 255;
  const mx = Math.max(r, g, b), mn = Math.min(r, g, b);
  const d = mx - mn;
  if (d === 0) return 210;
  let h = 0;
  if (mx === r) h = ((g - b) / d) % 6;
  else if (mx === g) h = (b - r) / d + 2;
  else h = (r - g) / d + 4;
  return Math.round((h * 60 + 360) % 360);
}

const INBOX_CATEGORIES = [
  { id: "dev", get label() { return t("开发"); } },
  { id: "ai", label: "AI" },
  { id: "daily", get label() { return t("日常"); } },
  { id: "game", get label() { return t("游戏"); } },
  { id: "file", get label() { return t("文件"); } },
] as const;

const CATEGORIES = [
  { id: "all", get label() { return t("全部"); } },
  { id: "dev", get label() { return t("开发"); } },
  { id: "ai", label: "AI" },
  { id: "daily", get label() { return t("日常"); } },
  { id: "game", get label() { return t("游戏"); } },
  { id: "file", get label() { return t("文件"); } },
  { id: "folder", get label() { return t("文件夹"); } },
] as const;

const SYSTEM_ITEMS = [
  { id: "pc" as const, get name() { return t("此电脑"); }, icon: SYS_ICONS.pc },
  { id: "explorer" as const, get name() { return t("资源管理器"); }, icon: SYS_ICONS.explorer },
  { id: "recycle" as const, get name() { return t("回收站"); }, icon: SYS_ICONS.recycle },
];

const HOTKEY_PRESETS = ["Alt+Space", "Ctrl+K", "Alt+Q", "F1"];

interface AppState {
  isOpen: boolean;
  railExpanded: boolean;
  railPage: number;
  activeView: string; // "all" | folder.id | "__settings__"
  settingsTab: "general" | "appearance" | "drives" | "updates";
  category: string;
  query: string;
  page: number;
  selectedIdx: number;
  recordingHotkey: boolean;
  inboxOpen: boolean;
  inboxIdx: number;
  editingFolderId: string | null;

  snapshot: DesktopSnapshot;
  results: SearchResult[];
  drives: DriveStatus[];
  diskTotal: number;
  diskDurationMs: number;
  settings: Settings;
  theme: ThemeState;
  hotkeyError: string;
  appVersion: string;
}

const state: AppState = {
  isOpen: false,
  railExpanded: false,
  railPage: 0,
  activeView: "all",
  settingsTab: "general",
  category: "all",
  query: "",
  page: 0,
  selectedIdx: 0,
  recordingHotkey: false,
  inboxOpen: false,
  inboxIdx: 0,
  editingFolderId: null,

  snapshot: {
    desktopPath: "",
    items: [],
    folders: [],
    totalCount: 0,
    updatedAt: 0,
  },
  results: [],
  drives: [],
  diskTotal: 0,
  diskDurationMs: 0,
  settings: {
    language: "zh",
    autoCheck: true,
    hotkey: "Alt+Space",
    hotkeyScope: "desktop_only",
    disableInGames: true,
    autoStart: false,
    theme: "system",
    iconStyle: "magnet",
    hideDesktopIcons: false,
    closeOnLaunch: true,
    closeOnBlur: true,
    includePublicDesktop: true,
    railExpanded: false,
    idleSuspend: true,
    indexedDrives: [],
    indexSkipNoise: true,
  },
  theme: { mode: "system", resolved: "light" },
  hotkeyError: "",
  appVersion: "1.1.3",
};

const dom = {
  backdrop: document.getElementById("backdrop")!,
  islandShell: document.getElementById("islandShell")!,
  railToggleBtn: document.getElementById("railToggleBtn")!,
  railToggleIcon: document.getElementById("railToggleIcon")!,
  railEdgeHandle: document.getElementById("railEdgeHandle")!,
  railNav: document.getElementById("railNav")!,
  railActivePill: document.getElementById("railActivePill")!,
  railHomeSlot: document.getElementById("railHomeSlot")!,
  railFolderViewport: document.getElementById("railFolderViewport")!,
  railFolderList: document.getElementById("railFolderList")!,
  railPager: document.getElementById("railPager")!,
  railSystem: document.getElementById("railSystem")!,
  folderCustomizer: document.getElementById("folderCustomizer")!,
  contextMenu: document.getElementById("contextMenu")!,
  railTooltip: document.getElementById("railTooltip")!,
  stageHeader: document.getElementById("stageHeader")!,
  stageBody: document.getElementById("stageBody")!,
  inboxDrawer: document.getElementById("inboxDrawer")!,
  gridViewport: document.getElementById("gridViewport")!,
  magnetGrid: document.getElementById("magnetGrid")!,
  stageFooter: document.getElementById("stageFooter")!,
  settingsStage: document.getElementById("settingsStage")!,
  toastPill: document.getElementById("toastPill")!,
  bevelFlood: document.getElementById("bevelFlood")!,
};

let searchSeq = 0;
let searchDebounceTimer: number | null = null;
let searchComposing = false;
let toastTimer: number | null = null;
let wheelLockUntil = 0;
let railWheelLockUntil = 0;
const renderedPageItems = new Map<string, SearchResult>();

// =========================================================================
// Theme & Toast
// =========================================================================
function applyTheme(ts: ThemeState) {
  const changed = state.theme.resolved !== ts.resolved;
  state.theme = ts;
  document.documentElement.setAttribute("data-theme", ts.resolved);
  dom.bevelFlood.setAttribute(
    "flood-color",
    ts.resolved === "light" ? "#CDD4DF" : "#2B303A"
  );
  if (changed && state.activeView !== "__settings__" && state.results.length > 0) {
    renderGrid();
    renderInboxDrawer();
  }
}

function showToast(msg: string) {
  dom.toastPill.textContent = msg;
  dom.toastPill.classList.add("is-visible");
  if (toastTimer !== null) window.clearTimeout(toastTimer);
  toastTimer = window.setTimeout(() => {
    dom.toastPill.classList.remove("is-visible");
  }, 2000);
}

// =========================================================================
// Left Magnetic Rail (Zero-Scroll Paged Folder Dock)
// =========================================================================
function totalRailPages(): number {
  return Math.max(1, Math.ceil(state.snapshot.folders.length / RAIL_FOLDERS_PER_PAGE));
}

function renderRail(slideDir: -1 | 0 | 1 = 0, useFlip = false) {
  const prevRects = new Map<string, DOMRect>();
  if (useFlip && slideDir === 0) {
    dom.railFolderList.querySelectorAll<HTMLElement>(".rail-item[data-id]").forEach((el) => {
      if (el.dataset.id) prevRects.set(el.dataset.id, el.getBoundingClientRect());
    });
  }

  const maxPage = totalRailPages() - 1;
  if (state.railPage > maxPage) state.railPage = maxPage;

  // 1. Pinned Home slot
  dom.railHomeSlot.innerHTML = "";
  const homeBtn = createRailButton({
    id: "all",
    get name() { return t("全部桌面"); },
    count: state.snapshot.items.length,
    iconHtml: HOME_ICON,
    idx: 0,
    pinned: false,
    launchCount: 0,
    isFolder: false,
  });
  dom.railHomeSlot.appendChild(homeBtn);

  // 2. Paged Folders (4 per page on 88px short-label rail -> zero scrollbar!)
  const start = state.railPage * RAIL_FOLDERS_PER_PAGE;
  const pageFolders = state.snapshot.folders.slice(start, start + RAIL_FOLDERS_PER_PAGE);

  dom.railFolderList.innerHTML = "";
  pageFolders.forEach((f, i) => {
    const btn = createRailButton({
      id: f.id,
      name: f.name,
      count: f.itemCount,
      iconHtml: makeFolderMagnet(f.color, f.darkColor, f.stamp, 28, f.badge),
      idx: i + 1,
      pinned: f.pinned,
      launchCount: f.launchCount,
      isFolder: true,
    });
    dom.railFolderList.appendChild(btn);
  });

  if (slideDir !== 0) {
    dom.railFolderList.animate(
      [
        { opacity: 0.25, transform: `translate3d(0, ${slideDir * 16}px, 0)` },
        { opacity: 1, transform: "translate3d(0, 0, 0)" },
      ],
      { duration: 280, easing: "cubic-bezier(0.22, 1.1, 0.36, 1)" }
    );
  } else if (useFlip && prevRects.size > 0) {
    // Plan 4: Smooth FLIP bubble-up animation when a folder rises in frecency
    dom.railFolderList.querySelectorAll<HTMLElement>(".rail-item[data-id]").forEach((el) => {
      const prev = el.dataset.id ? prevRects.get(el.dataset.id) : undefined;
      if (!prev) return;
      const next = el.getBoundingClientRect();
      const dy = prev.top - next.top;
      if (Math.abs(dy) > 1) {
        el.animate(
          [
            { transform: `translate3d(0, ${dy}px, 0)` },
            { transform: "translate3d(0, 0, 0)" },
          ],
          { duration: 400, easing: "cubic-bezier(0.22, 1.12, 0.36, 1)" }
        );
      }
    });
  }

  // 3. Compact Rail Pager
  const pages = totalRailPages();
  if (pages > 1) {
    dom.railPager.hidden = false;
    dom.railPager.innerHTML = `
      <button class="rail-page-btn" id="railPrevBtn" title="${t("上一页文件夹")}" ${state.railPage === 0 ? "disabled" : ""}>
        ${kubaiIcon("chevronUp", 14)}
      </button>
      <span class="rail-page-label">${state.railPage + 1}/${pages}</span>
      <button class="rail-page-btn" id="railNextBtn" title="${t("下一页文件夹")}" ${state.railPage >= pages - 1 ? "disabled" : ""}>
        ${kubaiIcon("chevronDown", 14)}
      </button>
    `;
    dom.railPager.querySelector("#railPrevBtn")?.addEventListener("click", () => changeRailPage(-1));
    dom.railPager.querySelector("#railNextBtn")?.addEventListener("click", () => changeRailPage(1));
  } else {
    dom.railPager.hidden = true;
    dom.railPager.innerHTML = "";
  }

  // 4. Bottom System Trio + Settings
  renderRailSystem(pageFolders.length + 1);

  requestAnimationFrame(updateRailActivePill);
}

function createRailButton(opts: {
  id: string;
  name: string;
  count: number;
  iconHtml: string;
  idx: number;
  pinned: boolean;
  launchCount: number;
  isFolder: boolean;
}): HTMLButtonElement {
  const btn = document.createElement("button");
  btn.className = `rail-item${state.activeView === opts.id ? " is-active" : ""}`;
  btn.dataset.id = opts.id;
  btn.style.setProperty("--i", String(opts.idx));
  btn.innerHTML = `
    <span class="rail-icon-slot">
      ${opts.iconHtml}
      ${opts.pinned ? '<span class="rail-pin-dot" aria-hidden="true"></span>' : ""}
    </span>
    <span class="rail-short-cap">${escapeHtml(opts.name)}</span>
    <span class="rail-item-meta">
      <span class="rail-item-title">${escapeHtml(opts.name)}</span>
      <span class="rail-item-badge">${opts.count}</span>
    </span>
  `;
  btn.addEventListener("click", () => {
    selectView(opts.id);
    if (opts.isFolder) {
      void deskApi.visitFolder(opts.id);
    }
  });
  if (opts.isFolder) {
    btn.addEventListener("contextmenu", (e) => {
      e.preventDefault();
      e.stopPropagation();
      openContextMenu(e.clientX, e.clientY, opts.id, true, "rail");
    });
  }
  const freqTip =
    opts.isFolder && opts.launchCount > 0
      ? ` · ${t("已打开")} ${opts.launchCount} ${t("次")}`
      : "";
  bindTooltip(btn, opts.isFolder ? `${opts.name}${freqTip}${t("（右键自定义贴纸）")}` : opts.name);
  return btn;
}

function renderRailSystem(baseIndex: number) {
  dom.railSystem.innerHTML = "";

  SYSTEM_ITEMS.forEach((sys, idx) => {
    const btn = document.createElement("button");
    btn.className = "sys-btn";
    btn.style.setProperty("--i", String(baseIndex + idx));
    btn.innerHTML = `
      <span class="rail-icon-slot">${sys.icon}</span>
      <span class="rail-item-meta">
        <span class="rail-item-title">${sys.name}</span>
      </span>
    `;
    btn.addEventListener("click", () => {
      showToast(`${t("正在打开")} · ${sys.name}`);
      void deskApi.openSystem(sys.id);
    });
    btn.addEventListener("contextmenu", (e) => {
      e.preventDefault();
      e.stopPropagation();
      void openSystemContextMenu(e.clientX, e.clientY, sys.id);
    });
    bindTooltip(btn, `${sys.name}${t("（右键常用功能）")}`);
    dom.railSystem.appendChild(btn);
  });

  // Settings entry (matching 3D white-border fridge-magnet gear sticker)
  const settingsBtn = document.createElement("button");
  settingsBtn.className = `sys-btn${state.activeView === "__settings__" ? " is-active" : ""}`;
  settingsBtn.dataset.id = "__settings__";
  settingsBtn.style.setProperty("--i", String(baseIndex + SYSTEM_ITEMS.length));
  settingsBtn.innerHTML = `
    <span class="rail-icon-slot">${SYS_ICONS.settings}</span>
    <span class="rail-item-meta">
      <span class="rail-item-title">${t("偏好设置")}</span>
    </span>
  `;
  settingsBtn.addEventListener("click", () => {
    if (state.activeView === "__settings__") {
      selectView("all");
    } else {
      selectView("__settings__");
    }
  });
  bindTooltip(settingsBtn, t("偏好设置"));
  dom.railSystem.appendChild(settingsBtn);
}

function changeRailPage(delta: -1 | 1) {
  const next = state.railPage + delta;
  const maxPage = totalRailPages() - 1;
  if (next < 0 || next > maxPage) return;
  state.railPage = next;
  hideTooltip();
  renderRail(delta);
}

function layoutOffsetTop(el: HTMLElement, ancestor: HTMLElement): number {
  let top = 0;
  let node: HTMLElement | null = el;
  while (node && node !== ancestor) {
    top += node.offsetTop;
    node = node.offsetParent as HTMLElement | null;
  }
  return top;
}

function updateRailActivePill() {
  const activeBtn = dom.railNav.querySelector<HTMLElement>(
    `.rail-item[data-id="${CSS.escape(state.activeView)}"]`
  );
  dom.railNav.querySelectorAll(".rail-item").forEach((el) => {
    el.classList.toggle("is-active", el === activeBtn);
  });
  dom.railSystem.querySelectorAll(".sys-btn").forEach((el) => {
    el.classList.toggle(
      "is-active",
      (el as HTMLElement).dataset.id === state.activeView
    );
  });

  if (!activeBtn) {
    dom.railActivePill.classList.add("is-hidden");
    return;
  }
  // Use pure layout offsets (immune to ancestor transform: scale() during hotkey open animation)
  const offsetY = layoutOffsetTop(activeBtn, dom.railNav);
  const pillH = activeBtn.offsetHeight;
  if (pillH <= 0) return;
  dom.railActivePill.classList.remove("is-hidden");
  dom.railActivePill.style.transform = `translate3d(0, ${Math.round(offsetY)}px, 0)`;
  dom.railActivePill.style.height = `${Math.round(pillH)}px`;
}

function bindTooltip(el: HTMLElement, text: string) {
  el.addEventListener("mouseenter", () => {
    if (state.railExpanded || !state.isOpen) return;
    const rect = el.getBoundingClientRect();
    dom.railTooltip.textContent = text;
    dom.railTooltip.style.left = `${Math.round(rect.right + 12)}px`;
    dom.railTooltip.style.top = `${Math.round(rect.top + rect.height / 2)}px`;
    dom.railTooltip.classList.add("is-visible");
  });
  el.addEventListener("mouseleave", hideTooltip);
}

function hideTooltip() {
  dom.railTooltip.classList.remove("is-visible");
}

function toggleRail(force?: boolean, persist = true) {
  state.railExpanded = typeof force === "boolean" ? force : !state.railExpanded;
  dom.islandShell.classList.toggle("rail-expanded", state.railExpanded);
  if (state.railExpanded) hideTooltip();
  requestAnimationFrame(updateRailActivePill);
  if (persist) {
    void deskApi.setRailExpanded(state.railExpanded);
  }
}

function renderEnamelPaletteMarkup(activeKey: string, activeHex: string): string {
  const matched = FOLDER_PALETTE.find(
    (p) => p.key === activeKey || p.color.toUpperCase() === activeHex.toUpperCase()
  );
  const label = matched ? matched.name : activeHex.toUpperCase();
  const hueVal = hueFromHex(activeHex);

  return `
    <div class="ctx-section-head">
      <span>${t("冰箱贴色盘")}</span>
      <span class="ctx-color-name" data-color-preview-name>${escapeHtml(label)}</span>
    </div>
    <div class="enamel-palette">
      ${FOLDER_PALETTE.map((p) => {
        const isActive =
          activeKey === p.key || p.color.toUpperCase() === activeHex.toUpperCase();
        return `<button class="enamel-chip${isActive ? " is-active" : ""}"
          data-enamel-key="${p.key}"
          data-enamel-name="${p.name}"
          style="--chip-bg:${p.color};--chip-dark:${p.dark};"
          title="${p.name}">
          ${isActive ? kubaiIcon("check", 12) : ""}
        </button>`;
      }).join("")}
    </div>
    <div class="hue-bar-wrap" title="${t("拖动自由调配哑光色相")}">
      <input type="range" class="hue-slider" min="0" max="359" value="${hueVal}" data-hue-slider />
    </div>
  `;
}

function bindEnamelPaletteEvents(container: HTMLElement, folderId: string, closeOnPick: boolean) {
  const nameEl = container.querySelector<HTMLElement>("[data-color-preview-name]");
  const defaultName = nameEl?.textContent ?? "";

  container.querySelectorAll<HTMLButtonElement>("[data-enamel-key]").forEach((btn) => {
    btn.addEventListener("mouseenter", () => {
      if (nameEl && btn.dataset.enamelName) nameEl.textContent = btn.dataset.enamelName;
    });
    btn.addEventListener("mouseleave", () => {
      if (nameEl) nameEl.textContent = defaultName;
    });
    btn.addEventListener("click", () => {
      const key = btn.dataset.enamelKey!;
      const label = btn.dataset.enamelName || key;
      void deskApi.setFolderStyle(folderId, "__keep__", key);
      showToast(`${t("磁贴配色")} · ${label}`);
      if (closeOnPick) closeContextMenu();
    });
  });

  const slider = container.querySelector<HTMLInputElement>("[data-hue-slider]");
  let hueTimer: number | null = null;
  slider?.addEventListener("input", () => {
    const hex = matteHexFromHue(Number(slider.value));
    if (nameEl) nameEl.textContent = hex;
    if (hueTimer !== null) window.clearTimeout(hueTimer);
    hueTimer = window.setTimeout(() => {
      void deskApi.setFolderStyle(folderId, "__keep__", hex);
    }, 60);
  });
}

// =========================================================================
// DeskMagnet Matte Context Menu (Built-in 3D Enamel Palette + Quick Actions)
// =========================================================================
function formatBytes(bytes: number): string {
  if (bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let v = bytes;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v >= 100 ? Math.round(v) : v.toFixed(1)} ${units[i]}`;
}

function positionContextMenu(
  clientX: number,
  clientY: number,
  anchor: "rail" | "grid" = "grid"
) {
  dom.contextMenu.hidden = false;
  const shellRect = dom.islandShell.getBoundingClientRect();
  const menuW = dom.contextMenu.offsetWidth;
  const menuH = dom.contextMenu.offsetHeight;

  let left: number;
  let top: number;
  if (anchor === "rail") {
    // Open cleanly to the right of the left rail so sidebar labels are never obscured.
    const railEl = dom.islandShell.querySelector<HTMLElement>(".rail-wrap");
    const railW = railEl ? railEl.offsetWidth : state.railExpanded ? 228 : 88;
    left = railW + 16;
    top = clientY - shellRect.top - 16;
  } else {
    left = clientX - shellRect.left + 16;
    top = clientY - shellRect.top + 8;
    if (left + menuW > shellRect.width - 14) {
      left = clientX - shellRect.left - menuW - 16;
    }
  }

  left = Math.max(14, Math.min(shellRect.width - menuW - 14, left));
  top = Math.max(14, Math.min(shellRect.height - menuH - 14, top));
  dom.contextMenu.style.left = `${Math.round(left)}px`;
  dom.contextMenu.style.top = `${Math.round(top)}px`;
}

async function openSystemContextMenu(
  clientX: number,
  clientY: number,
  kind: "pc" | "explorer" | "recycle"
) {
  hideTooltip();
  closeFolderCustomizer();

  if (kind === "pc") {
    dom.contextMenu.innerHTML = `
      <div class="ctx-meta-header"><span>${t("此电脑")}</span><span class="ctx-meta-val">${t("系统工具")}</span></div>
      <button class="ctx-item" data-sys-act="pc_open" data-label="${t("此电脑")}">
        <span class="ctx-item-left">${kubaiIcon("monitor", 14)}<span>${t("打开此电脑")}</span></span>
      </button>
      <button class="ctx-item" data-sys-act="pc_about" data-label="${t("系统属性")}">
        <span class="ctx-item-left">${kubaiIcon("laptop", 14)}<span>${t("系统属性 / 关于本机")}</span></span>
      </button>
      <button class="ctx-item" data-sys-act="pc_storage" data-label="${t("存储空间")}">
        <span class="ctx-item-left">${kubaiIcon("layers", 14)}<span>${t("存储空间管理")}</span></span>
      </button>
      <div class="ctx-sep"></div>
      <button class="ctx-item" data-sys-act="pc_devmgmt" data-label="${t("设备管理器")}">
        <span class="ctx-item-left">${kubaiIcon("sliders", 14)}<span>${t("设备管理器")}</span></span>
      </button>
      <button class="ctx-item" data-sys-act="pc_diskmgmt" data-label="${t("磁盘管理")}">
        <span class="ctx-item-left">${kubaiIcon("layoutGrid", 14)}<span>${t("磁盘管理")}</span></span>
      </button>
      <button class="ctx-item" data-sys-act="pc_taskmgr" data-label="${t("任务管理器")}">
        <span class="ctx-item-left">${kubaiIcon("sparkles", 14)}<span>${t("任务管理器")}</span></span>
      </button>
      <div class="ctx-sep"></div>
      <button class="ctx-item" data-sys-act="pc_control" data-label="${t("控制面板")}">
        <span class="ctx-item-left">${kubaiIcon("settings", 14)}<span>${t("控制面板")}</span></span>
      </button>
      <button class="ctx-item" data-sys-act="pc_terminal" data-label="${t("Windows 终端")}">
        <span class="ctx-item-left">${kubaiIcon("keyboard", 14)}<span>${t("打开终端")}</span></span>
      </button>
    `;
  } else if (kind === "explorer") {
    dom.contextMenu.innerHTML = `
      <div class="ctx-meta-header"><span>${t("资源管理器")}</span><span class="ctx-meta-val">${t("快捷位置")}</span></div>
      <button class="ctx-item" data-sys-act="exp_open" data-label="${t("资源管理器")}">
        <span class="ctx-item-left">${kubaiIcon("layers", 14)}<span>${t("打开资源管理器")}</span></span>
      </button>
      <div class="ctx-sep"></div>
      <button class="ctx-item" data-sys-act="exp_downloads" data-label="${t("下载")}">
        <span class="ctx-item-left">${kubaiIcon("chevronDown", 14)}<span>${t("下载文件夹")}</span></span>
      </button>
      <button class="ctx-item" data-sys-act="exp_documents" data-label="${t("文档")}">
        <span class="ctx-item-left">${kubaiIcon("layoutGrid", 14)}<span>${t("文档文件夹")}</span></span>
      </button>
      <button class="ctx-item" data-sys-act="exp_pictures" data-label="${t("图片")}">
        <span class="ctx-item-left">${kubaiIcon("sparkles", 14)}<span>${t("图片文件夹")}</span></span>
      </button>
      <button class="ctx-item" data-sys-act="exp_desktop" data-label="${t("桌面目录")}">
        <span class="ctx-item-left">${kubaiIcon("monitor", 14)}<span>${t("桌面原始目录")}</span></span>
      </button>
      <div class="ctx-sep"></div>
      <button class="ctx-item" data-sys-act="exp_home" data-label="${t("用户主目录")}">
        <span class="ctx-item-left">${kubaiIcon("laptop", 14)}<span>${t("用户主目录")}</span></span>
      </button>
    `;
  } else {
    const rb = await deskApi.getRecycleBinInfo();
    const empty = rb.items <= 0;
    const statusText = empty
      ? t("已空")
      : `${rb.items} ${t("项")} · ${formatBytes(rb.bytes)}`;

    dom.contextMenu.innerHTML = `
      <div class="ctx-meta-header"><span>${t("回收站")}</span><span class="ctx-meta-val">${escapeHtml(statusText)}</span></div>
      <button class="ctx-item" data-sys-act="bin_open" data-label="${t("回收站")}">
        <span class="ctx-item-left">${kubaiIcon("layers", 14)}<span>${t("打开回收站")}</span></span>
      </button>
      <button class="ctx-item" data-sys-act="bin_storage" data-label="${t("存储感知设置")}">
        <span class="ctx-item-left">${kubaiIcon("sliders", 14)}<span>${t("自动清理与存储设置")}</span></span>
      </button>
      <div class="ctx-sep"></div>
      <button class="ctx-item is-danger" id="ctxEmptyBinBtn" ${empty ? "disabled" : ""}>
        <span class="ctx-item-left">${kubaiIcon("x", 14)}<span>${empty ? t("回收站已空") : t("清空回收站…")}</span></span>
      </button>
    `;

    dom.contextMenu.querySelector("#ctxEmptyBinBtn")?.addEventListener("click", async () => {
      closeContextMenu();
      const cleared = await deskApi.emptyRecycleBin();
      if (cleared) showToast(t("回收站已清空"));
    });
  }

  dom.contextMenu.querySelectorAll<HTMLButtonElement>("[data-sys-act]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const act = btn.dataset.sysAct!;
      const label = btn.dataset.label || "";
      closeContextMenu();
      showToast(`${t("正在打开")} · ${label}`);
      void deskApi.runSystemAction(act);
    });
  });

  positionContextMenu(clientX, clientY, "rail");
}

// Measure and clamp helper used by item/folder context menu too
function closeContextMenu() {
  dom.contextMenu.hidden = true;
}

function openContextMenu(
  clientX: number,
  clientY: number,
  id: string,
  isFolder: boolean,
  anchor: "rail" | "grid" = "grid"
) {
  hideTooltip();
  closeFolderCustomizer();

  const folder = isFolder ? state.snapshot.folders.find((f) => f.id === id) : undefined;
  let item: DesktopItem | undefined;
  if (!isFolder) {
    item =
      state.snapshot.items.find((x) => x.id === id) ??
      state.results.find((x) => x.id === id);
  }
  if (!folder && !item) return;

  // Disk index results have a focused context menu (open, reveal, copy full path)
  if (item && item.id.startsWith("disk:")) {
    const diskPath = item.path;
    const diskName = item.name;
    dom.contextMenu.innerHTML = `
      <div class="ctx-meta-header"><span>${escapeHtml(diskName)}</span><span class="ctx-meta-val">${escapeHtml(item.ext || "FILE")}</span></div>
      <button class="ctx-item" data-disk-act="open">
        <span class="ctx-item-left">${kubaiIcon("sparkles", 14)}<span>${t("打开")}</span></span>
      </button>
      <button class="ctx-item" data-disk-act="reveal">
        <span class="ctx-item-left">${kubaiIcon("search", 14)}<span>${t("在资源管理器中定位")}</span></span>
      </button>
      <div class="ctx-sep"></div>
      <button class="ctx-item" data-disk-act="copy">
        <span class="ctx-item-left">${kubaiIcon("check", 14)}<span>${t("复制完整路径")}</span></span>
      </button>
    `;
    dom.contextMenu.querySelectorAll<HTMLButtonElement>("[data-disk-act]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        const act = btn.dataset.diskAct;
        closeContextMenu();
        if (act === "open") {
          showToast(`${t("正在打开")} · ${diskName}`);
          await deskApi.openPath(diskPath);
        } else if (act === "reveal") {
          await deskApi.revealPath(diskPath);
        } else if (act === "copy") {
          await deskApi.copyRawPath(diskPath);
          showToast(t("已复制完整路径"));
        }
      });
    });
    positionContextMenu(clientX, clientY, anchor);
    return;
  }

  const pinned = folder ? folder.pinned : Boolean(item?.pinned);
  const name = folder ? folder.name : item!.name;

  if (folder) {
    dom.contextMenu.innerHTML = `
      <button class="ctx-item" data-act="open">
        <span class="ctx-item-left">${kubaiIcon("layers", 14)}<span>${t("在资源管理器中打开")}</span></span>
      </button>
      <button class="ctx-item" data-act="reveal">
        <span class="ctx-item-left">${kubaiIcon("search", 14)}<span>${t("定位到桌面位置")}</span></span>
      </button>
      <div class="ctx-sep"></div>
      <div class="ctx-section">
        ${renderEnamelPaletteMarkup(folder.colorKey, folder.color)}
      </div>
      <div class="ctx-sep"></div>
      <button class="ctx-item" data-act="pin">
        <span class="ctx-item-left">${kubaiIcon("pin", 14)}<span>${pinned ? t("取消置顶") : t("置顶到磁轨前排")}</span></span>
      </button>
      <button class="ctx-item" data-act="customize">
        <span class="ctx-item-left">${kubaiIcon("sparkles", 14)}<span>${t("自定义贴纸 / 简称与 Emoji…")}</span></span>
      </button>
      <button class="ctx-item" data-act="copy">
        <span class="ctx-item-left">${kubaiIcon("check", 14)}<span>${t("复制完整路径")}</span></span>
      </button>
      <div class="ctx-sep"></div>
      <button class="ctx-item is-danger" data-act="trash">
        <span class="ctx-item-left">${kubaiIcon("x", 14)}<span>${t("移至回收站…")}</span></span>
      </button>
    `;
    bindEnamelPaletteEvents(dom.contextMenu, folder.id, true);
  } else if (item) {
    const curCat = item.category;
    dom.contextMenu.innerHTML = `
      <button class="ctx-item" data-act="open">
        <span class="ctx-item-left">${kubaiIcon("sparkles", 14)}<span>${t("打开")}</span></span>
      </button>
      <button class="ctx-item" data-act="reveal">
        <span class="ctx-item-left">${kubaiIcon("search", 14)}<span>${t("在资源管理器中定位")}</span></span>
      </button>
      <div class="ctx-sep"></div>
      <div class="ctx-section">
        <div class="ctx-section-head"><span>${t("快速归类")}</span></div>
        <div class="ctx-cat-pills">
          ${INBOX_CATEGORIES.map(
            (c) =>
              `<button class="preset-pill${curCat === c.id ? " is-active" : ""}" data-ctx-cat="${c.id}">${c.label}</button>`
          ).join("")}
        </div>
      </div>
      <div class="ctx-sep"></div>
      <button class="ctx-item" data-act="pin">
        <span class="ctx-item-left">${kubaiIcon("pin", 14)}<span>${pinned ? t("取消置顶") : t("置顶磁贴")}</span></span>
      </button>
      <button class="ctx-item" data-act="copy">
        <span class="ctx-item-left">${kubaiIcon("check", 14)}<span>${t("复制完整路径")}</span></span>
      </button>
      <div class="ctx-sep"></div>
      <button class="ctx-item is-danger" data-act="trash">
        <span class="ctx-item-left">${kubaiIcon("x", 14)}<span>${t("移至回收站…")}</span></span>
      </button>
    `;
    dom.contextMenu.querySelectorAll<HTMLButtonElement>("[data-ctx-cat]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const cat = btn.dataset.ctxCat!;
        closeContextMenu();
        void deskApi.setItemCategory(id, cat);
        showToast(`${t("已归类")} · ${name}`);
      });
    });
  }

  dom.contextMenu.querySelectorAll<HTMLButtonElement>("[data-act]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const act = btn.dataset.act;
      closeContextMenu();
      switch (act) {
        case "open":
          showToast(`${t("正在打开")} · ${name}`);
          if (isFolder) await deskApi.openFolderInExplorer(id);
          else await deskApi.launchItem(id);
          break;
        case "reveal":
          await deskApi.revealItem(id);
          break;
        case "pin": {
          const nextPin = await deskApi.togglePin(id);
          showToast(nextPin ? `${t("已置顶")} · ${name}` : `${t("已取消置顶")} · ${name}`);
          break;
        }
        case "customize":
          openFolderCustomizer(id);
          break;
        case "copy":
          await deskApi.copyPath(id);
          showToast(t("已复制完整路径"));
          break;
        case "trash": {
          const trashed = await deskApi.trashItem(id);
          if (trashed) showToast(`${t("已移至回收站")} · ${name}`);
          break;
        }
      }
    });
  });

  positionContextMenu(clientX, clientY, anchor);
}

// =========================================================================
// Plan 4 · Folder Sticker Customizer (Emoji / 2-Char Badge + Enamel Palette + Pin)
// =========================================================================
function openFolderCustomizer(folderId: string) {
  const folder = state.snapshot.folders.find((f) => f.id === folderId);
  if (!folder) return;
  closeContextMenu();
  state.editingFolderId = folderId;
  renderFolderCustomizer(folder);
  const railEl = dom.islandShell.querySelector<HTMLElement>(".rail-wrap");
  if (railEl) {
    dom.folderCustomizer.style.left = `${Math.round(railEl.offsetWidth + 16)}px`;
  }
  dom.folderCustomizer.hidden = false;
}

function closeFolderCustomizer() {
  state.editingFolderId = null;
  dom.folderCustomizer.hidden = true;
}

function renderFolderCustomizer(folder: FolderEntry) {
  const iconPreview = makeFolderMagnet(
    folder.color,
    folder.darkColor,
    folder.stamp,
    34,
    folder.badge
  );

  dom.folderCustomizer.innerHTML = `
    <div class="customizer-head">
      <span class="customizer-title" title="${escapeAttr(folder.name)}">${t("自定义贴纸")} · ${escapeHtml(folder.name)}</span>
      <button id="custCloseBtn" class="rail-page-btn" aria-label="${t("关闭")}">${kubaiIcon("x", 12)}</button>
    </div>
    <div class="customizer-input-row">
      <div class="customizer-preview">${iconPreview}</div>
      <input id="custBadgeInput" class="customizer-input" maxlength="2" placeholder="${t("输入 1~2 字简称")}" value="${escapeAttr(folder.customBadge || "")}" autocomplete="off" />
    </div>
    <div class="emoji-grid">
      ${CUSTOMIZER_EMOJIS.map(
        (em) =>
          `<button class="emoji-btn${folder.badge === em ? " is-active" : ""}" data-cust-emoji="${em}">${em}</button>`
      ).join("")}
    </div>
    ${renderEnamelPaletteMarkup(folder.colorKey, folder.color)}
    <div class="customizer-foot">
      <button id="custPinBtn" class="preset-pill${folder.pinned ? " is-active" : ""}">${folder.pinned ? t("已置顶前排") : t("置顶到前排")}</button>
      <button id="custResetBtn" class="preset-pill">${t("恢复默认")}</button>
    </div>
  `;

  dom.folderCustomizer.querySelector("#custCloseBtn")?.addEventListener("click", closeFolderCustomizer);

  const badgeInput = dom.folderCustomizer.querySelector<HTMLInputElement>("#custBadgeInput");
  badgeInput?.addEventListener("change", () => {
    const val = badgeInput.value.trim();
    void deskApi.setFolderStyle(folder.id, val, "__keep__");
  });
  badgeInput?.addEventListener("keydown", (e) => {
    if (e.key === "Enter") {
      e.stopPropagation();
      const val = badgeInput.value.trim();
      void deskApi.setFolderStyle(folder.id, val, "__keep__");
      showToast(`${t("贴纸印章已更新")} · ${val || t("默认")}`);
    }
  });

  dom.folderCustomizer.querySelectorAll<HTMLButtonElement>("[data-cust-emoji]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const em = btn.dataset.custEmoji!;
      void deskApi.setFolderStyle(folder.id, em, "__keep__");
      showToast(`${t("贴纸已设为")} ${em}`);
    });
  });

  bindEnamelPaletteEvents(dom.folderCustomizer, folder.id, false);

  dom.folderCustomizer.querySelector("#custPinBtn")?.addEventListener("click", async () => {
    const pinned = await deskApi.togglePin(folder.id);
    showToast(pinned ? `${t("已置顶")} · ${folder.name}` : `${t("已取消置顶")} · ${folder.name}`);
  });

  dom.folderCustomizer.querySelector("#custResetBtn")?.addEventListener("click", () => {
    void deskApi.setFolderStyle(folder.id, "__reset__", "__reset__");
    showToast(t("已恢复默认文件夹贴纸"));
  });
}

// =========================================================================
// Right Stage Header (Search + Segments / Folder Bar / Settings Bar)
// =========================================================================
function renderStageHeader() {
  if (state.activeView === "__settings__") {
    dom.stageHeader.innerHTML = `
      <div class="folder-bar">
        <button id="backAllBtn" class="back-pill">${kubaiIcon("arrowLeft", 14)}<span>${t("返回桌面")}</span></button>
        <span class="folder-title-text">${t("偏好设置")}</span>
      </div>
      <div id="settingsSeg" class="seg-control" role="tablist">
        <div id="settingsSegThumb" class="seg-thumb" aria-hidden="true"></div>
        <button class="seg-btn${state.settingsTab === "general" ? " is-active" : ""}" data-tab="general" role="tab">
          ${kubaiIcon("keyboard", 14)}<span>${t("常规与快捷键")}</span>
        </button>
        <button class="seg-btn${state.settingsTab === "appearance" ? " is-active" : ""}" data-tab="appearance" role="tab">
          ${kubaiIcon("sliders", 14)}<span>${t("外观与桌面")}</span>
        </button>
        <button class="seg-btn${state.settingsTab === "drives" ? " is-active" : ""}" data-tab="drives" role="tab">
          ${kubaiIcon("layers", 14)}<span>${t("磁盘索引")}</span>
        </button>
        <button class="seg-btn${state.settingsTab === "updates" ? " is-active" : ""}" data-tab="updates" role="tab">
          ${kubaiIcon("globe", 14)}<span>${t("语言与更新")}</span>
        </button>
      </div>
    `;
    document.getElementById("backAllBtn")?.addEventListener("click", () => selectView("all"));
    const seg = document.getElementById("settingsSeg")!;
    seg.querySelectorAll<HTMLButtonElement>(".seg-btn").forEach((btn) => {
      btn.addEventListener("click", () => {
        const tab = btn.dataset.tab as "general" | "appearance" | "drives" | "updates";
        if (state.settingsTab === tab) return;
        stopHotkeyRecording();
        state.settingsTab = tab;
        updateSegThumb(seg, "settingsSegThumb", `[data-tab="${tab}"]`);
        renderSettingsPanel();
      });
    });
    requestAnimationFrame(() =>
      updateSegThumb(seg, "settingsSegThumb", `[data-tab="${state.settingsTab}"]`)
    );
    return;
  }

  if (state.activeView === "all") {
    const hasDrives = state.drives.some((d) => d.enabled);
    if (!hasDrives && state.category === "disk") {
      state.category = "all";
    }
    const visibleCats = hasDrives
      ? [...CATEGORIES, { id: "disk", label: t("全盘") }]
      : [...CATEGORIES];
    const placeholder =
      state.category === "disk"
        ? t("搜索已开启磁盘（如 D: / C:）中的文件...")
        : t("搜索桌面应用、文件夹或拼音...");

    dom.stageHeader.innerHTML = `
      <div class="search-box">
        ${kubaiIcon("search", 16)}
        <input id="searchInput" class="search-input" type="text" placeholder="${placeholder}" value="${escapeAttr(state.query)}" autocomplete="off" spellcheck="false" />
        <button id="searchClear" class="search-clear${state.query ? " visible" : ""}" aria-label="${t("清除")}">${kubaiIcon("x", 12)}</button>
      </div>
      <div id="segControl" class="seg-control" role="tablist">
        <div id="segThumb" class="seg-thumb" aria-hidden="true"></div>
        ${visibleCats
          .map(
            (c) =>
              `<button class="seg-btn${state.category === c.id ? " is-active" : ""}" data-cat="${c.id}" role="tab">${c.label}</button>`
          )
          .join("")}
      </div>
    `;

    const segControl = document.getElementById("segControl")!;
    segControl.querySelectorAll<HTMLButtonElement>(".seg-btn").forEach((btn) => {
      btn.addEventListener("click", () => {
        const nextCat = btn.dataset.cat ?? "all";
        if (state.category === nextCat) return;
        state.category = nextCat;
        state.page = 0;
        state.selectedIdx = 0;
        const sInput = document.getElementById("searchInput") as HTMLInputElement | null;
        if (sInput) {
          sInput.placeholder =
            nextCat === "disk"
              ? t("搜索已开启磁盘（如 D: / C:）中的文件...")
              : t("搜索桌面应用、文件夹或拼音...");
        }
        updateSegThumb(segControl, "segThumb", `[data-cat="${nextCat}"]`);
        void runBackendSearch({ useFlip: nextCat !== "disk" });
      });
    });
    requestAnimationFrame(() =>
      updateSegThumb(segControl, "segThumb", `[data-cat="${state.category}"]`)
    );
  } else {
    const folder = state.snapshot.folders.find((f) => f.id === state.activeView);
    const title = folder ? folder.name : t("桌面目录");
    const color = folder ? folder.color : "#3B82F6";
    const count = folder ? folder.itemCount : 0;

    dom.stageHeader.innerHTML = `
      <div class="folder-bar">
        <button id="backAllBtn" class="back-pill">${kubaiIcon("arrowLeft", 14)}<span>${t("返回全部")}</span></button>
        <span class="folder-dot" style="background:${color};"></span>
        <span class="folder-title-text" title="${escapeAttr(title)}">${escapeHtml(title)}</span>
        <span class="folder-count-pill">${count} ${t("项")}</span>
        <button id="editFolderStyleBtn" class="folder-open-btn" title="${t("自定义贴纸 Emoji、简称与颜色")}">${t("贴纸样式")}</button>
        <button id="openFolderExplorerBtn" class="folder-open-btn" title="${t("在资源管理器中打开")}">${t("打开目录")}</button>
      </div>
      <div class="search-box" style="max-width:200px;">
        ${kubaiIcon("search", 16)}
        <input id="searchInput" class="search-input" type="text" placeholder="${t("筛查目录内文件...")}" value="${escapeAttr(state.query)}" autocomplete="off" spellcheck="false" />
        <button id="searchClear" class="search-clear${state.query ? " visible" : ""}" aria-label="${t("清除")}">${kubaiIcon("x", 12)}</button>
      </div>
    `;
    document.getElementById("backAllBtn")?.addEventListener("click", () => selectView("all"));
    document.getElementById("editFolderStyleBtn")?.addEventListener("click", () => {
      openFolderCustomizer(state.activeView);
    });
    document.getElementById("openFolderExplorerBtn")?.addEventListener("click", () => {
      showToast(`${t("正在打开")} · ${title}`);
      void deskApi.openFolderInExplorer(state.activeView);
    });
  }

  const input = document.getElementById("searchInput") as HTMLInputElement | null;
  const clearBtn = document.getElementById("searchClear") as HTMLButtonElement | null;
  if (input && clearBtn) {
    const triggerSearch = (immediate: boolean) => {
      state.query = input.value;
      state.page = 0;
      state.selectedIdx = 0;
      clearBtn.classList.toggle("visible", !!state.query);
      if (searchDebounceTimer !== null) {
        window.clearTimeout(searchDebounceTimer);
        searchDebounceTimer = null;
      }
      if (immediate || !state.query) {
        void runBackendSearch({ useFlip: false });
      } else {
        searchDebounceTimer = window.setTimeout(() => {
          searchDebounceTimer = null;
          void runBackendSearch({ useFlip: false });
        }, 36);
      }
    };

    input.addEventListener("compositionstart", () => {
      searchComposing = true;
    });
    input.addEventListener("compositionend", () => {
      searchComposing = false;
      triggerSearch(true);
    });
    input.addEventListener("input", () => {
      if (searchComposing) {
        clearBtn.classList.toggle("visible", !!input.value);
        return;
      }
      triggerSearch(false);
    });
    clearBtn.addEventListener("click", () => {
      searchComposing = false;
      input.value = "";
      input.focus();
      triggerSearch(true);
    });
  }
}

function updateSegThumb(container: HTMLElement, thumbId: string, activeSelector: string) {
  const thumb = container.querySelector<HTMLElement>(`#${thumbId}`);
  const activeBtn = container.querySelector<HTMLElement>(activeSelector);
  if (!thumb || !activeBtn) return;
  container.querySelectorAll(".seg-btn, .inline-seg-btn").forEach((b) => {
    b.classList.toggle("is-active", b === activeBtn);
  });
  thumb.style.width = `${activeBtn.offsetWidth}px`;
  thumb.style.transform = `translate3d(${activeBtn.offsetLeft}px, 0, 0)`;
}

// =========================================================================
// Backend Search + Spatial 5x4 Paged Grid + Real JS FLIP
// =========================================================================
function driveItemToSearchResult(d: DriveSearchItem): SearchResult {
  const shortDir = d.dir.length > 26 ? `${d.drive}:\\…\\${d.dir.split("\\").slice(-2).join("\\")}` : d.dir;
  return {
    id: d.id,
    name: d.name,
    rawName: d.name,
    path: d.path,
    kind: d.isDir ? "folder" : "file",
    ext: d.ext,
    category: "disk",
    tilt: 0,
    iconUrl: "",
    badgeColor: d.badgeColor,
    folderColor: d.isDir ? "#3B82F6" : undefined,
    folderDark: d.isDir ? "#2563EB" : undefined,
    folderStamp: d.isDir ? "doc" : undefined,
    pinned: false,
    launchCount: 0,
    lastLaunched: 0,
    modTime: 0,
    size: 0,
    isPublic: false,
    isNew: false,
    parentFolder: shortDir,
    parentColor: d.badgeColor,
    useNativeIcon: false,
    score: d.score,
    highlightFrom: d.highlightFrom,
    highlightTo: d.highlightTo,
  };
}

async function runBackendSearch(opts: { useFlip?: boolean; stagger?: boolean; slideDir?: -1 | 0 | 1 } = {}) {
  const seq = ++searchSeq;
  if (state.activeView === "all" && state.category === "disk") {
    const res = await deskApi.searchDrives(state.query, 100);
    if (seq !== searchSeq) return;
    state.diskTotal = res.total ?? 0;
    state.diskDurationMs = res.durationMs ?? 0;
    state.results = (res.items ?? []).map(driveItemToSearchResult);
    const pages = totalGridPages();
    if (state.page >= pages) state.page = Math.max(0, pages - 1);
    renderGrid({ ...opts, useFlip: false });
    renderFooter();
    return;
  }

  const res = await deskApi.search(state.activeView, state.category, state.query);
  if (seq !== searchSeq) return;
  state.results = res.items ?? [];
  const pages = totalGridPages();
  if (state.page >= pages) state.page = Math.max(0, pages - 1);
  renderGrid(opts);
  renderFooter();
}

function currentPageSize(): number {
  return state.inboxOpen && getNewInboxItems().length > 0
    ? PAGE_SIZE_INBOX
    : PAGE_SIZE_FULL;
}

function getNewInboxItems(): DesktopItem[] {
  const out: DesktopItem[] = [];
  for (const it of state.snapshot.items) {
    if (it.isNew) out.push(it);
  }
  for (const f of state.snapshot.folders) {
    if (f.isNew) {
      out.push({
        id: f.id,
        name: f.name,
        rawName: f.name,
        path: f.path,
        kind: "folder",
        ext: "DIR",
        category: "folder",
        tilt: 0,
        iconUrl: "",
        badgeColor: f.color,
        folderColor: f.color,
        folderDark: f.darkColor,
        folderStamp: f.stamp,
        itemCount: f.itemCount,
        pinned: f.pinned,
        launchCount: f.launchCount,
        lastLaunched: f.lastLaunched,
        modTime: f.modTime,
        size: 0,
        isPublic: false,
        isNew: true,
        useNativeIcon: false,
      });
    }
  }
  return out;
}

function renderInboxDrawer() {
  const newItems = getNewInboxItems();
  if (newItems.length === 0 || !state.inboxOpen || state.activeView === "__settings__") {
    state.inboxOpen = newItems.length > 0 && state.inboxOpen;
    dom.inboxDrawer.hidden = true;
    dom.stageBody.classList.remove("has-inbox");
    return;
  }

  if (state.inboxIdx >= newItems.length) {
    state.inboxIdx = newItems.length - 1;
  }
  const item = newItems[state.inboxIdx];
  dom.stageBody.classList.add("has-inbox");
  dom.inboxDrawer.hidden = false;

  const iconHtml =
    item.kind === "folder"
      ? makeFolderMagnet(
          item.folderColor || "#3B82F6",
          item.folderDark || "#2563EB",
          item.folderStamp || "star",
          28,
          item.folderBadge
        )
      : item.useNativeIcon || state.settings.iconStyle === "native"
      ? makeNativeMagnetIcon(item.iconUrl, state.settings.iconStyle, state.theme.resolved, 30)
      : makeFileMagnet(item.badgeColor || "#64748B", item.ext || "FILE", "#FFFFFF", 28);

  const catButtons =
    item.kind === "folder"
      ? `<button class="inbox-chip" id="inboxOpenFolderBtn">${t("查看目录")}</button>`
      : INBOX_CATEGORIES.map(
          (c) =>
            `<button class="inbox-chip${item.category === c.id ? " is-current" : ""}" data-inbox-cat="${c.id}">${c.label}</button>`
        ).join("");

  const navButtons =
    newItems.length > 1
      ? `
        <button class="inbox-icon-btn" id="inboxPrevBtn" title="${t("上一项")}" ${state.inboxIdx === 0 ? "disabled" : ""}>
          ${kubaiIcon("chevronLeft", 14)}
        </button>
        <button class="inbox-icon-btn" id="inboxNextBtn" title="${t("下一项")}" ${state.inboxIdx >= newItems.length - 1 ? "disabled" : ""}>
          ${kubaiIcon("chevronRight", 14)}
        </button>
      `
      : "";

  dom.inboxDrawer.innerHTML = `
    <div class="inbox-top-row">
      <div class="inbox-left">
        <div class="inbox-icon-slot">${iconHtml}</div>
        <span class="inbox-badge">${t("新增")} ${state.inboxIdx + 1}/${newItems.length}</span>
        <span class="inbox-name" title="${escapeAttr(item.name)}">${escapeHtml(item.name)}</span>
      </div>
      <div class="inbox-nav-actions">
        ${navButtons}
        <button class="inbox-icon-btn" id="inboxDoneBtn" title="${t("标记当前项为已阅")}">
          ${kubaiIcon("check", 14)}
        </button>
        ${
          newItems.length > 1
            ? `<button class="inbox-chip" id="inboxDoneAllBtn">${t("全部已阅")}</button>`
            : ""
        }
        <button class="inbox-icon-btn" id="inboxCloseBtn" title="${t("收起待整理条")}">
          ${kubaiIcon("x", 12)}
        </button>
      </div>
    </div>
    <div class="inbox-action-row">
      <div class="inbox-cat-group">
        <span class="inbox-row-label">${t("快速归类")}</span>
        ${catButtons}
      </div>
      <button class="inbox-chip${item.pinned ? " is-current" : ""}" id="inboxPinBtn" title="${t("置顶并完成整理")}">
        ${kubaiIcon("pin", 12)}<span>${t("置顶")}</span>
      </button>
    </div>
  `;

  dom.inboxDrawer.querySelectorAll<HTMLButtonElement>("[data-inbox-cat]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const cat = btn.dataset.inboxCat!;
      await deskApi.organizeNewItem(item.id, cat, item.pinned);
      showToast(`${t("已归类")} · ${item.name}`);
    });
  });

  dom.inboxDrawer.querySelector("#inboxOpenFolderBtn")?.addEventListener("click", async () => {
    await deskApi.dismissNewItems([item.id]);
    ensureFolderRailPage(item.id);
    selectView(item.id);
  });

  dom.inboxDrawer.querySelector("#inboxPinBtn")?.addEventListener("click", async () => {
    await deskApi.organizeNewItem(item.id, item.kind === "folder" ? "" : item.category, !item.pinned);
    showToast(`${t("已置顶并整理")} · ${item.name}`);
  });

  dom.inboxDrawer.querySelector("#inboxDoneBtn")?.addEventListener("click", async () => {
    await deskApi.dismissNewItems([item.id]);
    showToast(`${t("已阅")} · ${item.name}`);
  });

  dom.inboxDrawer.querySelector("#inboxDoneAllBtn")?.addEventListener("click", async () => {
    state.inboxOpen = false;
    await deskApi.dismissNewItems([]);
    showToast(t("已全部标记为已阅"));
  });

  dom.inboxDrawer.querySelector("#inboxPrevBtn")?.addEventListener("click", () => {
    if (state.inboxIdx > 0) {
      state.inboxIdx--;
      renderInboxDrawer();
    }
  });

  dom.inboxDrawer.querySelector("#inboxNextBtn")?.addEventListener("click", () => {
    if (state.inboxIdx < newItems.length - 1) {
      state.inboxIdx++;
      renderInboxDrawer();
    }
  });

  dom.inboxDrawer.querySelector("#inboxCloseBtn")?.addEventListener("click", () => {
    toggleInboxDrawer(false);
  });
}

function toggleInboxDrawer(force?: boolean) {
  const newItems = getNewInboxItems();
  const next = typeof force === "boolean" ? force : !state.inboxOpen;
  state.inboxOpen = newItems.length > 0 && next;
  state.page = 0;
  renderInboxDrawer();
  renderGrid({ useFlip: true });
  renderFooter();
}

function totalGridPages(): number {
  return Math.max(1, Math.ceil(state.results.length / currentPageSize()));
}

function renderItemIcon(item: DesktopItem, compact = false): string {
  const folderSize = compact ? 44 : 50;
  const bakedSize = compact ? 48 : 54;
  const fileSize = compact ? 42 : 48;
  if (item.kind === "folder") {
    return makeFolderMagnet(
      item.folderColor || item.badgeColor || "#3B82F6",
      item.folderDark || "#2563EB",
      item.folderStamp || "star",
      folderSize,
      item.folderBadge
    );
  }
  if (item.useNativeIcon || state.settings.iconStyle === "native") {
    if (item.iconUrl) {
      return makeNativeMagnetIcon(item.iconUrl, state.settings.iconStyle, state.theme.resolved, bakedSize);
    }
  }
  return makeFileMagnet(item.badgeColor || "#64748B", item.ext || "FILE", "#FFFFFF", fileSize);
}

function renderHighlightedName(item: SearchResult): string {
  const name = item.name;
  if (item.highlightFrom >= 0 && item.highlightTo > item.highlightFrom) {
    const chars = Array.from(name);
    const a = chars.slice(0, item.highlightFrom).join("");
    const b = chars.slice(item.highlightFrom, item.highlightTo).join("");
    const c = chars.slice(item.highlightTo).join("");
    return `${escapeHtml(a)}<mark>${escapeHtml(b)}</mark>${escapeHtml(c)}`;
  }
  return escapeHtml(name);
}

function updateGridSelectionClass() {
  const cards = dom.magnetGrid.querySelectorAll<HTMLElement>(".magnet-card");
  cards.forEach((card, idx) => {
    card.classList.toggle("is-selected", idx === state.selectedIdx && Boolean(state.query));
  });
}

function renderGrid({
  useFlip = false,
  stagger = false,
  slideDir = 0,
}: {
  useFlip?: boolean;
  stagger?: boolean;
  slideDir?: -1 | 0 | 1;
} = {}) {
  const grid = dom.magnetGrid;

  const pageSize = currentPageSize();
  const start = state.page * pageSize;
  const pageItems = state.results.slice(start, start + pageSize);
  if (state.selectedIdx >= pageItems.length) {
    state.selectedIdx = Math.max(0, pageItems.length - 1);
  }

  if (pageItems.length === 0) {
    renderedPageItems.clear();
    let hint: string;
    if (state.activeView === "all" && state.category === "disk") {
      if (!state.query) {
        const readySummary = state.drives
          .filter((d) => d.enabled)
          .map((d) =>
            d.state === "indexing"
              ? `${d.root} (${t("正在建立索引…")})`
              : `${d.root} (${formatCompactCount(d.fileCount)})`
          )
          .join(" · ");
        hint = `${readySummary ? readySummary + " — " : ""}${t("输入文件名或“目录 文件名”多关键词极速检索")}`;
      } else {
        hint = t("未找到匹配的磁盘文件，试试缩短关键词或确认盘符已完成索引");
      }
    } else {
      hint = state.query
        ? t("没有找到匹配的桌面磁贴，试试输入拼音首字母（如 wx / fs / bgw / vsc）")
        : t("当前分类下暂无桌面项目");
    }
    grid.innerHTML = `<div class="empty-state">${kubaiIcon("sparkles", 24)}<span>${escapeHtml(hint)}</span></div>`;
    return;
  }

  // Snapshot existing card nodes and rects so surviving cards keep their decoded <img> with zero flicker!
  const existingCards = new Map<string, HTMLElement>();
  const firstRects = new Map<string, DOMRect>();
  grid.querySelectorAll<HTMLElement>(".magnet-card").forEach((el) => {
    const id = el.dataset.id;
    if (!id) return;
    existingCards.set(id, el);
    if (useFlip && slideDir === 0) {
      firstRects.set(id, el.getBoundingClientRect());
    }
  });

  const iconRenderKey = `${state.settings.iconStyle}:${state.theme.resolved}`;
  renderedPageItems.clear();

  const frag = document.createDocumentFragment();
  pageItems.forEach((item, idx) => {
    renderedPageItems.set(item.id, item);
    const hasSubtag = state.activeView === "all" && Boolean(item.parentFolder);
    const isSelected = idx === state.selectedIdx && Boolean(state.query);
    const cardKey = `${iconRenderKey}:${hasSubtag ? "1" : "0"}:${item.modTime}:${item.pinned ? "1" : "0"}:${item.isNew ? "1" : "0"}:${item.folderColor || ""}:${item.folderBadge || ""}`;

    let card = existingCards.get(item.id);
    if (card && card.dataset.renderKey === cardKey && !stagger) {
      // Reuse existing DOM node & already-decoded <img> (zero reload, zero opacity blink!)
      card.className = `magnet-card${hasSubtag ? " has-subtag" : ""}${isSelected ? " is-selected" : ""}`;
      const nameEl = card.querySelector<HTMLElement>(".magnet-name");
      if (nameEl) {
        nameEl.innerHTML = renderHighlightedName(item);
      }
      frag.appendChild(card);
      return;
    }

    card = document.createElement("button");
    card.className = `magnet-card${hasSubtag ? " has-subtag" : ""}${isSelected ? " is-selected" : ""}`;
    card.dataset.id = item.id;
    card.dataset.renderKey = cardKey;
    card.style.setProperty("--tilt", `${item.tilt}deg`);
    if (stagger) {
      card.classList.add("is-entering");
      card.style.setProperty("--delay", `${Math.min(idx * 14, 210)}ms`);
    }

    const badgeDot = item.pinned
      ? `<span class="magnet-badge-dot is-pin" title="${t("已置顶")}"></span>`
      : item.isNew
      ? `<span class="magnet-badge-dot is-new" title="${t("新增桌面项")}"></span>`
      : "";

    const parentTag = hasSubtag
      ? `<span class="magnet-subtag" title="${escapeAttr(item.parentFolder!)}"><span class="magnet-subtag-dot" style="background:${escapeAttr(item.parentColor || "#64748B")};"></span>${escapeHtml(item.parentFolder!)}</span>`
      : "";

    card.innerHTML = `
      <div class="magnet-visual">
        ${renderItemIcon(item, hasSubtag)}
        ${badgeDot}
      </div>
      <div class="magnet-caption">
        <div class="magnet-name" title="${escapeAttr(item.name)}">${renderHighlightedName(item)}</div>
        ${parentTag}
      </div>
    `;

    frag.appendChild(card);
  });

  grid.replaceChildren(frag);

  if (slideDir !== 0) {
    grid.animate(
      [
        { opacity: 0.2, transform: `translate3d(${slideDir * 36}px, 0, 0)` },
        { opacity: 1, transform: "translate3d(0, 0, 0)" },
      ],
      { duration: 300, easing: "cubic-bezier(0.22, 1.1, 0.36, 1)" }
    );
    return;
  }

  if (useFlip) {
    grid.querySelectorAll<HTMLElement>(".magnet-card").forEach((el) => {
      const prev = el.dataset.id ? firstRects.get(el.dataset.id) : undefined;
      if (prev) {
        const next = el.getBoundingClientRect();
        const dx = prev.left - next.left;
        const dy = prev.top - next.top;
        if (Math.abs(dx) > 0.5 || Math.abs(dy) > 0.5) {
          el.animate(
            [
              { transform: `translate3d(${dx}px, ${dy}px, 0)` },
              { transform: "translate3d(0, 0, 0)" },
            ],
            { duration: 300, easing: "cubic-bezier(0.22, 1.1, 0.36, 1)" }
          );
        }
      } else {
        el.animate(
          [
            { opacity: 0, transform: "scale(0.88) translateY(6px)" },
            { opacity: 1, transform: "scale(1) translateY(0)" },
          ],
          { duration: 220, easing: "cubic-bezier(0.22, 1.1, 0.36, 1)" }
        );
      }
    });
  }
}

function activateItem(item: SearchResult) {
  if (item.id.startsWith("disk:")) {
    showToast(`${t("正在打开")} · ${item.name}`);
    void deskApi.openPath(item.path);
    return;
  }
  if (item.kind === "folder") {
    // If clicking a top-level folder magnet inside grid, enter its folder view & bubble frecency!
    const topFolder = state.snapshot.folders.find((f) => f.id === item.id);
    if (topFolder) {
      ensureFolderRailPage(topFolder.id);
      selectView(topFolder.id);
      void deskApi.visitFolder(topFolder.id);
      return;
    }
  }
  showToast(`${t("正在打开")} · ${item.name}`);
  void deskApi.launchItem(item.id);
}

function ensureFolderRailPage(folderId: string) {
  const idx = state.snapshot.folders.findIndex((f) => f.id === folderId);
  if (idx >= 0) {
    const targetPage = Math.floor(idx / RAIL_FOLDERS_PER_PAGE);
    if (targetPage !== state.railPage) {
      state.railPage = targetPage;
      renderRail(0);
    }
  }
}

function renderFooter() {
  const pages = totalGridPages();
  const isGlobal = state.settings.hotkeyScope === "global";
  const scopeTag = !isGlobal ? t("仅桌面") : t("全局");
  const gameHint =
    isGlobal && state.settings.disableInGames
      ? `<span class="kbd-chip-extra">· ${t("免游戏")}</span>`
      : "";
  const kbdTitle =
    isGlobal && state.settings.disableInGames
      ? t("全局模式下检测到游戏或全屏窗口时自动放行按键，避免误触弹出")
      : `${state.settings.hotkey} · ${scopeTag}`;
  const newCount = getNewInboxItems().length;
  const hiddenIcons = state.settings.hideDesktopIcons;

  const inboxPillHtml =
    newCount > 0
      ? `<button id="inboxTogglePill" class="inbox-pill${state.inboxOpen ? " is-open" : ""}" title="${t("查看待整理的桌面新增项")}">
          <span class="inbox-pulse-dot" aria-hidden="true"></span>
          <span>${t("新增")} ${newCount}</span>
        </button>`
      : "";

  const hideIconsBtnHtml = `
    <button id="quickHideIconsBtn" class="quick-tool-pill${hiddenIcons ? " is-active" : ""}" title="${
    hiddenIcons ? t("点击一键恢复系统桌面图标") : t("点击一键隐藏系统桌面图标（卸载/退出自动原样还原）")
  }">
      ${kubaiIcon(hiddenIcons ? "eyeOff" : "eye", 12)}
      <span>${hiddenIcons ? t("桌面已纯净") : t("隐藏桌面图标")}</span>
    </button>
  `;

  const totalText =
    state.activeView === "all" && state.category === "disk" && state.query
      ? `${t("共")} ${state.diskTotal} ${t("项")} · ${state.diskDurationMs.toFixed(1)}ms`
      : `${t("共")} ${state.results.length} ${t("项")}`;

  const leftHint = `
    <div class="footer-left">
      <span class="kbd-chip" title="${escapeAttr(kbdTitle)}">${escapeHtml(state.settings.hotkey)} · ${scopeTag}${gameHint}</span>
      ${hideIconsBtnHtml}
      ${inboxPillHtml}
      <span class="footer-hint footer-total">${totalText}</span>
    </div>
  `;

  if (pages <= 1) {
    dom.stageFooter.innerHTML = `${leftHint}<span class="footer-hint"><span class="kbd-chip">Tab</span> ${t("磁轨")} <span class="kbd-chip">Esc</span> ${t("收起")}</span>`;
  } else {
    // Build windowed page dots (at most 7 dots to stay clean & compact)
    const maxDots = 7;
    let startDot = Math.max(0, state.page - Math.floor(maxDots / 2));
    let endDot = Math.min(pages, startDot + maxDots);
    if (endDot - startDot < maxDots) {
      startDot = Math.max(0, endDot - maxDots);
    }

    let dotsHtml = "";
    for (let p = startDot; p < endDot; p++) {
      dotsHtml += `<button class="pager-dot${p === state.page ? " is-active" : ""}" data-page="${p}" aria-label="${t("第")} ${p + 1} ${t("页")}"></button>`;
    }

    dom.stageFooter.innerHTML = `
      ${leftHint}
      <div class="pager-capsule" aria-label="${t("分页切换")}">
        <button class="pager-nav-btn" id="gridPrevBtn" title="${t("上一页")} (← / ${t("滚轮上")})" ${state.page === 0 ? "disabled" : ""}>
          ${kubaiIcon("chevronLeft", 14)}
        </button>
        <div class="pager-dots">${dotsHtml}</div>
        <span class="pager-counter">${state.page + 1} / ${pages}</span>
        <button class="pager-nav-btn" id="gridNextBtn" title="${t("下一页")} (→ / ${t("滚轮下")})" ${state.page >= pages - 1 ? "disabled" : ""}>
          ${kubaiIcon("chevronRight", 14)}
        </button>
      </div>
    `;

    dom.stageFooter.querySelector("#gridPrevBtn")?.addEventListener("click", () => goGridPage(state.page - 1));
    dom.stageFooter.querySelector("#gridNextBtn")?.addEventListener("click", () => goGridPage(state.page + 1));
    dom.stageFooter.querySelectorAll<HTMLButtonElement>(".pager-dot").forEach((dot) => {
      dot.addEventListener("click", () => {
        const target = Number(dot.dataset.page);
        if (!Number.isNaN(target)) goGridPage(target);
      });
    });
  }

  dom.stageFooter.querySelector("#inboxTogglePill")?.addEventListener("click", () => {
    toggleInboxDrawer();
  });

  dom.stageFooter.querySelector("#quickHideIconsBtn")?.addEventListener("click", () => {
    const next = !state.settings.hideDesktopIcons;
    void commitSettings(
      { ...state.settings, hideDesktopIcons: next },
      next ? t("已隐藏系统桌面图标（图标位置原样保留）") : t("已按原位置还原系统桌面图标")
    );
  });
}

function goGridPage(targetPage: number) {
  const pages = totalGridPages();
  const clamped = Math.max(0, Math.min(pages - 1, targetPage));
  if (clamped === state.page) return;
  const dir: -1 | 1 = clamped > state.page ? 1 : -1;
  state.page = clamped;
  state.selectedIdx = 0;
  renderGrid({ slideDir: dir });
  renderFooter();
}

// =========================================================================
// Zero-Scroll Settings Panel
// =========================================================================
function formatCompactCount(n: number): string {
  if (n >= 10000) {
    return `${(n / 10000).toFixed(1)}万`;
  }
  return String(n);
}

function renderDriveSettingsPanel() {
  const s = state.settings;
  const drives = state.drives;
  const multi = drives.length > 2;

  const driveCards = drives
    .map((d) => {
      const cap =
        d.totalBytes > 0
          ? `${formatBytes(d.usedBytes)} / ${formatBytes(d.totalBytes)}`
          : d.fsType || "";
      const volName = d.label ? `${d.label} (${d.root})` : `${t("本地磁盘")} (${d.root})`;
      let dotCls = "";
      let statusTxt = `${t("未开启索引")} · ${t("0 MB 占用")}`;
      if (d.enabled) {
        if (d.state === "indexing") {
          dotCls = " is-indexing";
          statusTxt =
            d.fileCount > 0
              ? `${t("正在建立索引…")} ${t("已扫描")} ${formatCompactCount(d.fileCount)}`
              : t("正在建立索引…");
        } else if (d.state === "ready") {
          dotCls = " is-ready";
          statusTxt = `${t("已索引")} ${formatCompactCount(d.fileCount)} · ${formatBytes(d.indexBytes)} · ${t("实时监听中")}`;
        } else if (d.state === "error") {
          dotCls = " is-error";
          statusTxt = d.error || "Error";
        }
      }

      const rebuildBtn =
        d.enabled && d.state !== "indexing"
          ? `<button class="preset-pill" data-drive-rebuild="${d.letter}">${t("重建")}</button>`
          : "";

      return `
        <div class="drive-card${d.enabled ? " is-enabled" : ""}">
          <div class="drive-badge">${escapeHtml(d.letter)}:</div>
          <div class="drive-meta">
            <div class="drive-title-row">
              <span class="drive-name" title="${escapeAttr(volName)}">${escapeHtml(volName)}</span>
              <span class="drive-cap">${escapeHtml(cap)}</span>
            </div>
            <div class="drive-status-line" title="${escapeAttr(statusTxt)}">
              <span class="drive-status-dot${dotCls}"></span>
              <span>${escapeHtml(statusTxt)}</span>
            </div>
          </div>
          <div class="drive-controls">
            ${rebuildBtn}
            <button class="switch-btn${d.enabled ? " is-on" : ""}" data-drive-toggle="${d.letter}" role="switch" aria-checked="${d.enabled}">
              <span class="switch-knob"></span>
            </button>
          </div>
        </div>
      `;
    })
    .join("");

  dom.settingsStage.innerHTML = `
    <div class="settings-grid">
      <div class="setting-card is-stacked">
        <div class="setting-card-row">
          <div class="setting-info">
            <div class="setting-icon-badge">${kubaiIcon("layers", 18)}</div>
            <div class="setting-text">
              <div class="setting-title">${t("过滤开发缓存与系统冗余目录")}</div>
              <div class="setting-desc">${t("默认跳过 node_modules、.git、WinSxS 与临时缓存目录，大幅降低体积与内存")}</div>
            </div>
          </div>
          <button id="skipNoiseSwitch" class="switch-btn${s.indexSkipNoise ? " is-on" : ""}" role="switch" aria-checked="${s.indexSkipNoise}">
            <span class="switch-knob"></span>
          </button>
        </div>
        <div class="setting-sub-row">
          <div class="setting-sub-text">
            <div class="setting-sub-title">${t("闲置自动休眠释放内存")}</div>
            <div class="setting-sub-desc">${t("隐藏超过 45 秒自动释放界面视图内存（降至约 15MB），下次按快捷键自动拉起")}</div>
          </div>
          <button id="idleSuspendSwitch" class="switch-btn${s.idleSuspend ? " is-on" : ""}" role="switch" aria-checked="${s.idleSuspend}">
            <span class="switch-knob"></span>
          </button>
        </div>
      </div>

      <div class="drive-list${multi ? " is-multi" : ""}">
        ${driveCards}
      </div>
    </div>

    <div class="settings-footer">
      <span class="settings-version">${t("默认全部关闭；采用磁盘 mmap 映射，不搜索时几乎不占物理内存")}</span>
    </div>
  `;

  document.getElementById("skipNoiseSwitch")?.addEventListener("click", () => {
    const next = !state.settings.indexSkipNoise;
    void commitSettings({ ...state.settings, indexSkipNoise: next });
  });

  document.getElementById("idleSuspendSwitch")?.addEventListener("click", () => {
    const next = !state.settings.idleSuspend;
    void commitSettings(
      { ...state.settings, idleSuspend: next },
      next ? t("已开启闲置自动休眠释放内存") : t("已关闭闲置自动休眠")
    );
  });

  dom.settingsStage.querySelectorAll<HTMLButtonElement>("[data-drive-toggle]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const letter = btn.dataset.driveToggle!;
      const cur = state.drives.find((d) => d.letter === letter);
      const nextEnabled = !cur?.enabled;
      const updated = await deskApi.setDriveEnabled(letter, nextEnabled);
      state.drives = updated;
      renderDriveSettingsPanel();
      showToast(
        nextEnabled
          ? `${t("已开启盘符索引")} · ${letter}:\\`
          : `${t("已关闭并清理该盘索引")} · ${letter}:\\`
      );
    });
  });

  dom.settingsStage.querySelectorAll<HTMLButtonElement>("[data-drive-rebuild]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const letter = btn.dataset.driveRebuild!;
      await deskApi.rebuildDriveIndex(letter);
      showToast(`${t("正在重建索引")} · ${letter}:\\`);
    });
  });
}

function renderSettingsPanel() {
  const s = state.settings;

  if (state.settingsTab === "updates") {
    renderUpdates(dom.settingsStage, s, state.appVersion, commitSettings, showToast);
    return;
  }
  if (state.settingsTab === "drives") {
    renderDriveSettingsPanel();
    return;
  }
  if (state.settingsTab === "general") {
    dom.settingsStage.innerHTML = `
      <div class="settings-grid">
        <div class="setting-card is-stacked">
          <div class="setting-card-row">
            <div class="setting-info">
              <div class="setting-icon-badge">${kubaiIcon("keyboard", 18)}</div>
              <div class="setting-text">
                <div class="setting-title">${t("呼出与收起快捷键")}</div>
                <div class="setting-desc">${t("同一快捷键循环打开 / 关闭顶浮岛，点击右侧按钮直接录入")}</div>
                ${state.hotkeyError ? `<div class="setting-error">${escapeHtml(state.hotkeyError)}</div>` : ""}
              </div>
            </div>
            <div class="hotkey-recorder-wrap">
              <button id="hotkeyRecBtn" class="hotkey-recorder${state.recordingHotkey ? " is-recording" : ""}">
                ${state.recordingHotkey ? `<span class="rec-dot"></span><span>${t("请按下快捷键…")}</span>` : escapeHtml(s.hotkey)}
              </button>
            </div>
          </div>
          <div class="preset-row">
            <span class="preset-label">${t("常用推荐")}</span>
            ${HOTKEY_PRESETS.map(
              (p) => `<button class="preset-pill${s.hotkey === p ? " is-active" : ""}" data-preset="${p}">${p}</button>`
            ).join("")}
          </div>
        </div>

        <div class="setting-card is-stacked">
          <div class="setting-card-row">
            <div class="setting-info">
              <div class="setting-icon-badge">${kubaiIcon(s.hotkeyScope === "desktop_only" ? "laptop" : "globe", 18)}</div>
              <div class="setting-text">
                <div class="setting-title">${t("快捷键触发范围")}</div>
                <div class="setting-desc">${
                  s.hotkeyScope === "desktop_only"
                    ? t("仅在 Windows 桌面时呼出，在其他软件内按键自动放行不冲突")
                    : t("在任意软件与全屏界面上方均可随时呼出顶浮岛")
                }</div>
              </div>
            </div>
            <div id="scopeSeg" class="inline-seg">
              <div id="scopeSegThumb" class="inline-seg-thumb"></div>
              <button class="inline-seg-btn${s.hotkeyScope === "desktop_only" ? " is-active" : ""}" data-scope="desktop_only">
                ${kubaiIcon("laptop", 14)}<span>${t("仅桌面")}</span>
              </button>
              <button class="inline-seg-btn${s.hotkeyScope === "global" ? " is-active" : ""}" data-scope="global">
                ${kubaiIcon("globe", 14)}<span>${t("全局界面")}</span>
              </button>
            </div>
          </div>
          <div class="setting-sub-row${s.hotkeyScope === "desktop_only" ? " is-dimmed" : ""}">
            <div class="setting-sub-text">
              <div class="setting-sub-title">${t("游戏中屏蔽快捷键")}</div>
              <div class="setting-sub-desc">${
                s.hotkeyScope === "global"
                  ? t("全局模式下检测到游戏或全屏窗口时自动放行按键，避免误触弹出")
                  : t("仅在「全局界面」模式下生效，检测到游戏或全屏窗口时自动放行按键")
              }</div>
            </div>
            <button id="disableInGamesSwitch" class="switch-btn${s.disableInGames ? " is-on" : ""}" role="switch" aria-checked="${s.disableInGames}">
              <span class="switch-knob"></span>
            </button>
          </div>
        </div>

        <div class="setting-card">
          <div class="setting-info">
            <div class="setting-icon-badge">${kubaiIcon("power", 18)}</div>
            <div class="setting-text">
              <div class="setting-title">${t("开机自启动")}</div>
              <div class="setting-desc">${t("登录 Windows 后静默驻留托盘，按下快捷键即刻响应")}</div>
            </div>
          </div>
          <button id="autoStartSwitch" class="switch-btn${s.autoStart ? " is-on" : ""}" role="switch" aria-checked="${s.autoStart}">
            <span class="switch-knob"></span>
          </button>
        </div>

        <div class="setting-card">
          <div class="setting-info">
            <div class="setting-icon-badge">${kubaiIcon("sparkles", 18)}</div>
            <div class="setting-text">
              <div class="setting-title">${t("自动收起策略")}</div>
              <div class="setting-desc">${t("打开应用后或点击外部区域时自动隐藏顶浮岛，保持桌面清爽")}</div>
            </div>
          </div>
          <div class="hotkey-recorder-wrap">
            <button id="closeOnLaunchSwitch" class="preset-pill${s.closeOnLaunch ? " is-active" : ""}" title="${t("打开应用后自动收起")}">${t("启动后收起")}</button>
            <button id="closeOnBlurSwitch" class="preset-pill${s.closeOnBlur ? " is-active" : ""}" title="${t("点击外部区域自动收起")}">${t("失焦后收起")}</button>
          </div>
        </div>
      </div>

      <div class="settings-footer">
        <span class="settings-version">DeskMagnet v${escapeHtml(state.appVersion)} · ${t("仅只读索引桌面，绝不移动原始文件")}</span>
        <div class="settings-actions">
          <button id="quitAppBtn" class="action-pill is-danger">${kubaiIcon("power", 14)}<span>${t("退出程序")}</span></button>
        </div>
      </div>
    `;

    bindGeneralSettingsEvents();
  } else {
    dom.settingsStage.innerHTML = `
      <div class="settings-grid">
        <div class="setting-card">
          <div class="setting-info">
            <div class="setting-icon-badge">${kubaiIcon(
              s.theme === "dark" ? "moon" : s.theme === "light" ? "sun" : "monitor",
              18
            )}</div>
            <div class="setting-text">
              <div class="setting-title">${t("外观主题")}</div>
              <div class="setting-desc">${t("纯哑光中性色调，支持浅色、深色或自动跟随 Windows 系统")}</div>
            </div>
          </div>
          <div id="themeSeg" class="inline-seg">
            <div id="themeSegThumb" class="inline-seg-thumb"></div>
            <button class="inline-seg-btn theme-chip${s.theme === "light" ? " is-active" : ""}" data-theme-mode="light">
              ${kubaiIcon("sun", 14)}<span>${t("浅色")}</span>
            </button>
            <button class="inline-seg-btn theme-chip${s.theme === "dark" ? " is-active" : ""}" data-theme-mode="dark">
              ${kubaiIcon("moon", 14)}<span>${t("深色")}</span>
            </button>
            <button class="inline-seg-btn theme-chip${s.theme === "system" ? " is-active" : ""}" data-theme-mode="system">
              ${kubaiIcon("monitor", 14)}<span>${t("跟随系统")}</span>
            </button>
          </div>
        </div>

        <div class="setting-card">
          <div class="setting-info">
            <div class="setting-icon-badge">${kubaiIcon("layers", 18)}</div>
            <div class="setting-text">
              <div class="setting-title">${t("快捷方式图标风格")}</div>
              <div class="setting-desc">${t("实时提取 Windows 原生高清图标，支持套用 3D 白色模切冰箱贴质感")}</div>
            </div>
          </div>
          <div id="iconStyleSeg" class="inline-seg">
            <div id="iconStyleSegThumb" class="inline-seg-thumb"></div>
            <button class="inline-seg-btn${s.iconStyle === "magnet" ? " is-active" : ""}" data-icon-style="magnet">
              <span>${t("冰箱贴模切")}</span>
            </button>
            <button class="inline-seg-btn${s.iconStyle === "native" ? " is-active" : ""}" data-icon-style="native">
              <span>${t("原生直出")}</span>
            </button>
          </div>
        </div>

        <div class="setting-card">
          <div class="setting-info">
            <div class="setting-icon-badge">${kubaiIcon(s.hideDesktopIcons ? "eyeOff" : "eye", 18)}</div>
            <div class="setting-text">
              <div class="setting-title">${t("隐藏系统原生桌面图标")}</div>
              <div class="setting-desc">${t("保持壁纸绝对纯净；退出或卸载本软件时自动原样还原所有桌面图标")}</div>
            </div>
          </div>
          <button id="hideIconsSwitch" class="switch-btn${s.hideDesktopIcons ? " is-on" : ""}" role="switch" aria-checked="${s.hideDesktopIcons}">
            <span class="switch-knob"></span>
          </button>
        </div>

        <div class="setting-card">
          <div class="setting-info">
            <div class="setting-icon-badge">${kubaiIcon("layoutGrid", 18)}</div>
            <div class="setting-text">
              <div class="setting-title">${t("包含公共桌面快捷方式")}</div>
              <div class="setting-desc">${t("同时显示所有用户共享桌面（Public Desktop）上的应用图标")}</div>
            </div>
          </div>
          <button id="publicDesktopSwitch" class="switch-btn${s.includePublicDesktop ? " is-on" : ""}" role="switch" aria-checked="${s.includePublicDesktop}">
            <span class="switch-knob"></span>
          </button>
        </div>
      </div>

      <div class="settings-footer">
        <span class="settings-version">${t("桌面目录：")}${escapeHtml(state.snapshot.desktopPath || "Desktop")}</span>
        <div class="settings-actions">
          <button id="refreshDesktopBtn" class="action-pill">${kubaiIcon("sparkles", 14)}<span>${t("立即刷新桌面")}</span></button>
        </div>
      </div>
    `;

    bindAppearanceSettingsEvents();
  }
}

function bindGeneralSettingsEvents() {
  const recBtn = document.getElementById("hotkeyRecBtn");
  recBtn?.addEventListener("click", () => {
    if (state.recordingHotkey) {
      stopHotkeyRecording();
    } else {
      startHotkeyRecording();
    }
  });

  dom.settingsStage.querySelectorAll<HTMLButtonElement>(".preset-pill").forEach((btn) => {
    btn.addEventListener("click", () => {
      const preset = btn.dataset.preset;
      if (!preset) return;
      stopHotkeyRecording();
      void commitSettings({ ...state.settings, hotkey: preset }, `${t("快捷键已设为")} ${preset}`);
    });
  });

  const scopeSeg = document.getElementById("scopeSeg")!;
  requestAnimationFrame(() =>
    updateSegThumb(scopeSeg, "scopeSegThumb", `[data-scope="${state.settings.hotkeyScope}"]`)
  );
  scopeSeg.querySelectorAll<HTMLButtonElement>(".inline-seg-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      const nextScope = btn.dataset.scope as HotkeyScope;
      if (state.settings.hotkeyScope === nextScope) return;
      updateSegThumb(scopeSeg, "scopeSegThumb", `[data-scope="${nextScope}"]`);
      void commitSettings(
        { ...state.settings, hotkeyScope: nextScope },
        nextScope === "desktop_only" ? t("已切换为仅桌面呼出") : t("已切换为全局任意界面呼出")
      );
    });
  });

  document.getElementById("disableInGamesSwitch")?.addEventListener("click", () => {
    const next = !state.settings.disableInGames;
    void commitSettings(
      { ...state.settings, disableInGames: next },
      next ? t("已开启游戏防误触（游戏中按快捷键不弹出）") : t("已关闭游戏防误触")
    );
  });

  document.getElementById("autoStartSwitch")?.addEventListener("click", () => {
    const next = !state.settings.autoStart;
    void commitSettings(
      { ...state.settings, autoStart: next },
      next ? t("已开启开机自启动") : t("已关闭开机自启动")
    );
  });

  document.getElementById("closeOnLaunchSwitch")?.addEventListener("click", () => {
    const next = !state.settings.closeOnLaunch;
    void commitSettings({ ...state.settings, closeOnLaunch: next });
  });

  document.getElementById("closeOnBlurSwitch")?.addEventListener("click", () => {
    const next = !state.settings.closeOnBlur;
    void commitSettings({ ...state.settings, closeOnBlur: next });
  });

  document.getElementById("quitAppBtn")?.addEventListener("click", () => {
    void deskApi.quit();
  });
}

function bindAppearanceSettingsEvents() {
  const themeSeg = document.getElementById("themeSeg")!;
  requestAnimationFrame(() =>
    updateSegThumb(themeSeg, "themeSegThumb", `[data-theme-mode="${state.settings.theme}"]`)
  );
  themeSeg.querySelectorAll<HTMLButtonElement>(".inline-seg-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      const mode = btn.dataset.themeMode as ThemeMode;
      if (state.settings.theme === mode) return;
      updateSegThumb(themeSeg, "themeSegThumb", `[data-theme-mode="${mode}"]`);
      void commitSettings({ ...state.settings, theme: mode });
    });
  });

  const iconSeg = document.getElementById("iconStyleSeg")!;
  requestAnimationFrame(() =>
    updateSegThumb(iconSeg, "iconStyleSegThumb", `[data-icon-style="${state.settings.iconStyle}"]`)
  );
  iconSeg.querySelectorAll<HTMLButtonElement>(".inline-seg-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      const style = btn.dataset.iconStyle as IconStyle;
      if (state.settings.iconStyle === style) return;
      updateSegThumb(iconSeg, "iconStyleSegThumb", `[data-icon-style="${style}"]`);
      void commitSettings(
        { ...state.settings, iconStyle: style },
        style === "magnet" ? t("图标样式 · 冰箱贴模切") : t("图标样式 · 原生直出")
      );
    });
  });

  document.getElementById("hideIconsSwitch")?.addEventListener("click", () => {
    const next = !state.settings.hideDesktopIcons;
    void commitSettings(
      { ...state.settings, hideDesktopIcons: next },
      next ? t("已隐藏系统原生桌面图标（退出自动还原）") : t("已恢复显示系统原生桌面图标")
    );
  });

  document.getElementById("publicDesktopSwitch")?.addEventListener("click", () => {
    const next = !state.settings.includePublicDesktop;
    void commitSettings({ ...state.settings, includePublicDesktop: next });
  });

  document.getElementById("refreshDesktopBtn")?.addEventListener("click", async () => {
    const snap = await deskApi.refresh();
    state.snapshot = snap;
    renderRail();
    showToast(`${t("桌面已刷新 · 共")} ${snap.totalCount} ${t("项")}`);
  });
}

function startHotkeyRecording() {
  state.recordingHotkey = true;
  state.hotkeyError = "";
  void deskApi.setHotkeyRecording(true);
  renderSettingsPanel();
}

function stopHotkeyRecording() {
  if (!state.recordingHotkey) return;
  state.recordingHotkey = false;
  void deskApi.setHotkeyRecording(false);
  if (state.activeView === "__settings__") {
    renderSettingsPanel();
  }
}

async function commitSettings(next: Settings, toastMsg?: string) {
  try {
    const res = await deskApi.updateSettings(next);
    if (state.settings.language !== res.settings.language) {
      changeLanguage(res.settings.language);
      renderRail();
      renderStageHeader();
    }
    state.settings = res.settings;
    state.hotkeyError = res.hotkeyError || "";
    applyTheme(res.theme);
    if (state.activeView === "__settings__") {
      renderSettingsPanel();
    } else {
      renderGrid();
      renderFooter();
    }
    if (toastMsg) showToast(toastMsg);
  } catch (err) {
    state.hotkeyError = err instanceof Error ? err.message : String(err);
    if (state.activeView === "__settings__") {
      renderSettingsPanel();
    }
    showToast(state.hotkeyError);
  }
}

function formatKeyEventToAccel(e: KeyboardEvent): string | null {
  const ignored = new Set(["Control", "Alt", "Shift", "Meta"]);
  if (ignored.has(e.key)) return null;

  const parts: string[] = [];
  if (e.ctrlKey) parts.push("Ctrl");
  if (e.altKey) parts.push("Alt");
  if (e.shiftKey) parts.push("Shift");
  if (e.metaKey) parts.push("Win");

  let main = "";
  if (e.code === "Space") main = "Space";
  else if (e.code === "Backquote") main = "`";
  else if (e.code === "Tab") main = "Tab";
  else if (/^Key([A-Z])$/.test(e.code)) main = e.code.slice(3);
  else if (/^Digit([0-9])$/.test(e.code)) main = e.code.slice(5);
  else if (/^F([1-9]|1[0-2])$/.test(e.code)) main = e.code;
  else if (["Minus", "Equal", "BracketLeft", "BracketRight", "Semicolon", "Quote", "Comma", "Period", "Slash", "Backslash"].includes(e.code)) {
    main = e.code;
  } else {
    return null;
  }

  parts.push(main);
  return parts.join("+");
}

// =========================================================================
// View Switching & Visibility Transitions
// =========================================================================
function selectView(viewId: string) {
  if (state.activeView === viewId) return;
  stopHotkeyRecording();
  closeContextMenu();
  closeFolderCustomizer();
  state.activeView = viewId;
  state.query = "";
  state.page = 0;
  state.selectedIdx = 0;

  const isSettings = viewId === "__settings__";
  dom.stageBody.hidden = isSettings;
  dom.settingsStage.hidden = !isSettings;

  updateRailActivePill();
  renderStageHeader();

  if (isSettings) {
    renderSettingsPanel();
  } else {
    renderInboxDrawer();
    void runBackendSearch({ stagger: true });
  }
}

function setPanelVisible(open: boolean) {
  state.isOpen = open;
  document.body.classList.toggle("is-open", open);
  hideTooltip();

  if (!open) {
    stopHotkeyRecording();
    closeContextMenu();
    closeFolderCustomizer();
    return;
  }

  if (state.activeView !== "__settings__") {
    void runBackendSearch({ stagger: true });
    requestAnimationFrame(() => {
      const input = document.getElementById("searchInput") as HTMLInputElement | null;
      input?.focus({ preventScroll: true });
    });
  }
  requestAnimationFrame(() => {
    updateRailActivePill();
    const seg = document.getElementById("segControl");
    if (seg) updateSegThumb(seg, "segThumb", `[data-cat="${state.category}"]`);
    const sSeg = document.getElementById("settingsSeg");
    if (sSeg) updateSegThumb(sSeg, "settingsSegThumb", `[data-tab="${state.settingsTab}"]`);
  });
}

// =========================================================================
// Input, Wheel Pagination & Keyboard Navigation
// =========================================================================
function bindGlobalEvents() {
  dom.railToggleIcon.innerHTML = kubaiIcon("chevronRight", 16);
  dom.railToggleBtn.addEventListener("click", () => toggleRail());
  dom.railEdgeHandle.addEventListener("click", () => toggleRail());

  const railWrapEl = dom.islandShell.querySelector<HTMLElement>(".rail-wrap");
  railWrapEl?.addEventListener("transitionend", (e) => {
    if ((e as TransitionEvent).propertyName === "width") {
      updateRailActivePill();
      if (!dom.folderCustomizer.hidden) {
        dom.folderCustomizer.style.left = `${Math.round(railWrapEl.offsetWidth + 16)}px`;
      }
    }
  });

  if (typeof ResizeObserver !== "undefined") {
    const ro = new ResizeObserver(() => {
      updateRailActivePill();
      const seg = document.getElementById("segControl");
      if (seg) updateSegThumb(seg, "segThumb", `[data-cat="${state.category}"]`);
      const sSeg = document.getElementById("settingsSeg");
      if (sSeg) updateSegThumb(sSeg, "settingsSegThumb", `[data-tab="${state.settingsTab}"]`);
    });
    ro.observe(dom.railNav);
    ro.observe(dom.stageHeader);
  }

  // Clicking outside context menu or folder customizer closes them
  dom.islandShell.addEventListener("mousedown", (e) => {
    if (!dom.contextMenu.hidden && !dom.contextMenu.contains(e.target as Node)) {
      closeContextMenu();
    }
    if (
      !dom.folderCustomizer.hidden &&
      !dom.folderCustomizer.contains(e.target as Node) &&
      !(e.target as HTMLElement).closest("#editFolderStyleBtn")
    ) {
      closeFolderCustomizer();
    }
  });

  // Double-clicking the header drag bar resets the floating island back to top-center
  dom.stageHeader.addEventListener("dblclick", (e) => {
    if (e.target === dom.stageHeader) {
      void deskApi.resetPosition();
    }
  });

  // Clicking the transparent outer canvas hides the island
  dom.backdrop.addEventListener("mousedown", (e) => {
    if (e.target === dom.backdrop) {
      void deskApi.hidePanel();
    }
  });

  // Delegated click & contextmenu on magnet grid (zero per-card listener churn during search)
  dom.magnetGrid.addEventListener("click", (e) => {
    const card = (e.target as HTMLElement).closest<HTMLElement>(".magnet-card");
    if (!card?.dataset.id) return;
    const item = renderedPageItems.get(card.dataset.id);
    if (item) activateItem(item);
  });
  dom.magnetGrid.addEventListener("contextmenu", (e) => {
    const card = (e.target as HTMLElement).closest<HTMLElement>(".magnet-card");
    if (!card?.dataset.id) return;
    const item = renderedPageItems.get(card.dataset.id);
    if (!item) return;
    e.preventDefault();
    e.stopPropagation();
    openContextMenu(e.clientX, e.clientY, item.id, item.kind === "folder");
  });

  // Mouse wheel on main grid -> crisp spatial page flip (zero scrollbar!)
  dom.gridViewport.addEventListener(
    "wheel",
    (e) => {
      e.preventDefault();
      if (totalGridPages() <= 1) return;
      const now = performance.now();
      if (now < wheelLockUntil) return;
      const delta = Math.abs(e.deltaX) > Math.abs(e.deltaY) ? e.deltaX : e.deltaY;
      if (Math.abs(delta) < 12) return;
      wheelLockUntil = now + 220;
      goGridPage(state.page + (delta > 0 ? 1 : -1));
    },
    { passive: false }
  );

  // Mouse wheel on left rail -> crisp folder page flip (zero scrollbar!)
  dom.railFolderViewport.addEventListener(
    "wheel",
    (e) => {
      e.preventDefault();
      if (totalRailPages() <= 1) return;
      const now = performance.now();
      if (now < railWheelLockUntil) return;
      if (Math.abs(e.deltaY) < 12) return;
      railWheelLockUntil = now + 220;
      changeRailPage(e.deltaY > 0 ? 1 : -1);
    },
    { passive: false }
  );

  window.addEventListener("resize", () => {
    updateRailActivePill();
    const seg = document.getElementById("segControl");
    if (seg) updateSegThumb(seg, "segThumb", `[data-cat="${state.category}"]`);
  });

  window.addEventListener("keydown", (e) => {
    // 1. Live Hotkey Recording Mode
    if (state.recordingHotkey) {
      e.preventDefault();
      e.stopPropagation();
      if (e.key === "Escape") {
        stopHotkeyRecording();
        return;
      }
      const accel = formatKeyEventToAccel(e);
      if (accel) {
        state.recordingHotkey = false;
        void deskApi.setHotkeyRecording(false);
        void commitSettings({ ...state.settings, hotkey: accel }, `${t("快捷键已更新为")} ${accel}`);
      }
      return;
    }

    const inInput = document.activeElement?.tagName === "INPUT";

    // Tab: toggle left magnetic rail smoothly
    if (e.key === "Tab") {
      e.preventDefault();
      toggleRail();
      return;
    }

    // / : focus search box quickly
    if (e.key === "/" && !inInput && state.activeView !== "__settings__") {
      e.preventDefault();
      const input = document.getElementById("searchInput") as HTMLInputElement | null;
      input?.focus();
      return;
    }

    // Page navigation & keyboard grid selection (Arrow keys / PageUp / PageDown)
    if (state.activeView !== "__settings__") {
      if (e.key === "PageDown" || (e.key === "ArrowRight" && (!inInput || e.altKey))) {
        e.preventDefault();
        goGridPage(state.page + 1);
        return;
      }
      if (e.key === "PageUp" || (e.key === "ArrowLeft" && (!inInput || e.altKey))) {
        e.preventDefault();
        goGridPage(state.page - 1);
        return;
      }
      if (e.key === "ArrowDown" && state.results.length > 0) {
        e.preventDefault();
        const pageSize = currentPageSize();
        const pageCount = Math.min(pageSize, state.results.length - state.page * pageSize);
        state.selectedIdx = (state.selectedIdx + 1) % Math.max(1, pageCount);
        updateGridSelectionClass();
        return;
      }
      if (e.key === "ArrowUp" && state.results.length > 0) {
        e.preventDefault();
        const pageSize = currentPageSize();
        const pageCount = Math.min(pageSize, state.results.length - state.page * pageSize);
        state.selectedIdx = (state.selectedIdx - 1 + Math.max(1, pageCount)) % Math.max(1, pageCount);
        updateGridSelectionClass();
        return;
      }
      // Enter: launch top / selected match
      if (e.key === "Enter") {
        const start = state.page * currentPageSize();
        const target = state.results[start + state.selectedIdx] ?? state.results[start];
        if (target) {
          e.preventDefault();
          activateItem(target);
        }
        return;
      }
    }

    // Esc: close menu/customizer -> clear search -> exit settings/folder -> hide floating island
    if (e.key === "Escape") {
      e.preventDefault();
      if (!dom.contextMenu.hidden) {
        closeContextMenu();
      } else if (!dom.folderCustomizer.hidden) {
        closeFolderCustomizer();
      } else if (state.query) {
        state.query = "";
        state.page = 0;
        renderStageHeader();
        void runBackendSearch({ useFlip: true });
      } else if (state.activeView !== "all") {
        selectView("all");
      } else {
        void deskApi.hidePanel();
      }
    }
  });
}

// =========================================================================
// Utilities & Bootstrap
// =========================================================================
function escapeHtml(s: string): string {
  return s
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function escapeAttr(s: string): string {
  return escapeHtml(s).replace(/'/g, "&#39;");
}

async function boot() {
  if (!deskApi.isNative()) {
    document.documentElement.classList.add("browser-preview");
  }

  bindGlobalEvents();

  // Subscribe to Go backend live push events
  deskApi.onPanelVisibility((open) => setPanelVisible(open));
  deskApi.onThemeChanged((ts) => applyTheme(ts));
  deskApi.onToast((msg) => showToast(msg));
  deskApi.onEditFolderStyle((folderId) => openFolderCustomizer(folderId));
  deskApi.onSettingsChanged((cfg) => {
    if (state.settings.language !== cfg.language) {
      changeLanguage(cfg.language);
      renderRail();
      renderStageHeader();
    }
    state.settings = cfg;
    if (state.activeView === "__settings__") {
      renderSettingsPanel();
    } else {
      renderFooter();
    }
  });
  deskApi.onDriveIndexUpdated((drives) => {
    const prevHad = state.drives.some((d) => d.enabled);
    state.drives = drives ?? [];
    const nowHas = state.drives.some((d) => d.enabled);
    if (state.activeView === "__settings__" && state.settingsTab === "drives") {
      renderDriveSettingsPanel();
    } else if (state.activeView === "all") {
      if (prevHad !== nowHas) {
        renderStageHeader();
      }
      if (state.category === "disk") {
        void runBackendSearch({ useFlip: false });
      }
    }
  });
  deskApi.onDesktopUpdated((snap) => {
    state.snapshot = snap;
    renderRail(0, true);
    if (state.editingFolderId) {
      const updated = snap.folders.find((f) => f.id === state.editingFolderId);
      if (updated) renderFolderCustomizer(updated);
      else closeFolderCustomizer();
    }
    if (state.activeView !== "__settings__") {
      // If active folder was deleted on Desktop, return to all
      if (
        state.activeView !== "all" &&
        !snap.folders.some((f) => f.id === state.activeView)
      ) {
        selectView("all");
        return;
      }
      renderInboxDrawer();
      renderStageHeader();
      void runBackendSearch({ useFlip: true });
    }
  });

  // Single-roundtrip bootstrap from Go with defensive error recovery (never blank white screen)
  try {
    const bootData = await deskApi.getBootstrap();
    state.snapshot = bootData.snapshot;
    state.drives = bootData.drives ?? [];
    state.settings = bootData.settings;
    changeLanguage(state.settings.language);
    if (state.settings.autoCheck && deskApi.isNative()) void checkUpdate();
    state.hotkeyError = bootData.hotkeyError || "";
    state.appVersion = bootData.appVersion || "1.1.3";
    applyTheme(bootData.theme);
    toggleRail(bootData.settings.railExpanded, false);

    renderRail();
    renderInboxDrawer();
    renderStageHeader();
    await runBackendSearch({ stagger: true });
  } catch (err) {
    const msg = err instanceof Error ? err.message : String(err);
    renderRail();
    renderStageHeader();
    dom.magnetGrid.innerHTML = `<div class="empty-state">${kubaiIcon("sparkles", 24)}<span>${t("初始化加载异常：")}${escapeHtml(msg)}</span></div>`;
    renderFooter();
    showToast(t("桌面数据加载失败，请重试"));
  }

  // Show immediately in browser preview mode; in native MyGo, wait for panel:visibility event
  if (!deskApi.isNative()) {
    setPanelVisible(true);
  }
}

void boot();
