import type {
  AppIdentity,
  DesktopItem,
  DriveSearchItem,
  DriveSearchResponse,
  DriveStatus,
  SearchResult,
} from "./types";

/** The drive index caps each query, so ask for the largest page it will return. */
export const DRIVE_RESULT_LIMIT = 200;

export type ResultType = "app" | "file" | "folder";
export type DesktopGroup = "all" | "dev" | "ai" | "daily" | "game";

/**
 * Executable-like extensions that count as an "application" when they come from
 * a disk index. Drive search only knows files and folders, so the type tabs map
 * extensions onto the 应用 / 文件 / 文件夹 buckets on the client.
 *
 * Scripts (.bat/.cmd/.ps1) and internet shortcuts (.url) stay in 文件: a dev disk
 * has thousands of shim scripts under node_modules/.bin and venv/Scripts, and
 * those never carry the app identity metadata used for dedupe.
 */
const APP_EXTENSIONS = new Set([
  "EXE",
  "LNK",
  "MSI",
  "COM",
  "MSIX",
  "APPX",
  "APPREF-MS",
]);

export function isAppExtension(ext: string): boolean {
  return APP_EXTENSIONS.has(ext.trim().replace(/^\./, "").toUpperCase());
}

/** A drive contributes only once its index is enabled, built, and mapped. */
export function readyDriveLetters(drives: DriveStatus[]): string[] {
  return drives
    .filter((drive) => drive.enabled && drive.state === "ready")
    .map((drive) => drive.letter)
    .sort();
}

export function supportsDriveSearch(type: string): boolean {
  return type === "app" || type === "file" || type === "folder";
}

/**
 * Drive content joins only the unfiltered desktop group ("全部桌面") and only
 * while actively searching; specific desktop groups (dev / AI / daily / games)
 * organize desktop items and never pull in unlabeled disk matches.
 */
export function shouldSearchDrives(input: {
  activeView: string;
  group: string;
  query: string;
  drives: DriveStatus[];
}): boolean {
  return (
    input.activeView === "all" &&
    input.group === "all" &&
    input.query.trim().length > 0 &&
    readyDriveLetters(input.drives).length > 0
  );
}

export function resultMatchesType(item: DesktopItem, type: ResultType): boolean {
  if (type === "folder") return item.kind === "folder";
  if (type === "app") return item.kind === "app";
  return item.kind === "file";
}

export function filterDesktopResultsByType(
  results: SearchResult[],
  type: ResultType
): SearchResult[] {
  return results.filter((item) => resultMatchesType(item, type));
}

export function driveItemMatchesType(d: DriveSearchItem, type: ResultType): boolean {
  if (type === "folder") return d.isDir;
  if (type === "app") return !d.isDir && isAppExtension(d.ext);
  return !d.isDir && !isAppExtension(d.ext);
}

function normalizeResultPath(path: string): string {
  return path
    .trim()
    .replace(/^\\\\\?\\/, "")
    .replace(/\//g, "\\")
    .replace(/\\{2,}/g, "\\")
    .replace(/\\+$/, "")
    .toLowerCase();
}

function pathBase(normalizedPath: string): string {
  const idx = normalizedPath.lastIndexOf("\\");
  return idx >= 0 ? normalizedPath.slice(idx + 1) : normalizedPath;
}

function normalizedValues(values?: string[]): string[] {
  return (values ?? []).map((value) => value.trim().toLowerCase()).filter(Boolean);
}

function normalizedPaths(values?: string[]): string[] {
  return (values ?? []).map((value) => normalizeResultPath(value)).filter(Boolean);
}

function addNormalized(target: Set<string>, values?: string[]) {
  for (const value of values ?? []) {
    const v = value.trim().toLowerCase();
    if (v) target.add(v);
  }
}

function addPaths(target: Set<string>, values?: string[]) {
  for (const value of values ?? []) {
    const v = normalizeResultPath(value);
    if (v) target.add(v);
  }
}

function addBases(target: Set<string>, values?: string[]) {
  for (const value of values ?? []) {
    const base = pathBase(normalizeResultPath(value));
    if (base) target.add(base);
  }
}

interface DesktopClaims {
  paths: Set<string>;
  bases: Set<string>;
  fileIds: Set<string>;
  productKeys: Set<string>;
  installRoots: Set<string>;
}

function collectDesktopClaims(desktopResults: SearchResult[], includeIdentity: boolean): DesktopClaims {
  const paths = new Set<string>();
  const bases = new Set<string>();
  const fileIds = new Set<string>();
  const productKeys = new Set<string>();
  const installRoots = new Set<string>();

  for (const item of desktopResults) {
    const itemPaths = [item.path, item.targetPath ?? ""];
    addPaths(paths, itemPaths);
    addBases(bases, itemPaths);
    if (!includeIdentity || !item.app) continue;
    const app: AppIdentity = item.app;
    addPaths(paths, app.paths);
    addBases(bases, app.paths);
    addNormalized(fileIds, app.fileIds);
    addNormalized(productKeys, app.productKeys);
    addNormalized(installRoots, app.installRoots);
  }
  return { paths, bases, fileIds, productKeys, installRoots };
}

interface SeenDriveIdentity {
  paths: Set<string>;
  bases: Set<string>;
  fileIds: Set<string>;
  productKeys: Set<string>;
  installRoots: Set<string>;
}

function newSeenDriveIdentity(): SeenDriveIdentity {
  return {
    paths: new Set<string>(),
    bases: new Set<string>(),
    fileIds: new Set<string>(),
    productKeys: new Set<string>(),
    installRoots: new Set<string>(),
  };
}

/** True when a drive executable is already represented by a desktop app via identity evidence. */
function driveAppConflictsDesktop(d: DriveSearchItem, claims: DesktopClaims): boolean {
  const app = d.app;
  const drivePaths = normalizedPaths([d.path, ...(app?.paths ?? [])]);
  if (drivePaths.some((p) => claims.paths.has(p))) return true;
  if (!app) return false;

  const fileIds = normalizedValues(app.fileIds);
  if (fileIds.some((f) => claims.fileIds.has(f))) return true;

  const products = normalizedValues(app.productKeys);
  if (products.some((p) => claims.productKeys.has(p))) return true;

  const roots = normalizedValues(app.installRoots);
  const sameRoot = roots.length > 0 && roots.some((r) => claims.installRoots.has(r));
  if (!sameRoot) return false;

  // Same install root with non-overlapping product identities (e.g. Word vs Excel
  // in one Office root) must stay separate.
  const conflictingProducts =
    products.length > 0 &&
    claims.productKeys.size > 0 &&
    !products.some((p) => claims.productKeys.has(p));
  if (conflictingProducts) return false;

  // An install root alone is weak evidence: portable tools kept in one folder
  // (D://Tools//A.exe, D://Tools//B.exe) or system dirs like System32 share roots
  // across unrelated apps. Require the executable base name to match as well.
  return drivePaths.map(pathBase).some((base) => claims.bases.has(base));
}

/** Collapse duplicate disk-only matches that share a product key or root + base name. */
function isDriveClusterDuplicate(d: DriveSearchItem, seen: SeenDriveIdentity): boolean {
  const app = d.app;
  if (!app) return false;

  const fileIds = normalizedValues(app.fileIds);
  if (fileIds.some((f) => seen.fileIds.has(f))) return true;

  const paths = normalizedPaths([d.path, ...(app.paths ?? [])]);
  if (paths.some((p) => seen.paths.has(p))) return true;

  const products = normalizedValues(app.productKeys);
  if (products.length > 0) return products.some((p) => seen.productKeys.has(p));

  const roots = normalizedValues(app.installRoots);
  if (!roots.some((r) => seen.installRoots.has(r))) return false;
  return paths.map(pathBase).some((base) => seen.bases.has(base));
}

function recordDriveIdentity(d: DriveSearchItem, seen: SeenDriveIdentity) {
  addPaths(seen.paths, [d.path, ...(d.app?.paths ?? [])]);
  addBases(seen.bases, [d.path, ...(d.app?.paths ?? [])]);
  if (!d.app) return;
  addNormalized(seen.fileIds, d.app.fileIds);
  addNormalized(seen.productKeys, d.app.productKeys);
  addNormalized(seen.installRoots, d.app.installRoots);
}

export function driveItemToSearchResult(d: DriveSearchItem): SearchResult {
  const shortDir =
    d.dir.length > 26
      ? `${d.drive}:\\…\\${d.dir.split("\\").slice(-2).join("\\")}`
      : d.dir;
  return {
    id: d.id,
    name: d.name,
    rawName: d.name,
    path: d.path,
    kind: d.isDir ? "folder" : "file",
    ext: d.ext,
    // "disk" marks the source so cards can show the "已索引磁盘" origin tag.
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

/**
 * Blend drive matches into the existing ranked results.
 *
 * Desktop entries win duplicates and keep their icon, launch history and folder actions.
 * For the 应用 tab we dedupe/merge using app identity (file ID, canonical/icon path,
 * PE product key, install-root family) and hide helper/installer binaries; desktop-only
 * duplicate suppression for 文件 / 文件夹 stays path-based.
 */
export function mergeDriveResults(
  desktopResults: SearchResult[],
  driveResponse: DriveSearchResponse | null,
  type: ResultType
): SearchResult[] {
  if (!driveResponse || !supportsDriveSearch(type)) return desktopResults;

  const isApp = type === "app";
  const claims = collectDesktopClaims(desktopResults, isApp);
  const desktopPaths = isApp ? claims.paths : collectDesktopClaims(desktopResults, false).paths;
  const seenDrivePaths = new Set<string>();
  const seenDrive = newSeenDriveIdentity();
  const driveResults: SearchResult[] = [];

  for (const driveItem of driveResponse.items ?? []) {
    if (!driveItemMatchesType(driveItem, type)) continue;
    const normalized = normalizeResultPath(driveItem.path);

    if (desktopPaths.has(normalized) || seenDrivePaths.has(normalized)) continue;

    if (isApp) {
      if (driveItem.helper) continue;
      if (driveAppConflictsDesktop(driveItem, claims)) continue;
      if (isDriveClusterDuplicate(driveItem, seenDrive)) continue;
      recordDriveIdentity(driveItem, seenDrive);
    }

    seenDrivePaths.add(normalized);
    driveResults.push(driveItemToSearchResult(driveItem));
  }

  if (driveResults.length === 0) return desktopResults;
  // Array#sort is stable: desktop matches stay ahead of drive matches on a tie.
  return [...desktopResults, ...driveResults].sort(
    (a, b) => (b.score ?? 0) - (a.score ?? 0)
  );
}
