import type {
  DesktopItem,
  DesktopSnapshot,
  DirectoryEntry,
  DirectoryListing,
  DriveSearchItem,
  DriveSearchResponse,
  DriveStatus,
  FolderEntry,
  SearchResponse,
  SearchResult,
} from "./types";

/**
 * Browser-only preview data. `pnpm dev:web` runs the real frontend against this
 * fixture so tab / group / search changes can be reviewed without rebuilding the
 * Go desktop shell. None of this module is used inside the native client.
 */

const now = Date.now();

function makeItem(
  overrides: Partial<DesktopItem> & Pick<DesktopItem, "id" | "name" | "kind" | "category">
): DesktopItem {
  const { id, name, kind, category, ...rest } = overrides;
  const ext =
    rest.ext ??
    (kind === "app" ? "EXE" : kind === "folder" ? "DIR" : (name.split(".").pop() || "FILE").toUpperCase());
  return {
    id,
    name,
    rawName: name,
    path: `C:\\Users\\Demo\\Desktop\\${name}${kind === "app" ? ".lnk" : ""}`,
    kind,
    ext,
    category,
    tilt: 0,
    iconUrl: "",
    badgeColor: kind === "app" ? "#475569" : "#64748B",
    pinned: false,
    launchCount: 0,
    lastLaunched: 0,
    modTime: now - 86400000,
    size: kind === "file" ? 184320 : 0,
    isPublic: false,
    isNew: false,
    useNativeIcon: false,
    ...rest,
  };
}

const DESKTOP_ITEMS: DesktopItem[] = [
  makeItem({
    id: "desktop:chrome",
    name: "Google Chrome",
    kind: "app",
    category: "daily",
    ext: "LNK",
    badgeColor: "#3B82F6",
    pinned: true,
    launchCount: 9,
    targetPath: "C:\\Program Files\\Google\\Chrome\\Application\\Chrome.exe",
    app: {
      fileIds: ["PREVIEW:CHROME"],
      paths: ["c:\\program files\\google\\chrome\\application\\chrome.exe"],
      installRoots: ["c:\\program files\\google\\chrome\\application"],
      productKeys: ["google llc|google chrome"],
    },
  }),
  makeItem({
    id: "desktop:vscode",
    name: "Visual Studio Code",
    kind: "app",
    category: "dev",
    badgeColor: "#2563EB",
    pinned: true,
    launchCount: 7,
    targetPath: "C:\\Program Files\\Microsoft VS Code\\Code.exe",
    app: {
      fileIds: ["PREVIEW:VSCODE"],
      paths: ["c:\\program files\\microsoft vs code\\code.exe"],
      installRoots: ["c:\\program files\\microsoft vs code"],
      productKeys: ["microsoft corporation|visual studio code"],
    },
  }),
  makeItem({ id: "desktop:antigravity", name: "Antigravity", kind: "app", category: "dev", badgeColor: "#8B5CF6", launchCount: 4 }),
  makeItem({ id: "desktop:arcmd", name: "ArcMD", kind: "app", category: "dev", badgeColor: "#EF6461", launchCount: 2 }),
  makeItem({ id: "desktop:blender", name: "Blender 5.2", kind: "app", category: "dev", badgeColor: "#F59E0B" }),
  makeItem({ id: "desktop:boss", name: "BOSS直聘", kind: "app", category: "daily", badgeColor: "#10B981" }),
  makeItem({ id: "desktop:ccswitch", name: "CC Switch", kind: "app", category: "dev", badgeColor: "#EC4899" }),
  makeItem({ id: "desktop:clash", name: "clash-verge", kind: "app", category: "dev", badgeColor: "#0EA5E9" }),
  makeItem({ id: "desktop:clawd", name: "Clawd on Desk", kind: "app", category: "ai", badgeColor: "#8B5CF6" }),
  makeItem({ id: "desktop:dbx", name: "DBX", kind: "app", category: "dev", badgeColor: "#3B82F6" }),
  makeItem({ id: "desktop:harness", name: "DeepSeek Harness", kind: "app", category: "ai", badgeColor: "#6366F1" }),
  makeItem({ id: "desktop:deskmagnet", name: "DeskMagnet", kind: "app", category: "daily", badgeColor: "#10B981" }),
  makeItem({ id: "desktop:downbit", name: "Downbit", kind: "app", category: "daily", badgeColor: "#EF6461" }),
  makeItem({ id: "desktop:dsh", name: "DSH Desktop", kind: "app", category: "ai", badgeColor: "#1D4ED8" }),
  makeItem({ id: "desktop:ea", name: "EA", kind: "app", category: "game", badgeColor: "#EF4444" }),
  makeItem({ id: "desktop:epic", name: "Epic Games Launcher", kind: "app", category: "game", badgeColor: "#374151" }),
  makeItem({ id: "desktop:everything", name: "Everything", kind: "app", category: "daily", badgeColor: "#EA580C" }),
  makeItem({ id: "desktop:flclash", name: "FlClash", kind: "app", category: "dev", badgeColor: "#6366F1" }),
  makeItem({ id: "desktop:focue", name: "FocuSee", kind: "app", category: "daily", badgeColor: "#0EA5E9" }),
  makeItem({ id: "desktop:gemini", name: "Gemini", kind: "app", category: "ai", badgeColor: "#6366F1" }),
  makeItem({ id: "desktop:isaac", name: "The Binding of Isaac Rebirth", kind: "app", category: "game", badgeColor: "#DC2626" }),
  makeItem({ id: "desktop:steam", name: "Steam", kind: "app", category: "game", badgeColor: "#1E3A8A" }),
  makeItem({ id: "desktop:resume", name: "简历.pdf", kind: "file", category: "file", ext: "PDF", badgeColor: "#EF4444" }),
  makeItem({ id: "desktop:notes", name: "读书笔记.md", kind: "file", category: "file", ext: "MD", badgeColor: "#0EA5E9" }),
  makeItem({ id: "desktop:plan", name: "项目排期.xlsx", kind: "file", category: "file", ext: "XLSX", badgeColor: "#10B981" }),
  makeItem({ id: "desktop:setup", name: "Setup.zip", kind: "file", category: "file", ext: "ZIP", badgeColor: "#F59E0B" }),
];

interface PreviewFolderSeed {
  id: string;
  name: string;
  color: string;
  darkColor: string;
  stamp: string;
  badge: string;
  files: Array<{ name: string; ext: string; color: string }>;
}

const FOLDER_SEEDS: PreviewFolderSeed[] = [
  {
    id: "folder:projects",
    name: "项目资料",
    color: "#3B82F6",
    darkColor: "#2563EB",
    stamp: "doc",
    badge: "项目",
    files: [
      { name: "项目排期.xlsx", ext: "XLSX", color: "#10B981" },
      { name: "需求说明.docx", ext: "DOCX", color: "#2563EB" },
      { name: "README.md", ext: "MD", color: "#0EA5E9" },
    ],
  },
  {
    id: "folder:screens",
    name: "截图收藏",
    color: "#8B5CF6",
    darkColor: "#7C3AED",
    stamp: "spark",
    badge: "截图",
    files: [
      { name: "hero-dark.png", ext: "PNG", color: "#8B5CF6" },
      { name: "design-review.png", ext: "PNG", color: "#8B5CF6" },
    ],
  },
  {
    id: "folder:study",
    name: "学习资料",
    color: "#10B981",
    darkColor: "#059669",
    stamp: "book",
    badge: "学习",
    files: [
      { name: "毕业论文终稿.pdf", ext: "PDF", color: "#EF4444" },
      { name: "算法笔记.md", ext: "MD", color: "#0EA5E9" },
    ],
  },
  {
    id: "folder:games",
    name: "游戏存档",
    color: "#F59E0B",
    darkColor: "#D97706",
    stamp: "star",
    badge: "存档",
    files: [{ name: "isaac-save.dat", ext: "DAT", color: "#F59E0B" }],
  },
];

const FOLDERS: FolderEntry[] = FOLDER_SEEDS.map((seed, idx) => {
  const files = seed.files.map((f, fi) =>
    makeItem({
      id: `${seed.id}:${fi}`,
      name: f.name,
      kind: "file",
      category: "file",
      ext: f.ext,
      badgeColor: f.color,
      path: `C:\\Users\\Demo\\Desktop\\${seed.name}\\${f.name}`,
      parentFolder: seed.name,
      parentColor: seed.color,
      parentId: seed.id,
    })
  );
  return {
    id: seed.id,
    name: seed.name,
    path: `C:\\Users\\Demo\\Desktop\\${seed.name}`,
    color: seed.color,
    darkColor: seed.darkColor,
    stamp: seed.stamp,
    badge: seed.badge,
    colorKey: ["blue", "violet", "emerald", "amber"][idx] ?? "blue",
    itemCount: files.length,
    pinned: idx === 0,
    launchCount: 8 - idx,
    lastLaunched: now - idx * 3600000,
    modTime: now - idx * 86400000,
    isNew: false,
    files,
  };
});

export function previewSnapshot(): DesktopSnapshot {
  return {
    desktopPath: "C:\\Users\\Demo\\Desktop",
    items: DESKTOP_ITEMS,
    folders: FOLDERS,
    totalCount: DESKTOP_ITEMS.length + FOLDERS.length,
    updatedAt: now,
  };
}

function folderToSearchResult(folder: FolderEntry): SearchResult {
  return {
    id: folder.id,
    name: folder.name,
    rawName: folder.name,
    path: folder.path,
    kind: "folder",
    ext: "DIR",
    category: "folder",
    tilt: 0,
    iconUrl: "",
    badgeColor: folder.color,
    folderColor: folder.color,
    folderDark: folder.darkColor,
    folderStamp: folder.stamp,
    folderBadge: folder.badge,
    itemCount: folder.itemCount,
    pinned: folder.pinned,
    launchCount: folder.launchCount,
    lastLaunched: folder.lastLaunched,
    modTime: folder.modTime,
    size: 0,
    isPublic: false,
    isNew: folder.isNew,
    useNativeIcon: false,
    score: 0,
    highlightFrom: -1,
    highlightTo: -1,
  };
}

function scoreName(name: string, tokens: string[]): { score: number; hlFrom: number; hlTo: number } | null {
  const lower = name.toLowerCase();
  let total = 0;
  let firstIdx = -1;
  let firstLen = 0;
  for (const tok of tokens) {
    const idx = lower.indexOf(tok);
    if (idx < 0) return null;
    if (idx === 0) total += lower === tok ? 1000 : 760;
    else if (/[\s._\-([\]]/.test(lower[idx - 1] ?? "")) total += 620;
    else total += Math.max(1, 420 - Math.min(idx * 3, 80));
    if (firstIdx < 0) {
      firstIdx = idx;
      firstLen = tok.length;
    }
  }
  const runeStart = Array.from(name.slice(0, firstIdx)).length;
  const runeLen = Array.from(name.slice(firstIdx, firstIdx + firstLen)).length;
  return { score: total, hlFrom: runeStart, hlTo: runeStart + runeLen };
}

export function previewSearch(view: string, category: string, rawQuery: string): SearchResponse {
  const q = rawQuery.trim().toLowerCase();
  const tokens = q.split(/\s+/).filter(Boolean);

  let pool: DesktopItem[];
  if (view !== "all") {
    const folder = FOLDERS.find((f) => f.id === view);
    pool = folder ? folder.files : [];
  } else if (tokens.length === 0) {
    pool = category === "folder" ? FOLDERS.map(folderToSearchResult) : DESKTOP_ITEMS;
  } else {
    pool = [...DESKTOP_ITEMS, ...FOLDERS.map(folderToSearchResult), ...FOLDERS.flatMap((f) => f.files)];
  }

  const results: SearchResult[] = [];
  for (const item of pool) {
    if (view === "all" && category !== "all" && category !== "folder") {
      if (item.category !== category) continue;
    }
    if (tokens.length === 0) {
      const bonus = (item.pinned ? 60 : 0) + Math.min(item.launchCount * 6, 48);
      results.push({ ...item, score: bonus, highlightFrom: -1, highlightTo: -1 });
      continue;
    }
    const match = scoreName(item.name, tokens);
    if (!match) continue;
    results.push({
      ...item,
      score: match.score + (item.pinned ? 60 : 0) + Math.min(item.launchCount * 6, 48),
      highlightFrom: match.hlFrom,
      highlightTo: match.hlTo,
    });
  }

  if (tokens.length > 0) {
    results.sort((a, b) => b.score - a.score || a.name.localeCompare(b.name));
  }
  return { items: results, total: results.length, query: rawQuery, view, category };
}

interface PreviewDriveEntry extends Omit<DriveSearchItem, "id" | "score" | "highlightFrom" | "highlightTo"> {}

const DRIVE_SEEDS: Array<{ letter: string; entries: PreviewDriveEntry[] }> = [
  {
    letter: "C",
    entries: [
      { name: "Chrome.exe", path: "C:\\Program Files\\Google\\Chrome\\Application\\Chrome.exe", dir: "C:\\Program Files\\Google\\Chrome\\Application", drive: "C", ext: "EXE", isDir: false, badgeColor: "#475569", app: { fileIds: ["PREVIEW:CHROME"], paths: ["c:\\program files\\google\\chrome\\application\\chrome.exe"], installRoots: ["c:\\program files\\google\\chrome\\application"], productKeys: ["google llc|google chrome"] } },
      { name: "chrome_proxy.exe", path: "C:\\Program Files\\Google\\Chrome\\Application\\chrome_proxy.exe", dir: "C:\\Program Files\\Google\\Chrome\\Application", drive: "C", ext: "EXE", isDir: false, badgeColor: "#475569", helper: true },
      { name: "Code.exe", path: "C:\\Program Files\\Microsoft VS Code\\Code.exe", dir: "C:\\Program Files\\Microsoft VS Code", drive: "C", ext: "EXE", isDir: false, badgeColor: "#475569", app: { fileIds: ["PREVIEW:VSCODE"], paths: ["c:\\program files\\microsoft vs code\\code.exe"], installRoots: ["c:\\program files\\microsoft vs code"], productKeys: ["microsoft corporation|visual studio code"] } },
      { name: "Notepad.exe", path: "C:\\Windows\\System32\\Notepad.exe", dir: "C:\\Windows\\System32", drive: "C", ext: "EXE", isDir: false, badgeColor: "#475569" },
      { name: "chrome_100_percent.pak", path: "C:\\Program Files\\Google\\Chrome\\Application\\chrome_100_percent.pak", dir: "C:\\Program Files\\Google\\Chrome\\Application", drive: "C", ext: "PAK", isDir: false, badgeColor: "#64748B" },
      { name: "annual-report-2026.pdf", path: "C:\\Users\\Demo\\Documents\\annual-report-2026.pdf", dir: "C:\\Users\\Demo\\Documents", drive: "C", ext: "PDF", isDir: false, badgeColor: "#EF4444" },
      { name: "meeting-notes.md", path: "C:\\Users\\Demo\\Documents\\meeting-notes.md", dir: "C:\\Users\\Demo\\Documents", drive: "C", ext: "MD", isDir: false, badgeColor: "#0EA5E9" },
      { name: "setup.exe", path: "C:\\Users\\Demo\\Downloads\\setup.exe", dir: "C:\\Users\\Demo\\Downloads", drive: "C", ext: "EXE", isDir: false, badgeColor: "#475569" },
      { name: "Chrome Profiles", path: "C:\\Users\\Demo\\AppData\\Local\\Chrome Profiles", dir: "C:\\Users\\Demo\\AppData\\Local", drive: "C", ext: "DIR", isDir: true, badgeColor: "#3B82F6" },
      { name: "architecture-diagram.png", path: "C:\\Users\\Demo\\Pictures\\architecture-diagram.png", dir: "C:\\Users\\Demo\\Pictures", drive: "C", ext: "PNG", isDir: false, badgeColor: "#8B5CF6" },
    ],
  },
  {
    letter: "D",
    entries: [
      { name: "微信.lnk", path: "D:\\Apps\\WeChat\\微信.lnk", dir: "D:\\Apps\\WeChat", drive: "D", ext: "LNK", isDir: false, badgeColor: "#10B981" },
      { name: "DeskMagnet", path: "D:\\Projects\\DeskMagnet", dir: "D:\\Projects", drive: "D", ext: "DIR", isDir: true, badgeColor: "#3B82F6" },
      { name: "project-plan.xlsx", path: "D:\\Projects\\DeskMagnet\\project-plan.xlsx", dir: "D:\\Projects\\DeskMagnet", drive: "D", ext: "XLSX", isDir: false, badgeColor: "#10B981" },
      { name: "DeskMagnet.md", path: "D:\\Projects\\DeskMagnet\\DeskMagnet.md", dir: "D:\\Projects\\DeskMagnet", drive: "D", ext: "MD", isDir: false, badgeColor: "#0EA5E9" },
      { name: "design-assets", path: "D:\\Design Assets", dir: "D:\\", drive: "D", ext: "DIR", isDir: true, badgeColor: "#3B82F6" },
      { name: "game-save-backup.zip", path: "D:\\Backups\\game-save-backup.zip", dir: "D:\\Backups", drive: "D", ext: "ZIP", isDir: false, badgeColor: "#F59E0B" },
    ],
  },
];

const driveStatuses: DriveStatus[] = [
  {
    letter: "C",
    root: "C:\\",
    label: "系统",
    fsType: "NTFS",
    totalBytes: 512 * 1024 ** 3,
    usedBytes: 388 * 1024 ** 3,
    enabled: true,
    state: "ready",
    fileCount: 128450,
    indexBytes: 18_640_000,
    updatedAt: now,
  },
  {
    letter: "D",
    root: "D:\\",
    label: "数据",
    fsType: "NTFS",
    totalBytes: 1024 * 1024 ** 3,
    usedBytes: 642 * 1024 ** 3,
    enabled: true,
    state: "ready",
    fileCount: 93420,
    indexBytes: 12_380_000,
    updatedAt: now,
  },
];

export function previewDriveStatuses(): DriveStatus[] {
  return driveStatuses.map((d) => ({ ...d }));
}

export function previewSetDriveEnabled(letter: string, enabled: boolean): DriveStatus[] {
  const target = driveStatuses.find((d) => d.letter.toUpperCase() === letter.toUpperCase());
  if (target) {
    target.enabled = enabled;
    target.state = enabled ? "ready" : "off";
  }
  return previewDriveStatuses();
}

export function previewSearchDrives(rawQuery: string, limit = 80): DriveSearchResponse {
  const q = rawQuery.trim().toLowerCase();
  const tokens = q.split(/\s+/).filter(Boolean);
  const enabled = driveStatuses.filter((d) => d.enabled && d.state === "ready");
  const enabledLetters = enabled.map((d) => d.letter);
  if (tokens.length === 0 || enabled.length === 0) {
    return { items: [], total: 0, query: rawQuery, enabledDrives: enabledLetters, durationMs: 0.1 };
  }
  const results: DriveSearchItem[] = [];
  let total = 0;
  for (const drive of DRIVE_SEEDS) {
    if (!enabledLetters.includes(drive.letter)) continue;
    for (const entry of drive.entries) {
      const match = scoreName(entry.name, tokens);
      if (!match) continue;
      total++;
      results.push({
        ...entry,
        id: `disk:${entry.path}`,
        score: match.score,
        highlightFrom: match.hlFrom,
        highlightTo: match.hlTo,
      });
    }
  }
  results.sort((a, b) => b.score - a.score || a.name.length - b.name.length || a.path.localeCompare(b.path));
  return {
    items: results.slice(0, limit),
    total,
    query: rawQuery,
    enabledDrives: enabledLetters,
    durationMs: 0.2,
  };
}

// =========================================================================
// Browser-preview directory browsing & rename (mutable mock filesystem)
// =========================================================================

const previewFs = new Map<string, DirectoryEntry[]>();
let previewFsReady = false;

function previewFsKey(p: string): string {
  return p.trim().replace(/\//g, "\\").replace(/\\+$/, "").toLowerCase();
}

function previewBaseName(p: string): string {
  const clean = p.trim().replace(/[\\/]+$/, "");
  const idx = Math.max(clean.lastIndexOf("\\"), clean.lastIndexOf("/"));
  return idx >= 0 ? clean.slice(idx + 1) : clean;
}

function previewDirEntry(path: string, name: string, isDir: boolean, ext = "", size = 0): DirectoryEntry {
  return {
    name,
    path,
    isDir,
    ext: isDir ? "DIR" : ext || (name.split(".").pop() || "FILE").toUpperCase(),
    size: isDir ? 0 : size,
    modTime: now - 3600000,
  };
}

function ensurePreviewFs() {
  if (previewFsReady) return;
  previewFsReady = true;
  const desktopPath = "C:\\Users\\Demo\\Desktop";

  for (const folder of FOLDERS) {
    const entries: DirectoryEntry[] = folder.files.map((f) =>
      previewDirEntry(f.path, f.name, false, f.ext, f.size || 184320)
    );
    previewFs.set(previewFsKey(folder.path), entries);
  }
  // A nested folder inside 项目资料 to exercise multi-level browsing.
  const projects = FOLDERS[0];
  if (projects) {
    const subPath = `${projects.path}\\设计稿`;
    previewFs.set(previewFsKey(subPath), [
      previewDirEntry(`${subPath}\\首页.fig`, "首页.fig", false, "FIG", 2_100_000),
      previewDirEntry(`${subPath}\\组件规范.md`, "组件规范.md", false, "MD", 5200),
    ]);
    previewFs.get(previewFsKey(projects.path))!.unshift(previewDirEntry(subPath, "设计稿", true));
  }

  const put = (dir: string, entries: DirectoryEntry[]) => previewFs.set(previewFsKey(dir), entries);
  put("D:\\Projects\\DeskMagnet", [
    previewDirEntry("D:\\Projects\\DeskMagnet\\src", "src", true),
    previewDirEntry("D:\\Projects\\DeskMagnet\\project-plan.xlsx", "project-plan.xlsx", false, "XLSX", 24576),
    previewDirEntry("D:\\Projects\\DeskMagnet\\DeskMagnet.md", "DeskMagnet.md", false, "MD", 9120),
    previewDirEntry("D:\\Projects\\DeskMagnet\\README.md", "README.md", false, "MD", 4096),
  ]);
  put("D:\\Projects\\DeskMagnet\\src", [
    previewDirEntry("D:\\Projects\\DeskMagnet\\src\\main.ts", "main.ts", false, "TS", 18200),
    previewDirEntry("D:\\Projects\\DeskMagnet\\src\\searchMerge.ts", "searchMerge.ts", false, "TS", 9300),
  ]);
  put("D:\\Design Assets", [
    previewDirEntry("D:\\Design Assets\\icons", "icons", true),
    previewDirEntry("D:\\Design Assets\\hero-dark.png", "hero-dark.png", false, "PNG", 714000),
    previewDirEntry("D:\\Design Assets\\mockup.fig", "mockup.fig", false, "FIG", 3_400_000),
  ]);
  put("D:\\Design Assets\\icons", [
    previewDirEntry("D:\\Design Assets\\icons\\app.ico", "app.ico", false, "ICO", 25600),
  ]);
  put("D:\\Backups", [
    previewDirEntry("D:\\Backups\\game-save-backup.zip", "game-save-backup.zip", false, "ZIP", 8_900_000),
  ]);
  put("C:\\Program Files\\Google\\Chrome\\Application", [
    previewDirEntry("C:\\Program Files\\Google\\Chrome\\Application\\Chrome.exe", "Chrome.exe", false, "EXE", 3_100_000),
    previewDirEntry("C:\\Program Files\\Google\\Chrome\\Application\\chrome_100_percent.pak", "chrome_100_percent.pak", false, "PAK", 186000),
  ]);
  put("C:\\Users\\Demo\\AppData\\Local\\Chrome Profiles", [
    previewDirEntry("C:\\Users\\Demo\\AppData\\Local\\Chrome Profiles\\Default", "Default", true),
  ]);
  put("C:\\Users\\Demo\\Documents", [
    previewDirEntry("C:\\Users\\Demo\\Documents\\annual-report-2026.pdf", "annual-report-2026.pdf", false, "PDF", 1_240_000),
    previewDirEntry("C:\\Users\\Demo\\Documents\\meeting-notes.md", "meeting-notes.md", false, "MD", 6400),
  ]);
  put(desktopPath, [
    ...FOLDERS.map((f) => previewDirEntry(f.path, f.name, true)),
    ...DESKTOP_ITEMS.filter((item) => item.kind !== "folder").map((item) =>
      previewDirEntry(item.path, item.name, false, item.ext, item.size)
    ),
  ]);
}

function previewValidateFolderName(raw: string): string {
  const name = raw.trim();
  if (!name) return "名称不能为空";
  if (Array.from(name).length > 255) return "名称过长（最多 255 个字符）";
  if (/[\\/:*?"<>|]/.test(name)) return '名称不能包含 \\ / : * ? " < > | 中的字符';
  if (/\.$/.test(name)) return "名称不能以空格或句点结尾";
  const base = name.split(".")[0].toLowerCase();
  if (/^(con|prn|aux|nul|com[1-9]|lpt[1-9])$/.test(base)) return "这是 Windows 保留设备名，不能使用";
  return "";
}

export function previewListDirectory(rawPath: string): DirectoryListing {
  ensurePreviewFs();
  const clean = rawPath.trim().replace(/\//g, "\\").replace(/\\+$/, "");
  const key = previewFsKey(clean);
  let list = previewFs.get(key);
  if (!list) {
    // Synthesize an ancestor listing (e.g. D:\Projects) from known directories.
    const prefix = `${key}\\`;
    const children = new Map<string, DirectoryEntry>();
    for (const known of previewFs.keys()) {
      if (!known.startsWith(prefix)) continue;
      const rest = known.slice(prefix.length);
      const seg = rest.split("\\")[0];
      if (!seg) continue;
      const childPath = `${clean}\\${seg}`;
      if (!children.has(seg)) {
        children.set(seg, previewDirEntry(childPath, seg, rest.includes("\\")));
      }
    }
    list = [...children.values()];
  }
  const entries = list
    .map((entry) => ({ ...entry }))
    .sort((a, b) => {
      if (a.isDir !== b.isDir) return a.isDir ? -1 : 1;
      return a.name.toLowerCase().localeCompare(b.name.toLowerCase());
    });
  return {
    path: clean,
    name: previewBaseName(clean),
    entries,
    total: entries.length,
    truncated: false,
  };
}

export function previewRenameFolder(rawPath: string, rawNewName: string): string {
  ensurePreviewFs();
  const oldPath = rawPath.trim().replace(/\//g, "\\").replace(/\\+$/, "");
  const newName = rawNewName.trim();
  const err = previewValidateFolderName(newName);
  if (err) throw new Error(err);
  const idx = oldPath.lastIndexOf("\\");
  if (idx <= 0) throw new Error("只能重命名文件夹");
  const parent = oldPath.slice(0, idx);
  const oldName = oldPath.slice(idx + 1);
  const newPath = `${parent}\\${newName}`;
  if (newName === oldName) return oldPath;

  const parentList = previewFs.get(previewFsKey(parent));
  const siblingNames = parentList
    ? parentList.filter((e) => previewFsKey(e.path) !== previewFsKey(oldPath)).map((e) => e.name.toLowerCase())
    : FOLDERS.filter((f) => previewFsKey(f.path) !== previewFsKey(oldPath)).map((f) => f.name.toLowerCase());
  // A case-only rename keeps the same folder; any other duplicate name is rejected.
  if (newName.toLowerCase() !== oldName.toLowerCase() && siblingNames.includes(newName.toLowerCase())) {
    throw new Error("同一位置已存在同名文件夹");
  }

  // Rewrite every path in the mock filesystem that lives under the renamed folder.
  const oldLower = previewFsKey(oldPath);
  const newLower = previewFsKey(newPath);
  const rewritePath = (p: string): string => {
    const lower = previewFsKey(p);
    if (lower === oldLower) return newPath;
    if (lower.startsWith(`${oldLower}\\`)) return newPath + p.slice(oldPath.length);
    return p;
  };
  const moved = new Map<string, DirectoryEntry[]>();
  for (const [key, entries] of [...previewFs.entries()]) {
    const nextEntries = entries.map((e) => ({ ...e, path: rewritePath(e.path) }));
    let nextKey = key;
    if (key === oldLower) nextKey = newLower;
    else if (key.startsWith(`${oldLower}\\`)) nextKey = newLower + key.slice(oldLower.length);
    moved.set(nextKey, nextEntries);
  }
  if (parentList) {
    const list = moved.get(previewFsKey(parent)) ?? [];
    for (const entry of list) {
      if (previewFsKey(entry.path) === newLower) {
        entry.name = newName;
        entry.path = newPath;
      }
    }
    moved.set(previewFsKey(parent), list);
  }
  previewFs.clear();
  for (const [k, v] of moved) previewFs.set(k, v);

  // Keep the snapshot fixtures in sync for top-level folders.
  for (const folder of FOLDERS) {
    if (previewFsKey(folder.path) !== oldLower) continue;
    folder.name = newName;
    folder.path = newPath;
    for (const file of folder.files) {
      file.path = rewritePath(file.path);
      file.parentFolder = newName;
    }
  }
  return newPath;
}
