<p align="center"><img src="resources/icon.png" width="76" alt=""></p>
<h1 align="center">DeskMagnet</h1>
<p align="center">简体中文 · <a href="README.en.md">English</a></p>

<p align="center">按 <kbd>Alt</kbd> + <kbd>Space</kbd> 打开 Windows 桌面面板，输入拼音首字母查找应用和文件。</p>
<p align="center">
  <a href="https://github.com/Rendegou/DeskMagnet/releases/latest">下载稳定版</a> ·
  <a href="https://github.com/Rendegou/DeskMagnet/releases">全部版本</a> ·
  <a href="https://github.com/Rendegou/DeskMagnet/actions/workflows/windows.yml">Windows 构建</a> ·
  <a href="LICENSE">MIT</a>
</p>

把常用应用置顶，给文件夹加上颜色、简称或 Emoji。你在面板里调整分类和顺序，桌面上的原文件留在原处。

## 快速开始

1. 在 Windows x64 上安装 WebView2 运行时。从 [Releases](https://github.com/Rendegou/DeskMagnet/releases) 下载 EXE 安装包，或完整解压免安装 ZIP 后运行 `DeskMagnet.exe`。两种版本共用当前用户的设置。
2. 单击桌面空白处，按 **Alt + Space**。默认仅在桌面前台响应，也能从系统托盘打开，或在偏好设置里改为全局快捷键。
3. 按 **/** 聚焦搜索框。比如输入 `wx` 找“微信”，输入 `java pdf` 筛选文件。用 **↑ / ↓** 选择，**Enter** 打开，**Esc** 返回或收起。
4. 右键点击磁贴可置顶、归类或定位原文件。新项目会出现在待整理栏。

## 语言与更新

从 **v1.1.0-beta.1** 起，在 **偏好设置 → 语言与更新** 中选择简体中文或 English。界面和托盘菜单立即切换，文件名与自定义标签保持原样。v1.0.0 用户需要先手动安装支持更新的版本。

![语言与更新页面，演示数据](docs/updates-zh.png)

*图中版本、更新说明和包大小为演示数据。实际可下载版本以 Releases 为准。*

启动时默认向 GitHub 检查新版本，可关闭自动检查。正式版只接收正式更新，测试版也会检查预发布版本。点击 **下载更新** 后可以继续使用，校验通过后点击 **立即重启安装**。程序目录需要可写，更新时只替换 `DeskMagnet.exe`。

安装包和主程序未做代码签名。手动下载时，可用 `Get-FileHash -Algorithm SHA256 文件名` 与同一版本的 `SHA256SUMS.txt` 核对。应用内更新会核对 GitHub 提供的 ZIP 大小和 SHA-256，校验失败会停止安装。

## 桌面和数据

- 索引覆盖当前用户桌面、可选的公共桌面和桌面文件夹的直接子项。可按拼音、英文缩写、扩展名及多个关键词检索，例如 `java pdf`。
- 新出现的桌面项会进入待整理栏。可为它们指定分类或置顶，也可保留 Windows 原生图标样式。
- 设置和整理记录保存在应用用户数据目录中的 `settings.json` 与 `meta.json`。图标服务监听本机回环地址，缓存提取出的图标。
- **“移至回收站”和“清空回收站”会操作真实文件。** 后者影响系统回收站中的其他内容。
- 隐藏系统桌面图标默认关闭。启用后会修改 Windows 的显示设置。异常退出后若图标仍隐藏，可在桌面右键菜单中打开 **查看 → 显示桌面图标**。

## 在 Windows 上构建

使用 PowerShell 7、Go（版本见 [go.mod](go.mod)）、Node.js 22 和 pnpm 10.6.5。首次构建需要联网获取依赖和可能缺少的 NSIS。

```powershell
pnpm install --frozen-lockfile
go mod download
go test -count=1 ./...
pnpm run dev
```

退出开发进程后执行打包。

```powershell
pnpm run build
./scripts/package-windows.ps1
```

MyGo 会生成 TypeScript 绑定、检查类型、构建前端和 Windows 程序。`build/windows-amd64/` 是编译输出，`artifacts/` 存放安装包、免安装 ZIP 和校验文件。只运行 `pnpm run dev:web` 时使用空的预览数据。

[GitHub Actions](.github/workflows/windows.yml) 在推送到 main、向 main 提交 PR、推送 v 开头的标签或手动触发时执行。构建结果作为工作流附件保存，不会自动创建正式 Release。

发布更新时，用与应用版本一致的 `v<版本号>` 标签，并上传打包脚本生成的 `DeskMagnet-<版本号>-windows-amd64.zip`。发布说明可用 `## 简体中文` 和 `## English` 分节。

## 协作与许可

由 [Rendegou](https://github.com/Rendegou) 维护。AI 辅助开发工具包括 Google Antigravity、Gemini 和 OpenAI Codex。

DeskMagnet 采用 [MIT 许可证](LICENSE)。部分线性图标来自 [Kubai Icons](https://icons.kubai.design/zh/license/)。依赖与图标的版权声明见 [NOTICES.txt](resources/NOTICES.txt)。
