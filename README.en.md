<div align="center">

<img src="resources/icon.png" width="84" alt="DeskMagnet Logo">

# DeskMagnet

**A zero-scrollbar, matte floating-island launcher for your Windows desktop**

[简体中文](README.md) · English

<p>
  <a href="https://github.com/Rendegou/DeskMagnet/releases/latest"><img src="https://img.shields.io/github/v/release/Rendegou/DeskMagnet?style=for-the-badge&color=3B82F6&label=Release" alt="Latest Release"></a>
  <a href="https://github.com/Rendegou/DeskMagnet/actions/workflows/windows.yml"><img src="https://img.shields.io/github/actions/workflow/status/Rendegou/DeskMagnet/windows.yml?style=for-the-badge&label=Windows%20CI" alt="Windows Build"></a>
  <img src="https://img.shields.io/badge/Windows-10%20%2F%2011%20x64-1D2129?style=for-the-badge" alt="Windows x64">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-10B981?style=for-the-badge" alt="MIT License"></a>
</p>

<p>
  Pure-Go Direct3D 11 GPU-native UI · Zero WebView2 · Toggle with <kbd>Alt</kbd> + <kbd>Space</kbd> · Bilingual alias & syllable-aligned search · Opt-in zero-GC <code>mmap</code> drive index · 256×256 3D die-cut stickers
</p>

<p>
  <a href="https://github.com/Rendegou/DeskMagnet/releases/latest"><strong>Download for Windows x64</strong></a> ·
  <a href="https://github.com/Rendegou/DeskMagnet/releases">All Releases</a> ·
  <a href="#get-started">Get Started</a> ·
  <a href="#keyboard-shortcuts">Shortcuts</a>
</p>

<br>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/hero-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/hero-light.png">
  <img src="docs/hero-dark.png" alt="DeskMagnet Floating Island" width="100%">
</picture>

<sub>Automatically adapts to your GitHub Light or Dark theme · Pure matte neutral palette with zero-scrollbar 5×4 spatial pagination</sub>

</div>

<br>

## Visual Tour

<table>
  <tr>
    <td width="50%" align="center">
      <img src="docs/feature-search.png" alt="Bilingual Alias and Syllable-Aligned Search" width="100%">
      <br>
      <strong>Bilingual Alias & Syllable-Aligned Search</strong>
      <br>
      <sub>Find English Steam games with Chinese aliases or pinyin initials with zero cross-syllable noise</sub>
    </td>
    <td width="50%" align="center">
      <img src="docs/feature-customize.png" alt="3D Enamel Palette and Folder Sticker Customizer" width="100%">
      <br>
      <strong>12-Color 3D Enamel Palette & Folder Stickers</strong>
      <br>
      <sub>Continuous matte hue slider, emoji or 2-char badges, and automatic frecency sorting</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="docs/hero-light.png" alt="Matte Light Theme" width="100%">
      <br>
      <strong>Light, Dark & Follow Windows</strong>
      <br>
      <sub>Crisp native ClearType text and 256×256 HiDPI 3D die-cut fridge-magnet icons</sub>
    </td>
    <td width="50%" align="center">
      <img src="docs/hero-dark.png" alt="Matte Dark Theme" width="100%">
      <br>
      <strong>Clean Wallpaper, Non-Destructive by Design</strong>
      <br>
      <sub>Original files and desktop icon coordinates stay untouched and restore on exit or uninstall</sub>
    </td>
  </tr>
</table>

<br>

## Highlights

| Feature | Details |
| :--- | :--- |
| **Pure-Go Direct3D 11 GPU UI** | Single-process native GPU rendering with zero WebView2 runtime, in-memory DirectWrite WOFF2 font unpacking (Inter + Noto Sans SC), magnetic tag drag reordering, FLIP tile glides, page slide transitions, and Kubai hover micro-animations. |
| **Non-Destructive Indexing** | Read-only index of your Desktop, optional Public Desktop, and direct children of top-level folders. Pins, categories, and custom stickers live in `%AppData%\DeskMagnet\`. |
| **Smart Bilingual Search** | Search by English name, Chinese characters, full pinyin, initials, extensions, or multi-term queries (e.g. `wx`, `java pdf`), backed by Steam AppID aliases and `.lnk` descriptions. |
| **Game-Aware Hotkeys** | One customizable shortcut toggles open/close in Desktop-only or Global mode. Global mode uses Win32 `RegisterHotKey` + foreground hooks so it works over elevated windows like Task Manager while automatically passing keys through to fullscreen games. |
| **256×256 HiDPI Stickers** | Pre-bakes 256×256 white-bordered 3D magnet stickers (auto-stripping hollow Explorer boxes around legacy small icons), or switch to crisp Native icons anytime. |
| **Zero-Scrollbar Workspace** | 5×4 paged grid with wheel, keyboard, and capsule navigation, a compact two-row inbox for newly added desktop items, and right-click system tools for This PC, Explorer, and Recycle Bin with layered 3D hover motion. |
| **Opt-In `mmap` Drive Index** | Off by default for zero overhead and zero admin/UAC required. Enable `C:` / `D:` per drive under **Preferences → Drives** for a disk-backed `mmap` index with live subtree watching. Once ready, indexed matches blend directly into desktop search results, and hiding trims working set memory automatically. |
| **Bilingual & In-App Updates** | Instant **简体中文 / English** switching across the UI and tray menu, plus SHA-256 verified background updates straight from GitHub Releases (including seamless 1-click upgrade from v1.1.4). |

<br>

## Get Started

1. Download `deskmagnet-setup-<version>-amd64.exe` from [Releases](https://github.com/Rendegou/DeskMagnet/releases/latest), or extract `DeskMagnet-<version>-windows-amd64.zip` and run `DeskMagnet.exe` (**Windows 10 / 11 x64**, zero WebView2 required).
2. Click an empty area on the desktop and press **Alt + Space** (desktop-only by default; switch to Global mode or customize the shortcut under **Preferences → General**).
3. Start typing or press **/** to search immediately. Right-click any tile, folder, or bottom-left system entry for quick actions.

> **Windows SmartScreen Notice**
>
> Release binaries are unsigned. If Windows shows “Windows protected your PC”, click **More info → Run anyway**. Every release includes public [GitHub Actions](.github/workflows/windows.yml) builds and `SHA256SUMS.txt` so you can verify downloads with `Get-FileHash -Algorithm SHA256 <file>`.

<br>

## Keyboard Shortcuts

| Shortcut | Action |
| :--- | :--- |
| <kbd>Alt</kbd> + <kbd>Space</kbd> | Show / hide the DeskMagnet floating island (customizable) |
| <kbd>/</kbd> | Focus the search bar |
| <kbd>Tab</kbd> | Expand / collapse the left frecency folder rail |
| <kbd>↑</kbd> / <kbd>↓</kbd> | Move selection through results on the current page |
| <kbd>Enter</kbd> | Launch the selected item or enter the selected folder |
| <kbd>←</kbd> / <kbd>→</kbd> / <kbd>PageUp</kbd> / <kbd>PageDown</kbd> / Wheel | Flip pages in the main grid |
| <kbd>Esc</kbd> | Close menu → clear search → return to Desktop → hide panel |
| Double-click header area | Reset window position back to top-center |

<br>

## Privacy & Safety

- **Fully Local** — DeskMagnet only contacts GitHub Releases when checking for updates (which can be disabled). No telemetry or file lists ever leave your PC.
- **Confirmed File Actions** — **Move to Recycle Bin** and **Empty Recycle Bin** prompt before acting on real Windows files (emptying removes other items in the Windows Recycle Bin as well).
- **Safe Icon Hiding Fallback** — Hiding desktop icons is off by default. If an unexpected power loss leaves desktop icons hidden, right-click the desktop and enable **View → Show desktop icons**.

<br>

<details>
<summary><strong>In-App Updates & Language Switching</strong></summary>

<br>

- Open **Preferences → Language & Updates** (`偏好设置 → 语言与更新`) to switch between **简体中文** and **English** immediately without changing filenames or custom badges.
- Stable builds follow stable releases; beta builds also check prereleases. **Download Update** verifies both archive size and **SHA-256** digest from GitHub metadata before enabling **Restart & Install**, replacing only `DeskMagnet.exe` in a writable directory.

</details>

<details>
<summary><strong>Build & Package from Source (Windows)</strong></summary>

<br>

Requires PowerShell 7 (`pwsh`) and the Go version in [go.mod](go.mod). Pure-Go Direct3D 11 GPU-native build with zero Node.js or CGO required.

```powershell
go mod download
go test -tags mygo_nowebview -count=1 ./...
$env:GOFLAGS = '-tags=mygo_nowebview'
go tool mygo build
./scripts/package-windows.ps1
```

- `go tool mygo build` (with `-tags=mygo_nowebview`) builds the pure-Go GPU-native `build/windows-amd64/DeskMagnet.exe` and NSIS installer.
- `./scripts/package-windows.ps1` generates the portable ZIP, installer EXE, and `SHA256SUMS.txt` in `artifacts/`.
- [GitHub Actions](.github/workflows/windows.yml) runs `go test -race`, package tests, and full Windows packaging on pushes to `gpu-native` / `main`, PRs, and `v*` tags.

</details>

<br>

## Credits & License

Maintained by [Rendegou](https://github.com/Rendegou) with assistance from Google Antigravity, Gemini, and OpenAI Codex.

Released under the [MIT License](LICENSE). Line UI icons come from [Kubai Icons](https://icons.kubai.design/zh/license/). See [NOTICES.txt](resources/NOTICES.txt) for third-party attributions.
