import test from "node:test";
import assert from "node:assert/strict";
import {
  driveItemMatchesType,
  filterDesktopResultsByType,
  mergeDriveResults,
  readyDriveLetters,
  shouldSearchDrives,
  supportsDriveSearch,
} from "../src/searchMerge.ts";

const readyC = { letter: "C", enabled: true, state: "ready" };
const readyD = { letter: "D", enabled: true, state: "ready" };
const indexingE = { letter: "E", enabled: true, state: "indexing" };
const disabledF = { letter: "F", enabled: false, state: "off" };

function desktop(overrides = {}) {
  return {
    id: "desktop:wechat",
    name: "微信",
    rawName: "微信",
    path: "C:\\Users\\me\\Desktop\\微信.lnk",
    targetPath: "C:\\Program Files\\WeChat\\WeChat.exe",
    kind: "app",
    category: "daily",
    score: 950,
    ...overrides,
  };
}

function desktopFile(overrides = {}) {
  return desktop({
    id: "desktop:notes",
    name: "笔记.md",
    path: "C:\\Users\\me\\Desktop\\笔记.md",
    targetPath: undefined,
    kind: "file",
    ext: "MD",
    category: "file",
    ...overrides,
  });
}

function desktopFolder(overrides = {}) {
  return desktop({
    id: "folder:projects",
    name: "项目资料",
    path: "C:\\Users\\me\\Desktop\\项目资料",
    targetPath: undefined,
    kind: "folder",
    ext: "DIR",
    category: "folder",
    ...overrides,
  });
}

function drive(overrides = {}) {
  return {
    id: "disk:C:\\Program Files\\WeChat\\WeChat.exe",
    name: "WeChat.exe",
    path: "C:\\Program Files\\WeChat\\WeChat.exe",
    dir: "C:\\Program Files\\WeChat",
    drive: "C",
    ext: "EXE",
    isDir: false,
    badgeColor: "#123456",
    score: 1000,
    highlightFrom: 0,
    highlightTo: 6,
    ...overrides,
  };
}

function response(items, overrides = {}) {
  return {
    items,
    total: items.length,
    query: "wechat",
    enabledDrives: ["C"],
    durationMs: 0.4,
    ...overrides,
  };
}

test("only enabled, ready drives contribute to merged search", () => {
  const drives = [readyD, indexingE, disabledF, readyC];
  assert.deepEqual(readyDriveLetters(drives), ["C", "D"]);
  assert.deepEqual(readyDriveLetters([indexingE, disabledF]), []);
});

test("drive search joins only 全部桌面 while a real query is active", () => {
  const base = { activeView: "all", group: "all", query: "wechat", drives: [readyC] };
  assert.equal(shouldSearchDrives(base), true);
  for (const type of ["app", "file", "folder"]) {
    assert.equal(supportsDriveSearch(type), true);
  }
  for (const group of ["dev", "ai", "daily", "game"]) {
    assert.equal(shouldSearchDrives({ ...base, group }), false);
  }
  assert.equal(shouldSearchDrives({ ...base, query: "   " }), false);
  assert.equal(shouldSearchDrives({ ...base, drives: [] }), false);
  assert.equal(shouldSearchDrives({ ...base, drives: [indexingE, disabledF] }), false);
  assert.equal(shouldSearchDrives({ ...base, activeView: "folder-1" }), false);
});

test("应用 blends desktop apps with indexed disk applications", () => {
  const merged = mergeDriveResults(
    [desktop()],
    response([
      drive({ id: "disk:D:\\Apps\\WeChat.exe", path: "D:\\Apps\\WeChat.exe", dir: "D:\\Apps", drive: "D", score: 1000 }),
      drive({ name: "WeChat.txt", path: "D:\\Docs\\WeChat.txt", drive: "D", ext: "TXT", score: 300 }),
    ]),
    "app"
  );
  assert.deepEqual(merged.map((item) => item.name), ["WeChat.exe", "微信"]);
  assert.equal(merged[0].category, "disk");
});

test("文件 only takes non-application drive files", () => {
  const merged = mergeDriveResults(
    [desktopFile()],
    response([
      drive({ id: "disk:exe", name: "WeChat.exe", score: 900 }),
      drive({ id: "disk:docs", name: "WeChat Notes.txt", path: "D:\\Docs\\WeChat Notes.txt", drive: "D", ext: "TXT", score: 500 }),
      drive({ id: "disk:folder", name: "WeChat", path: "C:\\Program Files\\WeChat", isDir: true, ext: "DIR", score: 800 }),
    ]),
    "file"
  );
  assert.deepEqual(merged.map((item) => item.id), ["desktop:notes", "disk:docs"]);
});

test("文件夹 only takes folders from both sources", () => {
  const merged = mergeDriveResults(
    [desktopFolder()],
    response([
      drive({ id: "disk:file", name: "WeChat.exe", score: 900 }),
      drive({ id: "disk:folder", name: "WeChat", path: "C:\\Program Files\\WeChat", isDir: true, ext: "DIR", score: 800 }),
    ]),
    "folder"
  );
  assert.deepEqual(merged.map((item) => item.id), ["folder:projects", "disk:folder"]);
});

test("type tabs filter desktop results by result kind", () => {
  const pool = [desktop(), desktopFile(), desktopFolder()];
  assert.deepEqual(filterDesktopResultsByType(pool, "app").map((i) => i.id), ["desktop:wechat"]);
  assert.deepEqual(filterDesktopResultsByType(pool, "file").map((i) => i.id), ["desktop:notes"]);
  assert.deepEqual(filterDesktopResultsByType(pool, "folder").map((i) => i.id), ["folder:projects"]);
});

test("drive item classification keeps shortcuts and installers as applications", () => {
  assert.equal(driveItemMatchesType(drive({ ext: "EXE" }), "app"), true);
  assert.equal(driveItemMatchesType(drive({ ext: "LNK" }), "app"), true);
  assert.equal(driveItemMatchesType(drive({ ext: "PDF" }), "file"), true);
  assert.equal(driveItemMatchesType(drive({ ext: "PDF" }), "app"), false);
  assert.equal(driveItemMatchesType(drive({ isDir: true, ext: "DIR" }), "folder"), true);
  assert.equal(driveItemMatchesType(drive({ isDir: true, ext: "DIR" }), "file"), false);
});

test("desktop results win duplicate paths and shortcut targets", () => {
  const samePath = drive({ id: "disk:desktop-lnk", name: "微信.lnk", path: "c:/users/me/desktop/微信.lnk", isDir: false });
  const sameTarget = drive();
  const fresh = drive({ id: "disk:notes", name: "WeChat Notes.txt", path: "D:\\Docs\\WeChat Notes.txt", drive: "D", ext: "TXT", score: 500 });
  const merged = mergeDriveResults(
    filterDesktopResultsByType([desktop(), desktopFile()], "file"),
    response([samePath, sameTarget, fresh, { ...fresh, path: "d:\\docs\\wechat notes.txt" }]),
    "file"
  );
  // Only the desktop file survives the 文件 tab, then deduplicated drive notes join it.
  assert.deepEqual(merged.map((item) => item.id), ["desktop:notes", "disk:notes"]);
});

test("specific desktop groups never receive drive matches", () => {
  const onlyDesktop = [desktop()];
  assert.equal(mergeDriveResults(onlyDesktop, null, "app"), onlyDesktop);
  assert.equal(shouldSearchDrives({ activeView: "all", group: "dev", query: "wechat", drives: [readyC] }), false);
});

test("equal scores keep desktop results first", () => {
  const otherApp = drive({ id: "disk:D:\\Apps\\WeChat.exe", path: "D:\\Apps\\WeChat.exe", dir: "D:\\Apps", drive: "D", score: 700 });
  const merged = mergeDriveResults([desktop({ score: 700 })], response([otherApp]), "app");
  assert.deepEqual(merged.map((item) => item.id), ["desktop:wechat", "disk:D:\\Apps\\WeChat.exe"]);
});

function app(overrides = {}) {
  return { fileIds: [], paths: [], installRoots: [], productKeys: [], ...overrides };
}

test("icon location exe path links a shortcut to the scanned executable", () => {
  const chromeExe = "C://Program Files//Google//Chrome//Application//chrome.exe";
  const shortcut = desktop({
    id: "desktop:chrome",
    name: "Google Chrome",
    path: "C://Users//me//Desktop//Google Chrome.lnk",
    targetPath: "C://Program Files//Google//Chrome//Application//chrome_proxy.exe",
    app: app({
      paths: [chromeExe],
      installRoots: ["c://program files//google//chrome//application"],
    }),
  });
  const diskChrome = drive({
    id: "disk:chrome-exe",
    name: "Chrome.exe",
    path: chromeExe,
    ext: "EXE",
    score: 900,
    app: app({
      paths: ["c://program files//google//chrome//application//chrome.exe"],
      installRoots: ["c://program files//google//chrome//application"],
    }),
  });
  const merged = mergeDriveResults([shortcut], response([diskChrome]), "app");
  assert.deepEqual(merged.map((item) => item.id), ["desktop:chrome"]);
});

test("file ID matches the same executable through hard links and junctions", () => {
  const shortcut = desktop({
    id: "desktop:wechat",
    app: app({ fileIds: ["1F37DDA2:0005000000284104"], paths: ["c://users//me//desktop//wechat.lnk"] }),
  });
  const disk = drive({
    id: "disk:wechat-copy",
    name: "WeChat.exe",
    path: "D://Links//WeChat.exe",
    drive: "D",
    score: 900,
    app: app({ fileIds: ["1f37dda2:0005000000284104"], paths: ["d://links//wechat.exe"] }),
  });
  const merged = mergeDriveResults([shortcut], response([disk]), "app");
  assert.deepEqual(merged.map((item) => item.id), ["desktop:wechat"]);
});

test("PE product identity merges renamed executables without shared paths", () => {
  const shortcut = desktop({
    id: "desktop:code",
    name: "Visual Studio Code",
    targetPath: "C://Apps//vscode//Code.exe",
    app: app({
      paths: ["c://apps//vscode//code.exe"],
      installRoots: ["c://apps//vscode"],
      productKeys: ["microsoft corporation|visual studio code"],
    }),
  });
  const disk = drive({
    id: "disk:code-portable",
    name: "Code.exe",
    path: "D://Portable//VSCode//code.exe",
    drive: "D",
    score: 900,
    app: app({
      paths: ["d://portable//vscode//code.exe"],
      installRoots: ["d://portable//vscode"],
      productKeys: ["microsoft corporation|visual studio code"],
    }),
  });
  const merged = mergeDriveResults([shortcut], response([disk]), "app");
  assert.deepEqual(merged.map((item) => item.id), ["desktop:code"]);
});

test("same install root suppresses duplicate family unless product keys prove different apps", () => {
  const discord = desktop({
    id: "desktop:discord",
    name: "Discord",
    targetPath: "C://Users//me//AppData//Local//Discord//app-1.0.9//Discord.exe",
    app: app({
      installRoots: ["c://users//me//appdata//local//discord"],
      paths: ["c://users//me//appdata//local//discord//app-1.0.9//discord.exe"],
    }),
  });
  const oldDiscord = drive({
    id: "disk:discord-old",
    name: "Discord.exe",
    path: "C://Users//me//AppData//Local//Discord//app-1.0.8//Discord.exe",
    score: 900,
    app: app({ installRoots: ["c://users//me//appdata//local//discord"] }),
  });
  assert.deepEqual(
    mergeDriveResults([discord], response([oldDiscord]), "app").map((item) => item.id),
    ["desktop:discord"]
  );

  const word = desktop({
    id: "desktop:word",
    name: "Word",
    targetPath: "C://Program Files//Microsoft Office//root//Office16//WINWORD.EXE",
    app: app({
      installRoots: ["c://program files//microsoft office//root//office16"],
      productKeys: ["microsoft corporation|microsoft office word"],
    }),
  });
  const excel = drive({
    id: "disk:excel",
    name: "EXCEL.EXE",
    path: "C://Program Files//Microsoft Office//root//Office16//EXCEL.EXE",
    score: 900,
    app: app({
      installRoots: ["c://program files//microsoft office//root//office16"],
      productKeys: ["microsoft corporation|microsoft office excel"],
    }),
  });
  assert.deepEqual(
    mergeDriveResults([word], response([excel]), "app").map((item) => item.id),
    ["desktop:word", "disk:excel"]
  );
});

test("helper executables are hidden from the 应用 tab", () => {
  const helper = drive({
    id: "disk:unins",
    name: "unins000.exe",
    path: "C://Program Files//WeChat//unins000.exe",
    score: 900,
    helper: true,
  });
  const normal = drive({
    id: "disk:wechat-exe",
    name: "WeChat.exe",
    path: "C://Program Files//WeChat//WeChat.exe",
    score: 800,
  });
  const merged = mergeDriveResults([], response([helper, normal]), "app");
  assert.deepEqual(merged.map((item) => item.id), ["disk:wechat-exe"]);
});

test("disk-only duplicate families collapse to one primary executable", () => {
  const first = drive({
    id: "disk:app-main",
    name: "App.exe",
    path: "D://Apps//Foo//App.exe",
    drive: "D",
    score: 900,
    app: app({
      installRoots: ["d://apps//foo"],
      productKeys: ["foo inc|foo app"],
      paths: ["d://apps//foo//app.exe"],
    }),
  });
  const second = drive({
    id: "disk:app-other",
    name: "AppOther.exe",
    path: "D://Apps//Foo//AppOther.exe",
    drive: "D",
    score: 800,
    app: app({
      installRoots: ["d://apps//foo"],
      productKeys: ["foo inc|foo app"],
      paths: ["d://apps//foo//appother.exe"],
    }),
  });
  const merged = mergeDriveResults([], response([first, second]), "app");
  assert.deepEqual(merged.map((item) => item.id), ["disk:app-main"]);
});

test("shared portable folder root alone does not merge unrelated apps", () => {
  const desktopA = desktop({
    id: "desktop:toolA",
    name: "Tool A",
    path: "C://Users//me//Desktop//Tool A.lnk",
    targetPath: "D://Tools//toolA.exe",
    app: app({ paths: ["d://tools//toola.exe"], installRoots: ["d://tools"] }),
  });
  const diskB = drive({
    id: "disk:toolB",
    name: "toolB.exe",
    path: "D://Tools//toolB.exe",
    dir: "D://Tools",
    drive: "D",
    score: 900,
    app: app({ paths: ["d://tools//toolb.exe"], installRoots: ["d://tools"] }),
  });
  const merged = mergeDriveResults([desktopA], response([diskB]), "app");
  assert.deepEqual(merged.map((item) => item.id), ["desktop:toolA", "disk:toolB"]);
});

test("same install root plus same exe base merges version folders without product keys", () => {
  const desktopA = desktop({
    id: "desktop:toolA",
    name: "Tool A",
    path: "C://Users//me//Desktop//Tool A.lnk",
    targetPath: "D://Apps//ToolA//app-2.0.0//toola.exe",
    app: app({ paths: ["d://apps//toola//app-2.0.0//toola.exe"], installRoots: ["d://apps//toola"] }),
  });
  const oldDisk = drive({
    id: "disk:toolA-old",
    name: "toola.exe",
    path: "D://Apps//ToolA//app-1.9.0//toola.exe",
    dir: "D://Apps//ToolA//app-1.9.0",
    drive: "D",
    score: 900,
    app: app({ installRoots: ["d://apps//toola"] }),
  });
  const merged = mergeDriveResults([desktopA], response([oldDisk]), "app");
  assert.deepEqual(merged.map((item) => item.id), ["desktop:toolA"]);
});

test("disk-only cluster keeps unrelated portable apps that share a folder", () => {
  const a = drive({
    id: "disk:toolA",
    name: "toolA.exe",
    path: "D://Tools//toolA.exe",
    dir: "D://Tools",
    drive: "D",
    score: 900,
    app: app({ paths: ["d://tools//toola.exe"], installRoots: ["d://tools"] }),
  });
  const b = drive({
    id: "disk:toolB",
    name: "toolB.exe",
    path: "D://Tools//toolB.exe",
    dir: "D://Tools",
    drive: "D",
    score: 800,
    app: app({ paths: ["d://tools//toolb.exe"], installRoots: ["d://tools"] }),
  });
  const merged = mergeDriveResults([], response([a, b]), "app");
  assert.deepEqual(merged.map((item) => item.id), ["disk:toolA", "disk:toolB"]);
});

test("disk-only cluster collapses same-name copies across version folders in one root", () => {
  const current = drive({
    id: "disk:foo-new",
    name: "foo.exe",
    path: "D://Apps//Foo//app-2.0//foo.exe",
    dir: "D://Apps//Foo//app-2.0",
    drive: "D",
    score: 900,
    app: app({ paths: ["d://apps//foo//app-2.0//foo.exe"], installRoots: ["d://apps//foo"] }),
  });
  const old = drive({
    id: "disk:foo-old",
    name: "foo.exe",
    path: "D://Apps//Foo//app-1.0//foo.exe",
    dir: "D://Apps//Foo//app-1.0",
    drive: "D",
    score: 800,
    app: app({ paths: ["d://apps//foo//app-1.0//foo.exe"], installRoots: ["d://apps//foo"] }),
  });
  const merged = mergeDriveResults([], response([current, old]), "app");
  assert.deepEqual(merged.map((item) => item.id), ["disk:foo-new"]);
});

test("disk scripts and internet shortcuts stay in 文件 tab", () => {
  for (const ext of ["BAT", "CMD", "PS1", "URL"]) {
    assert.equal(driveItemMatchesType(drive({ ext }), "app"), false);
    assert.equal(driveItemMatchesType(drive({ ext }), "file"), true);
  }
  for (const ext of ["EXE", "MSI", "LNK", "APPREF-MS", "APPX", "MSIX"]) {
    assert.equal(driveItemMatchesType(drive({ ext }), "app"), true);
  }
});

test("repeated path separators are normalized before dedupe", () => {
  const messy = drive({
    id: "disk:notes-dupe",
    name: "笔记.md",
    ext: "MD",
    path: "C:////Users////me////Desktop////笔记.md",
    score: 500,
  });
  const merged = mergeDriveResults([desktopFile()], response([messy]), "file");
  assert.deepEqual(merged.map((item) => item.id), ["desktop:notes"]);
});
