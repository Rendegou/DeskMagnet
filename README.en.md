<p align="center"><img src="resources/icon.png" width="76" alt=""></p>
<h1 align="center">DeskMagnet</h1>
<p align="center"><a href="README.md">简体中文</a> · English</p>

<p align="center">Press <kbd>Alt</kbd> + <kbd>Space</kbd> to find Windows desktop apps and files by name or pinyin initials.</p>
<p align="center">
  <a href="https://github.com/Rendegou/DeskMagnet/releases/latest">Download stable</a> ·
  <a href="https://github.com/Rendegou/DeskMagnet/releases">All releases</a> ·
  <a href="https://github.com/Rendegou/DeskMagnet/actions/workflows/windows.yml">Windows builds</a> ·
  <a href="LICENSE">MIT</a>
</p>

Pin favorite apps and give folders a color, short label or emoji. Organizing tiles changes their layout in DeskMagnet and leaves the original files in place.

## Get started

1. Use Windows x64 with the WebView2 Runtime. Download the installer from [Releases](https://github.com/Rendegou/DeskMagnet/releases), or extract the entire portable ZIP and run `DeskMagnet.exe`. Both editions share your Windows user settings.
2. Click an empty spot on the desktop and press **Alt + Space**. The shortcut is desktop-only by default. You can enable a global shortcut in Preferences or open the panel from the system tray.
3. Press **/** to search. Try `wx` for 微信 or `java pdf` to combine keywords. Use **↑ / ↓** to select, **Enter** to open and **Esc** to go back or hide the panel.
4. Right-click a tile to pin, categorize or locate it in Explorer. New items appear in the inbox.

## Language and updates

Starting with **v1.1.0-beta.1**, open **偏好设置 → 语言与更新** and select **English**. The panel and tray menu switch immediately. File names and custom labels stay the same. Users of v1.0.0 need to install an update-capable build manually first.

![Language and updates with sample release data](docs/updates-en.png)

*The screenshot uses sample release notes, version and size. See Releases for available builds.*

DeskMagnet checks GitHub at startup unless you disable automatic checks. Stable builds follow stable releases. Beta builds also check prereleases. Select **Download Update** to download in the background, then **Restart & Install** after verification. Updates require a writable application folder and replace only `DeskMagnet.exe`.

The installer and executable are unsigned. For manual downloads, compare `Get-FileHash -Algorithm SHA256 filename` with the release’s `SHA256SUMS.txt`. In-app updates check the ZIP size and SHA-256 against GitHub release metadata before installation.

## Desktop and data

- Search covers your desktop, the optional public desktop and direct children of desktop folders. Search by pinyin, initials, extension or multiple terms.
- Settings and organization data live in `settings.json` and `meta.json` in the app data directory. The icon cache service listens on loopback.
- **Move to Recycle Bin affects real files. Empty Recycle Bin permanently removes other items in the Windows Recycle Bin too.**
- Hiding desktop icons is off by default. If a crash leaves icons hidden, right-click the desktop and choose **View → Show desktop icons**.

## Build on Windows

Use PowerShell 7, the Go version in [go.mod](go.mod), Node.js 22 and pnpm 10.6.5. The first build downloads dependencies and NSIS if needed.

```powershell
pnpm install --frozen-lockfile
go mod download
go test -count=1 ./...
pnpm run dev
```

Stop the development process before packaging.

```powershell
pnpm run build
./scripts/package-windows.ps1
```

MyGo generates TypeScript bindings, checks types and builds the frontend and Windows app in `build/windows-amd64/`. The packaging script puts the installer, portable ZIP and checksums in `artifacts/`. Browser preview mode uses empty desktop data.

[GitHub Actions](.github/workflows/windows.yml) stores build artifacts without publishing a release. To distribute updates, tag the matching version as `v<version>` and attach `DeskMagnet-<version>-windows-amd64.zip` from the packaging script. Use `## 简体中文` and `## English` headings for bilingual release notes.

## Credits and license

Maintained by [Rendegou](https://github.com/Rendegou) with assistance from Google Antigravity, Gemini and OpenAI Codex. Released under the [MIT license](LICENSE). Some line icons come from [Kubai Icons](https://icons.kubai.design/zh/license/). See [NOTICES.txt](resources/NOTICES.txt) for third-party credits.
