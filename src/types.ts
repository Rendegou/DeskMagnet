export type ThemeMode = "system" | "light" | "dark";
export type HotkeyScope = "desktop_only" | "global";
export type IconStyle = "magnet" | "native";
export type ItemKind = "app" | "file" | "folder";

export interface Settings {
  language: "zh" | "en";
  autoCheck: boolean;
  hotkey: string;
  hotkeyScope: HotkeyScope;
  disableInGames: boolean;
  autoStart: boolean;
  theme: ThemeMode;
  iconStyle: IconStyle;
  hideDesktopIcons: boolean;
  closeOnLaunch: boolean;
  closeOnBlur: boolean;
  includePublicDesktop: boolean;
  railExpanded: boolean;
  idleSuspend: boolean;
  indexedDrives: string[];
  indexSkipNoise: boolean;
}

export interface DirectoryEntry {
  name: string;
  path: string;
  isDir: boolean;
  ext: string;
  size: number;
  modTime: number;
}

export interface DirectoryListing {
  path: string;
  name: string;
  entries: DirectoryEntry[];
  total: number;
  truncated: boolean;
}

export interface AppIdentity {
  fileIds?: string[];
  paths?: string[];
  installRoots?: string[];
  productKeys?: string[];
}

export interface DriveStatus {
  letter: string;
  root: string;
  label: string;
  fsType: string;
  totalBytes: number;
  usedBytes: number;
  enabled: boolean;
  state: "off" | "indexing" | "ready" | "error";
  fileCount: number;
  indexBytes: number;
  updatedAt: number;
  error?: string;
}

export interface DriveSearchItem {
  id: string;
  name: string;
  path: string;
  dir: string;
  drive: string;
  ext: string;
  isDir: boolean;
  badgeColor: string;
  score: number;
  highlightFrom: number;
  highlightTo: number;
  app?: AppIdentity;
  helper?: boolean;
}

export interface DriveSearchResponse {
  items: DriveSearchItem[];
  total: number;
  query: string;
  enabledDrives: string[];
  durationMs: number;
}

export interface ThemeState {
  mode: ThemeMode;
  resolved: "light" | "dark";
}

export interface DesktopItem {
  id: string;
  name: string;
  rawName: string;
  path: string;
  kind: ItemKind;
  ext: string;
  category: string;
  targetPath?: string;
  description?: string;
  tilt: number;
  iconUrl: string;
  badgeColor: string;
  folderColor?: string;
  folderDark?: string;
  folderStamp?: string;
  folderBadge?: string;
  itemCount?: number;
  pinned: boolean;
  launchCount: number;
  lastLaunched: number;
  modTime: number;
  size: number;
  isPublic: boolean;
  isNew: boolean;
  parentFolder?: string;
  parentColor?: string;
  parentId?: string;
  useNativeIcon: boolean;
  app?: AppIdentity;
}

export interface FolderEntry {
  id: string;
  name: string;
  path: string;
  color: string;
  darkColor: string;
  stamp: string;
  badge: string;
  customBadge?: string;
  colorKey: string;
  itemCount: number;
  pinned: boolean;
  launchCount: number;
  lastLaunched: number;
  modTime: number;
  isNew: boolean;
  files: DesktopItem[];
}

export interface DesktopSnapshot {
  desktopPath: string;
  items: DesktopItem[];
  folders: FolderEntry[];
  totalCount: number;
  updatedAt: number;
}

export interface SearchResult extends DesktopItem {
  score: number;
  highlightFrom: number;
  highlightTo: number;
}

export interface SearchResponse {
  items: SearchResult[];
  total: number;
  query: string;
  view: string;
  category: string;
}

export interface ColorOption {
  key: string;
  color: string;
  dark: string;
}

export interface BootstrapPayload {
  snapshot: DesktopSnapshot;
  settings: Settings;
  theme: ThemeState;
  hotkeyActive: boolean;
  hotkeyError?: string;
  platform: string;
  appVersion: string;
  folderColors: ColorOption[];
  drives: DriveStatus[];
}

export interface SettingsResult {
  settings: Settings;
  theme: ThemeState;
  hotkeyActive: boolean;
  hotkeyError?: string;
}
