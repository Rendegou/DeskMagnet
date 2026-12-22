/// <reference types="vite/client" />
import "./styles/updates.css";
import template from "./updates.html?raw";
import { Desk, type UpdateInfo } from "./mygo";
import type { Settings } from "./types";
import { isMyGo } from "mygo-runtime";

let info: UpdateInfo | undefined;
let phase:
  | "idle"
  | "checking"
  | "available"
  | "latest"
  | "failed"
  | "downloading"
  | "ready"
  | "installing" = "idle";
let bytes = 0;
let redraw = () => {};
let notify = (_zh: string, _en: string) => {};

export async function checkUpdate() {
  if (!["available", "idle", "latest", "failed"].includes(phase)) return;
  phase = "checking";
  redraw();
  try {
    if (!isMyGo()) throw new Error("Native only");
    info = await Desk.checkUpdate();
    phase = info.version ? "available" : "latest";
  } catch {
    phase = "failed";
    info = undefined;
  }
  document.documentElement.toggleAttribute("data-update-available", !!info?.version);
  redraw();
}

async function action() {
  if (phase === "ready") {
    phase = "installing";
    redraw();
    try {
      await Desk.installUpdate();
    } catch {
      phase = "available";
      notify(
        "安装失败，请重新下载或手动安装",
        "Installation failed. Download again or install manually.",
      );
      redraw();
    }
    return;
  }
  if (phase !== "available" || !info) return checkUpdate();
  phase = "downloading";
  bytes = 0;
  redraw();
  let polling = false;
  const timer = window.setInterval(async () => {
    if (polling) return;
    polling = true;
    try {
      const n = await Desk.updateProgress();
      if (phase === "downloading") {
        bytes = n;
        redraw();
      }
    } catch {
      /* The download result is authoritative. */
    } finally {
      polling = false;
    }
  }, 250);
  try {
    await Desk.downloadUpdate(info.version);
    bytes = info.size;
    phase = "ready";
  } catch {
    phase = "available";
    notify(
      "下载或校验失败，请检查网络和目录写入权限",
      "Download or verification failed. Check your connection and folder permissions.",
    );
  } finally {
    clearInterval(timer);
    redraw();
  }
}

export function renderUpdates(
  host: HTMLElement,
  settings: Settings,
  version: string,
  save: (s: Settings) => Promise<void>,
  toast: (text: string) => void,
) {
  if (!host.querySelector(".updates")) {
    host.innerHTML = '<div class="updates">' + template + "</div>";
    const logo = host.querySelector(".dm-logo-trigger")!;
    logo.addEventListener("click", () => {
      logo.classList.add("is-popping");
      setTimeout(() => logo.classList.remove("is-popping"), 340);
    });
  }
  const root = host.querySelector<HTMLElement>(".updates")!;
  const el = (selector: string) => root.querySelector<HTMLElement>(selector)!;
  const tr = (zh: string, en: string) => (settings.language === "en" ? en : zh);
  notify = (zh, en) => toast(tr(zh, en));
  const text = (selector: string, value: string) => {
    const node = el(selector);
    if (node.textContent !== value) node.textContent = value;
  };
  text('[data-i18n="langTitle"]', tr("界面语言", "Interface Language"));
  text(
    '[data-i18n="langDesc"]',
    tr(
      "切换后立即生效，文件名和自定义分类保持原样。",
      "Applies immediately. File names and custom categories stay the same.",
    ),
  );
  text('[data-i18n="autoCheckTitle"]', tr("自动检查更新", "Check for Updates Automatically"));
  text(
    '[data-i18n="autoCheckDesc"]',
    tr("启动时检查新版本，下载前先询问。", "Check on startup and ask before downloading."),
  );
  text('[data-i18n="btnCheckUpdate"]', tr("检查更新", "Check Updates"));
  text(".version-meta span:last-child", "DeskMagnet v" + version + " · Windows x64");
  el("#langSegTop").setAttribute("aria-label", tr("界面语言", "Interface Language"));
  const toggle = el(".m3-switch");
  toggle.classList.toggle("is-on", settings.autoCheck);
  toggle.setAttribute("aria-checked", String(settings.autoCheck));
  toggle.setAttribute("aria-label", tr("自动检查更新", "Check automatically"));
  toggle.onclick = () => void save({ ...settings, autoCheck: !settings.autoCheck });
  for (const button of root.querySelectorAll<HTMLButtonElement>("[data-lang]")) {
    const language = button.dataset.lang as Settings["language"];
    const active = language === settings.language;
    button.classList.toggle("is-active", active);
    button.setAttribute("role", "radio");
    button.setAttribute("aria-checked", String(active));
    button.onclick = () => {
      if (!active) void save({ ...settings, language });
    };
    if (active) {
      const thumb = el("#langSegTopThumb");
      thumb.style.width = button.offsetWidth + "px";
      thumb.style.transform = "translateX(" + button.offsetLeft + "px)";
    }
  }
  const check = el("#checkUpdateBtn") as HTMLButtonElement;
  const download = el("#downloadUpdateBtn") as HTMLButtonElement;
  const icon = download.querySelector("svg")!;
  const original = icon.dataset.download ?? icon.innerHTML;
  icon.dataset.download = original;
  check.onclick = () => void checkUpdate();
  download.onclick = () => void action();
  redraw = () => {
    if (!root.isConnected) return;
    const ready = phase === "ready" || phase === "installing";
    const loading = phase === "downloading";
    const busy = loading || phase === "checking" || phase === "installing";
    const status = info?.version
      ? tr("发现新版本", "Update Available")
      : phase === "checking"
        ? tr("正在检查…", "Checking…")
        : phase === "latest"
          ? tr("已是最新版本", "Up to date")
          : phase === "failed"
            ? tr("检查失败", "Check failed")
            : tr("当前版本", "Current version");
    text(".hero-subtag", status);
    text(".hero-version", info?.version || version);
    text(".hero-badge", (info?.version || version).includes("-") ? "DESKMAGNET · BETA" : "DESKMAGNET");
    const sections = info?.notes?.split(/^##\s+(简体中文|English)\s*$/m);
    const index = sections?.indexOf(tr("简体中文", "English")) ?? -1;
    const rawNotes = index >= 0 ? sections?.[index + 1] : info?.notes;
    const notes = rawNotes
      ?.replace(/^#+.*$/gm, "")
      .replace(/^[-* ]+/gm, "")
      .trim();
    text(
      ".hero-summary",
      notes ||
        (phase === "failed"
          ? tr("无法获取版本信息，请稍后重试。", "Could not fetch releases. Please try again.")
          : tr("通过 GitHub Releases 获取 Windows 版本。", "Windows releases are provided by GitHub.")),
    );
    el(".hero-summary").title = notes || "";
    const size = info?.size || 0;
    const mb = (n: number) => (n / 1048576).toFixed(1) + " MB";
    text(
      "#pkgTitle",
      size
        ? (ready ? tr("更新包已就绪", "Update ready") : tr("更新包", "Update Package")) +
            " · " +
            mb(size)
        : "DeskMagnet · Windows x64",
    );
    text(
      "#pkgDesc",
      ready
        ? tr(
            "校验通过，点击右侧按钮立即重启并完成安装。",
            "Verified. Restart DeskMagnet to finish installing.",
          )
        : size
          ? tr(
              "下载期间可继续使用，重启 DeskMagnet 后生效。",
              "Keep working during download. Restart to apply.",
            )
          : status,
    );
    check.classList.toggle("is-spinning", phase === "checking");
    check.disabled = busy || ready;
    el(".hero-action-bar").hidden = !size;
    el(".hero-card").classList.toggle("no-package", !size);
    download.disabled = busy;
    download.className = "btn-pill " + (ready ? "btn-success" : loading ? "btn-tonal" : "btn-primary");
    if (icon.dataset.ready !== String(ready)) {
      icon.innerHTML = ready ? '<polyline points="20 6 9 17 4 12"/>' : original;
      icon.dataset.ready = String(ready);
    }
    icon.style.display = loading ? "none" : "";
    text(
      "#downloadUpdateBtn span",
      phase === "installing"
        ? tr("正在重启…", "Restarting…")
        : ready
          ? tr("立即重启安装", "Restart & Install")
          : loading
            ? tr("正在下载...", "Downloading…")
            : size
              ? tr("下载更新", "Download Update")
              : phase === "checking"
                ? status
                : tr("检查更新", "Check Updates"),
    );
    const pct = size ? Math.min(100, Math.floor((bytes * 100) / size)) : 0;
    el("#downloadProgressWrap").classList.toggle("is-open", loading || ready);
    el("#downloadProgressFill").classList.toggle("is-done", ready);
    el("#downloadProgressFill").style.width = pct + "%";
    text("#downloadProgressText", mb(bytes) + " / " + mb(size));
    text("#downloadProgressPct", pct + "%");
  };
  redraw();
}
