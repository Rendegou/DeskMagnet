# DeskMagnet 开发约定

## 字体排版

- 优先用间距建立层级：组内紧、组间松，标题上宽下窄；避免装饰性分隔线及过多强调样式。
- UI 字号建议 11/13/14/15px；正文行高约 1.5–1.6，长标题适当收紧行高和字距。中文长文限宽 40ic，英文 45–65ch。
- 首选 Inter/Geist 搭配中文系统字体，按视觉大小调整字重、字号；数字列用 tabular-nums，代码用等宽字体。
- 标题用 `text-wrap: balance`，正文用 `pretty`；重要短语、数值与单位避免拆行，中英混排保留适量空隙。
- 中文 Web 字体按需分片，校准后备字体以减少布局偏移。检查宽窄屏断行和视觉对齐。

### 实现约定

- 字号统一走令牌：`--fs-caption: 11px`（说明、角标、计数、路径）/ `--fs-ui: 13px`（控件、正文、标签）/ `--fs-body: 14px`（卡片与设置项标题）/ `--fs-title: 15px`（页面与分组标题）；正文行高 `--lh-body: 1.55`。
- 全局 `font-variant-numeric: tabular-nums`，正文默认 `text-wrap: pretty`；标题、设置项标题使用 `text-wrap: balance`。
- 字重以 500 / 600 为主；仅品牌字标与版本大数字用 700（内嵌 Inter 字重范围 400–700，避免合成粗体）。
- 新样式不要再用间距变量（`--u10` 等）充当 `font-size`，也不新增 10 / 12 / 12.5 / 13.5px 等碎字号。
- 中文由内嵌字体提供：`DeskMagnet Sans`（`src/assets/deskmagnet-sans-ui.woff2`，Noto Sans SC 可变字重子集：GB2312 + UI 标点/符号，约 1.9MB，随包必载）与 `DeskMagnet Sans Ext`（`deskmagnet-sans-ext.woff2`，CJK 扩展 A + 统一表意文字剩余字符，约 5.5MB，仅遇到罕见字时按需加载）；字体栈为 `"Inter", "DeskMagnet Sans", "DeskMagnet Sans Ext", "Microsoft YaHei UI"`，不再依赖本机 Noto；许可见 `src/assets/NotoSansSC-OFL.txt`。
