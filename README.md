<div align="center">

<img src="resources/icon.png" width="84" alt="DeskMagnet Logo">

# DeskMagnet

**给 Windows 桌面一块极简、无滚动条的哑光磁贴浮岛**

简体中文 · [English](README.en.md)

<p>
  <a href="https://github.com/Rendegou/DeskMagnet/releases/latest"><img src="https://img.shields.io/github/v/release/Rendegou/DeskMagnet?style=for-the-badge&color=3B82F6&label=Release" alt="Latest Release"></a>
  <a href="https://github.com/Rendegou/DeskMagnet/actions/workflows/windows.yml"><img src="https://img.shields.io/github/actions/workflow/status/Rendegou/DeskMagnet/windows.yml?style=for-the-badge&label=Windows%20CI" alt="Windows Build"></a>
  <img src="https://img.shields.io/badge/Windows-10%20%2F%2011%20x64-1D2129?style=for-the-badge" alt="Windows x64">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-10B981?style=for-the-badge" alt="MIT License"></a>
</p>

<p>
  纯 Go Direct3D 11 原生 GPU 渲染 · 零 WebView2 进程 · 按 <kbd>Alt</kbd> + <kbd>Space</kbd> 瞬时呼出与收起 · 双语别名与音节对齐检索 · 按盘符零 GC <code>mmap</code> 全盘索引 · 256×256 3D 模切贴纸
</p>

<p>
  <a href="https://github.com/Rendegou/DeskMagnet/releases/latest"><strong>立即下载 Windows 稳定版</strong></a> ·
  <a href="https://github.com/Rendegou/DeskMagnet/releases">全部版本</a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="#常用快捷键">快捷键一览</a>
</p>

<br>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/hero-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/hero-light.png">
  <img src="docs/hero-dark.png" alt="DeskMagnet 顶浮岛主界面" width="100%">
</picture>

<sub>自动随 GitHub 深色 / 浅色主题切换预览 · 纯哑光建筑中性色 + 严格零滚动条 5×4 空间分页</sub>

</div>

<br>

## 界面一览

<table>
  <tr>
    <td width="50%" align="center">
      <img src="docs/feature-search.png" alt="双语别名与音节对齐搜索" width="100%">
      <br>
      <strong>双语别名与音节对齐智能搜索</strong>
      <br>
      <sub>搜 <code>以撒</code> / <code>yisa</code> / <code>ys</code> 直达英文游戏，彻底告别跨音节误匹配</sub>
    </td>
    <td width="50%" align="center">
      <img src="docs/feature-customize.png" alt="3D 搪瓷色盘与自定义文件夹贴纸" width="100%">
      <br>
      <strong>12 色 3D 搪瓷色盘 & 自定义文件夹贴纸</strong>
      <br>
      <sub>连续哑光色相轨、Emoji / 简称印章，高频目录自动冒泡置顶</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="docs/hero-light.png" alt="浅色哑光主题" width="100%">
      <br>
      <strong>浅色 / 深色 / 跟随系统</strong>
      <br>
      <sub>原生 ClearType 清晰字形与 256×256 高清 3D 冰箱贴模切图标</sub>
    </td>
    <td width="50%" align="center">
      <img src="docs/hero-dark.png" alt="深色哑光主题" width="100%">
      <br>
      <strong>无损隐藏桌面图标，随时原样还原</strong>
      <br>
      <sub>原始文件与桌面坐标绝不挪动，退出或卸载自动完整复原</sub>
    </td>
  </tr>
</table>

<br>

## 核心特性

| 能力 | 说明 |
| :--- | :--- |
| **纯 Go Direct3D 11 GPU 原生界面** | 彻底移除 WebView2 与浏览内核进程，单进程原生 GPU 渲染 + DirectWrite 内存解包内嵌 Inter / Noto Sans SC 字体，支持标签磁吸拖拽排序、FLIP 磁贴滑移与翻页动效以及 Kubai 图标悬停微动画。 |
| **零侵入桌面接管** | 仅只读索引桌面、可选公共桌面与一级文件夹子项；置顶、分类与贴纸样式独立保存在 `%AppData%\DeskMagnet\`，原文件零改动。 |
| **双语智能搜索** | 支持中文、全拼、首字母、英文缩写、扩展名与多词组合（如 `wx`、`java pdf`），内置 Steam AppID 与常见应用别名库并索引 `.lnk` 描述。 |
| **游戏与全屏防误触** | 同一快捷键循环呼出/收起，支持「仅桌面」与「全局界面」；全局模式采用 Win32 `RegisterHotKey` + 前台事件钩子，跨提权窗口（如任务管理器）稳定触发，同时自动识别全屏与游戏前台并将按键原样放行给游戏。 |
| **256×256 高清贴纸** | 后台预烘焙 256×256 白色模切轮廓与 3D 软胶厚边，自动去除旧版 Windows 小图标灰框；可随时切换「冰箱贴模切 / 原生直出」。 |
| **零滚动条空间舞台** | 固定 5×4 空间分页搭配滚轮、方向键与分页胶囊；新装桌面项汇总至两行自适应待整理条，左下角系统三件套支持完整右键菜单与 3D 分层悬停动效。 |
| **按盘符低内存全盘索引** | 在「偏好设置 → 磁盘索引」按需勾选 `C:` / `D:` 建立零 GC 磁盘 `mmap` 索引并实时监听变更（默认全关零占用、免管理员权限）。索引就绪后，搜索会自动把桌面项目与已索引磁盘内容合并到结果里；收起时自动裁剪工作集。 |
| **中英双语 & 应用内更新** | 界面与托盘支持简体中文 / English 即时切换；内置 GitHub Release 自动检查、后台下载与 SHA-256 完整性校验更新（旧版 v1.1.4 可直接应用内无缝升级至纯 Go GPU 原生版）。 |

<br>

## 快速开始

1. 前往 [Releases](https://github.com/Rendegou/DeskMagnet/releases/latest) 下载安装包 `deskmagnet-setup-<版本>-amd64.exe`，或完整解压免安装压缩包 `DeskMagnet-<版本>-windows-amd64.zip` 后运行 `DeskMagnet.exe`（需 **Windows 10 / 11 x64**，无需 WebView2 运行时）。
2. 启动后单击桌面空白处按下 **Alt + Space** 呼出顶浮岛（默认仅在桌面前台触发，可在 **偏好设置 → 常规与快捷键** 改为全局模式并自定义快捷键）。
3. 直接打字或按 **/** 搜索，右键任意磁贴、文件夹或左下角「此电脑 / 资源管理器 / 回收站」展开快捷菜单。

> **关于 Windows SmartScreen 提示**
>
> 本项目为个人开源项目，安装包暂未购买商业代码签名证书。首次运行若出现蓝底「Windows 已保护你的电脑」提示，点击 **更多信息 → 仍要运行** 即可。每次发版均附带公开 [GitHub Actions](.github/workflows/windows.yml) 构建与 `SHA256SUMS.txt`，可用 `Get-FileHash -Algorithm SHA256 文件名` 核对完整性。

<br>

## 常用快捷键

| 快捷键 | 作用 |
| :--- | :--- |
| <kbd>Alt</kbd> + <kbd>Space</kbd> | 呼出 / 收起 DeskMagnet 顶浮岛（可自定义） |
| <kbd>/</kbd> | 快速聚焦搜索框 |
| <kbd>Tab</kbd> | 展开 / 收起左侧高频文件夹磁轨 |
| <kbd>↑</kbd> / <kbd>↓</kbd> | 在当前页结果中切换选中项 |
| <kbd>Enter</kbd> | 启动选中项或进入选中文件夹 |
| <kbd>←</kbd> / <kbd>→</kbd> / <kbd>PageUp</kbd> / <kbd>PageDown</kbd> / 滚轮 | 主网格空间翻页 |
| <kbd>Esc</kbd> | 依次关闭菜单 → 清空搜索 → 返回全部桌面 → 收起浮岛 |
| 双击顶栏空白处 | 将拖拽后的浮岛重置回顶部居中位置 |

<br>

## 数据安全与隐私边界

- **本地离线运行** — 仅在开启「自动检查更新」或点击「检查更新」时访问 GitHub Releases API，不收集或上传任何本地文件清单与使用记录。
- **删除操作强确认** — 右键 **移至回收站** 与回收站的 **清空回收站** 均弹出二次确认并作用于真实系统文件（清空回收站会一并清理系统回收站中的其他项目）。
- **隐藏桌面图标恢复兜底** — 隐藏系统桌面图标默认关闭；若因异常断电导致退出后桌面图标未自动恢复，只需在桌面空白处右键勾选 **查看 → 显示桌面图标** 即可原样显示。

<br>

<details>
<summary><strong>应用内更新机制说明</strong></summary>

<br>

- 在 **偏好设置 → 语言与更新** 中可即时切换简体中文 / English，并随时检查或关闭启动自动更新。
- 正式版追踪正式 Release，测试版同时检查预发布版本。点击 **下载更新** 后在后台拉取，自动核对 GitHub 元数据中的 ZIP 体积与 **SHA-256** 摘要，校验通过后点击 **立即重启安装** 仅替换 `DeskMagnet.exe`（需程序目录可写）。

</details>

<details>
<summary><strong>从源码构建与打包（Windows）</strong></summary>

<br>

环境要求：PowerShell 7（`pwsh`）与 Go（版本见 [go.mod](go.mod)），纯 Go Direct3D 11 原生渲染，常规构建无需 Node.js 与 CGO。

```powershell
go mod download
go test -tags mygo_nowebview -count=1 ./...
$env:GOFLAGS = '-tags=mygo_nowebview'
go tool mygo build
./scripts/package-windows.ps1
```

- `go tool mygo build`（带 `-tags=mygo_nowebview`）编译纯 Go GPU 原生可执行文件 `build/windows-amd64/DeskMagnet.exe` 与 NSIS 安装包。
- `./scripts/package-windows.ps1` 在 `artifacts/` 生成便携压缩包、安装包与 `SHA256SUMS.txt`。
- [GitHub Actions](.github/workflows/windows.yml) 在推送到 `gpu-native` / `main`、提交 PR 或推送 `v*` 标签时自动执行 `go test -race`、全量单元测试与完整 Windows 打包。

</details>

<br>

## 协作与许可

由 [Rendegou](https://github.com/Rendegou) 维护，开发过程中结合使用了 Google Antigravity、Gemini 与 OpenAI Codex。

基于 [MIT 许可证](LICENSE) 开源。部分线性图标来自 [Kubai Icons](https://icons.kubai.design/zh/license/)，完整第三方组件声明见 [NOTICES.txt](resources/NOTICES.txt)。
