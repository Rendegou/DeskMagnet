import { isMyGo } from "mygo-runtime";
import { Desk, events } from "./mygo";
import {
  previewDriveStatuses,
  previewListDirectory,
  previewRenameFolder,
  previewSearch,
  previewSearchDrives,
  previewSetDriveEnabled,
  previewSnapshot,
} from "./preview";
import type {
  BootstrapPayload,
  DesktopSnapshot,
  DirectoryListing,
  DriveSearchResponse,
  DriveStatus,
  SearchResponse,
  Settings,
  SettingsResult,
  ThemeState,
} from "./types";

const FALLBACK_SETTINGS: Settings = {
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
};

function createPreviewBootstrap(): BootstrapPayload {
  const dark = window.matchMedia?.("(prefers-color-scheme: dark)").matches ?? false;
  return {
    snapshot: previewSnapshot(),
    settings: { ...FALLBACK_SETTINGS },
    theme: { mode: "system", resolved: dark ? "dark" : "light" },
    hotkeyActive: true,
    platform: "windows",
    appVersion: "1.1.4",
    folderColors: [],
    drives: previewDriveStatuses(),
  };
}

export const deskApi = {
  isNative(): boolean {
    return isMyGo();
  },

  async getBootstrap(): Promise<BootstrapPayload> {
    if (!isMyGo()) return createPreviewBootstrap();
    return (await Desk.getBootstrap()) as unknown as BootstrapPayload;
  },

  async refresh(): Promise<DesktopSnapshot> {
    if (!isMyGo()) return previewSnapshot();
    return (await Desk.refresh()) as unknown as DesktopSnapshot;
  },

  async search(view: string, category: string, query: string): Promise<SearchResponse> {
    if (!isMyGo()) {
      return previewSearch(view, category, query);
    }
    return (await Desk.search(view, category, query)) as unknown as SearchResponse;
  },

  async launchItem(id: string): Promise<void> {
    if (!isMyGo()) return;
    return Desk.launchItem(id);
  },

  async openFolderInExplorer(id: string): Promise<void> {
    if (!isMyGo()) return;
    return Desk.openFolderInExplorer(id);
  },

  async listDirectory(path: string): Promise<DirectoryListing> {
    if (!isMyGo()) return previewListDirectory(path);
    return (await Desk.listDirectory(path)) as unknown as DirectoryListing;
  },

  async renameFolder(path: string, newName: string): Promise<string> {
    if (!isMyGo()) return previewRenameFolder(path, newName);
    return (await Desk.renameFolder(path, newName)) as unknown as string;
  },

  async openSystem(kind: "pc" | "explorer" | "recycle"): Promise<void> {
    if (!isMyGo()) return;
    return Desk.openSystem(kind);
  },

  async runSystemAction(action: string): Promise<void> {
    if (!isMyGo()) return;
    return Desk.runSystemAction(action);
  },

  async getRecycleBinInfo(): Promise<{ items: number; bytes: number }> {
    if (!isMyGo()) return { items: 0, bytes: 0 };
    return Desk.getRecycleBinInfo();
  },

  async emptyRecycleBin(): Promise<boolean> {
    if (!isMyGo()) return false;
    return Desk.emptyRecycleBin();
  },

  async revealItem(id: string): Promise<void> {
    if (!isMyGo()) return;
    return Desk.revealItem(id);
  },

  async hidePanel(): Promise<void> {
    if (!isMyGo()) return;
    return Desk.hidePanel();
  },

  async resetPosition(): Promise<void> {
    if (!isMyGo()) return;
    return Desk.resetPosition();
  },

  async showContextMenu(id: string, isFolder: boolean): Promise<void> {
    if (!isMyGo()) return;
    return Desk.showContextMenu(id, isFolder);
  },

  async updateSettings(next: Settings): Promise<SettingsResult> {
    if (!isMyGo()) {
      const resolved =
        next.theme === "dark"
          ? "dark"
          : next.theme === "light"
          ? "light"
          : window.matchMedia("(prefers-color-scheme: dark)").matches
          ? "dark"
          : "light";
      return {
        settings: next,
        theme: { mode: next.theme, resolved },
        hotkeyActive: true,
      };
    }
    return (await Desk.updateSettings(next)) as unknown as SettingsResult;
  },

  async setHotkeyRecording(active: boolean): Promise<void> {
    if (!isMyGo()) return;
    return Desk.setHotkeyRecording(active);
  },

  async setRailExpanded(expanded: boolean): Promise<void> {
    if (!isMyGo()) return;
    return Desk.setRailExpanded(expanded);
  },

  async dismissNewItems(ids: string[]): Promise<void> {
    if (!isMyGo()) return;
    return Desk.dismissNewItems(ids);
  },

  async organizeNewItem(id: string, category: string, pin: boolean): Promise<void> {
    if (!isMyGo()) return;
    return Desk.organizeNewItem(id, category, pin);
  },

  async visitFolder(id: string): Promise<void> {
    if (!isMyGo()) return;
    return Desk.visitFolder(id);
  },

  async setFolderStyle(id: string, badge: string, color: string): Promise<void> {
    if (!isMyGo()) return;
    return Desk.setFolderStyle(id, badge, color);
  },

  async togglePin(id: string): Promise<boolean> {
    if (!isMyGo()) return false;
    return Desk.togglePin(id);
  },

  async setItemCategory(id: string, cat: string): Promise<void> {
    if (!isMyGo()) return;
    return Desk.setItemCategory(id, cat);
  },

  async copyPath(id: string): Promise<void> {
    if (!isMyGo()) return;
    return Desk.copyPath(id);
  },

  async trashItem(id: string): Promise<boolean> {
    if (!isMyGo()) return false;
    return Desk.trashItem(id);
  },

  async quit(): Promise<void> {
    if (!isMyGo()) return;
    return Desk.quit();
  },

  async getDriveStatuses(): Promise<DriveStatus[]> {
    if (!isMyGo()) return previewDriveStatuses();
    return (await Desk.getDriveStatuses()) as unknown as DriveStatus[];
  },

  async setDriveEnabled(letter: string, enabled: boolean): Promise<DriveStatus[]> {
    if (!isMyGo()) return previewSetDriveEnabled(letter, enabled);
    return (await Desk.setDriveEnabled(letter, enabled)) as unknown as DriveStatus[];
  },

  async rebuildDriveIndex(letter: string): Promise<void> {
    if (!isMyGo()) return;
    return Desk.rebuildDriveIndex(letter);
  },

  async searchDrives(query: string, limit = 100, enrich = true): Promise<DriveSearchResponse> {
    if (!isMyGo()) {
      return previewSearchDrives(query, limit);
    }
    return (await Desk.searchDrives(query, limit, enrich)) as unknown as DriveSearchResponse;
  },

  async openPath(path: string): Promise<void> {
    if (!isMyGo()) return;
    return Desk.openPath(path);
  },

  async revealPath(path: string): Promise<void> {
    if (!isMyGo()) return;
    return Desk.revealPath(path);
  },

  async copyRawPath(path: string): Promise<void> {
    if (!isMyGo()) return;
    return Desk.copyRawPath(path);
  },

  onDriveIndexUpdated(fn: (drives: DriveStatus[]) => void): () => void {
    if (!isMyGo()) return () => {};
    return events.drivesUpdated.on((d) => fn(d as unknown as DriveStatus[]));
  },

  onDesktopUpdated(fn: (snap: DesktopSnapshot) => void): () => void {
    if (!isMyGo()) return () => {};
    return events.desktopUpdated.on((s) => fn(s as unknown as DesktopSnapshot));
  },

  onPanelVisibility(fn: (open: boolean) => void): () => void {
    if (!isMyGo()) return () => {};
    return events.panelVisibility.on(fn);
  },

  onThemeChanged(fn: (theme: ThemeState) => void): () => void {
    if (!isMyGo()) return () => {};
    return events.themeChanged.on((t) => fn(t as unknown as ThemeState));
  },

  onSettingsChanged(fn: (settings: Settings) => void): () => void {
    if (!isMyGo()) return () => {};
    return events.settingsChanged.on((s) => fn(s as unknown as Settings));
  },

  onToast(fn: (msg: string) => void): () => void {
    if (!isMyGo()) return () => {};
    return events.appToast.on(fn);
  },

  onEditFolderStyle(fn: (folderId: string) => void): () => void {
    if (!isMyGo()) return () => {};
    return events.folderEditStyle.on(fn);
  },
};
