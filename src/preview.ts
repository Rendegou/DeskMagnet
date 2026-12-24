import type {
  DesktopItem,
  DesktopSnapshot,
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
