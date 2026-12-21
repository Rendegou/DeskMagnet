<img src="resources/icon.png" width="72" alt="DeskMagnet">

# DeskMagnet

[![Windows build](https://github.com/Rendegou/DeskMagnet/actions/workflows/windows.yml/badge.svg)](https://github.com/Rendegou/DeskMagnet/actions/workflows/windows.yml) · [MIT](LICENSE) · [产品完成度评估](docs/product-readiness.md)

用一个快捷键打开 Windows 桌面。把常用软件置顶，给文件夹贴上颜色和简称，或者直接输入拼音首字母找文件。分类和置顶只改变面板里的显示方式，原文件留在原处。

**Windows x64 · v1.0.0**　[下载安装包](https://github.com/Rendegou/DeskMagnet/releases/download/v1.0.0/deskmagnet-setup-1.0.0-amd64.exe)　·　[下载免安装 ZIP](https://github.com/Rendegou/DeskMagnet/releases/download/v1.0.0/DeskMagnet-1.0.0-windows-amd64.zip)　·　[SHA-256](https://github.com/Rendegou/DeskMagnet/releases/download/v1.0.0/SHA256SUMS.txt)　·　[发布验证记录](docs/release-1.0.0.md)

## 从下载到第一次搜索

1. 从上方选择一种下载方式，也可到 [Releases](https://github.com/Rendegou/DeskMagnet/releases) 查看版本说明。请确认系统已安装 WebView2 运行时。
2. 安装版直接运行下载的 EXE。免安装版请完整解压 ZIP，再运行其中的 `DeskMagnet.exe`。两个版本共用当前用户的应用配置。
3. 单击桌面空白处，按 **Alt + Space** 切换面板。默认只在桌面前台响应，设置中可改为全局。也可以从系统托盘唤起。
4. 按 **/** 聚焦搜索。桌面有“微信”快捷方式时，输入 `wx` 试试。用 **↑ / ↓** 选择，**Enter** 打开。**Esc** 依次退出菜单、清空搜索、返回首页或收起面板。

安装包和主程序未做代码签名。可用 PowerShell 的 `Get-FileHash -Algorithm SHA256 文件名` 与同一版本的 `SHA256SUMS.txt` 核对下载内容。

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

## 协作与许可

由 [Rendegou](https://github.com/Rendegou) 维护。AI 辅助开发工具包括 Google Antigravity、Gemini 和 OpenAI Codex。

DeskMagnet 采用 [MIT 许可证](LICENSE)。部分线性图标来自 [Kubai Icons](https://icons.kubai.design/zh/license/)。依赖与图标的版权声明见 [NOTICES.txt](resources/NOTICES.txt)。
