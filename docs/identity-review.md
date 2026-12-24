# 应用身份去重与相关改动 Review（2026-12-24）

范围：`internal/appidentity/`、`internal/desktop/scanner.go`、`internal/driveindex/manager.go` 的
应用身份富化、`src/searchMerge.ts`、`src/preview.ts`、相关类型与标签/Tab 前端改动。

验证方式：读代码 + 实测（真实 System32 exe / PE 版本信息探测 / 冷热缓存计时 / `go test` / `go vet` / `tsc` / `node --test`）。

---

## 结论

思路和接入点是对的：只在桌面扫描和磁盘 top-K 富化，不碰全盘索引；桌面优先、保守不合并的边界也合理。
当前主要风险不是“合并不够”，而是**证据太宽导致误合并**和**冷查询同步富化拖慢首查**。建议先修 P1 三条。

| 级别 | 问题 | 位置 |
|---|---|---|
| P1 | 安装根被当强证据，共用/便携目录会把不同应用合并 | `src/searchMerge.ts:174-183`、`201-202` |
| P1 | Windows 系统 exe 共用同一 ProductKey（实测 cmd/notepad/calc/mstsc/explorer 完全相同），且同在 System32 根 | `internal/appidentity/identity_windows.go:407-463` |
| P1 | 冷查询同步读 PE 版本信息：实测 200 个 exe 冷 1.07s（5.36ms/个），8 并发约 130–150ms | `internal/driveindex/manager.go:347`、`932` |
| P2 | 磁盘“应用”把 `.bat/.cmd/.ps1/.url/.lnk` 都算应用，脚本噪声多且不参与身份合并 | `src/searchMerge.ts:21-33` |
| P2 | `.lnk` 的 `shell:AppsFolder\…` 被当相对路径拼接，`ReferenceIdentity` 的 `shell:` 保护失效 | `internal/desktop/scanner.go:452-457` |
| P2 | `preview.ts` 路径写成 `C:////Program Files////…`（已修 9 行）；`normalizeResultPath` 不折叠重复分隔符 | `src/preview.ts`、`src/searchMerge.ts:89` |
| P2 | `exeCache` 无容量上限；`os.Stat` 失败时每次重算且不缓存 | `internal/appidentity/identity_windows.go:48,67-74` |
| P3 | 自定义标签 id（`tag:xxx`）传给 Go 后按 category 等值过滤，永远空结果（已知限制，但交互上没有解释） | `src/main.ts:backendSearchCategory`、`internal/search/search.go:357-362` |
| P3 | 合并结果按 score 混排，磁盘高分项会排到桌面项前面，与“桌面优先”直觉不一致 | `src/searchMerge.ts:288-291` |
| P3 | 导出 `InstallRootForPath`/`NormalizePath` 未被使用且与内部实现重复；`go vet` 3 处 `unsafe.Pointer` 提示 | `identity_windows.go:134,158,473,488`、`mmap_windows.go:144` |

---

## P1 详情

### P1-1 安装根目录合并过宽

`driveAppConflictsDesktop` / `isDriveClusterDuplicate` 在 `installRoots` 命中时直接判重，只有在两边都有
ProductKey 且不交集时才保留。问题场景：

- 便携软件集中放在 `D:\Tools\`：`D:\Tools\AppA.exe` 与 `D:\Tools\AppB.exe` 的安装根都是 `d:\tools`。
  桌面有 AppA 快捷方式、磁盘搜到 AppB（便携/Go 编译程序常常没有版本资源 → ProductKey 为空）→
  `products.length === 0` → 不同应用被隐藏。
- `C:\Windows\System32` 下所有 exe 同根；`Program Files` 根部直接放 exe 的绿色软件同理。

建议（最小改动）：**安装根只作佐证，不单独判定合并**。仅当以下任一命中才自动折叠：
FileID 相交、规范化路径/IconLocation exe 路径相交、ProductKey 相交；
根目录相同时再要求 `exe 基名相同` 或 `ProductKey 相同`（无产品信息就两边都显示，保留「桌面 / 已索引磁盘」）。
真正需要“同根但名字不同”的案例（微信.lnk ↔ WeChat.exe）通常两边都有 ProductKey，可覆盖绝大多数。

### P1-2 Windows 系统二进制 ProductKey 碰撞

实测（本机）：

```
cmd.exe      -> "microsoft corporation|microsoft windows operating system"
notepad.exe  -> "microsoft corporation|microsoft windows operating system"
calc.exe     -> "microsoft corporation|microsoft windows operating system"
mstsc.exe    -> "microsoft corporation|microsoft windows operating system"
explorer.exe -> "microsoft corporation|microsoft windows operating system"
```

即任何 Windows 自带程序的快捷方式都会与磁盘上任意系统 exe 共享身份；加上 System32 同根，二者叠加会放大
P1-1。另外 `ProductName` 缺失时回退 `FileDescription`（如 “Setup”“Application”）也容易撞。

建议：
- 维护通用/系统产品黑名单（至少 `microsoft windows operating system`、`windows installer` 等），命中时不把该 key 作为跨文件身份；或
- 把 `OriginalFilename` 纳入键（`company|product|originalFilename`），既保留改名 exe 的可识别性，又区分
  `cmd.exe`/`notepad.exe`；helper 折叠交给 `IsHelperExe` 与安装根（同根 + 同产品 + 都无 originalFilename 时再退化为产品键）。
- `productKeyOf` 返回 `company|product` 时若 company 为空，标记为弱证据（前端只用于同根佐证，不跨目录合并）。

### P1-3 冷查询同步富化延迟

`Manager.Search` 在截断到 top-K 后同步调用 `enrichDriveAppIdentities`，对每个 `.exe/.com/.msi` 调
`ForExecutable`。冷缓存实测：

```
n=200 cold=1.072s (5.36ms/exe)  warm=11.9ms (0.06ms/exe)
```

worker 上限 8 → 首次命中大量 exe 的查询约 130–150ms，且前端共享 36ms 防抖、没有取消。更糟的是：
文件 / 文件夹 Tab 也会走这个接口，用户只是搜 `.jpg` 时如果 top-K 里混入 exe（例如搜 `a`）同样会触发。
另外即使一次查询 0 个 exe，也会先创建最多 8 个 goroutine。

建议：
- 客户端：`mergeDriveResults` 没有桌面应用 claims 时（或当前不在应用 Tab），请求参数带 `enrich=false`；
  helper 只是文件名匹配，可完全放前端，不用后端读任何文件。
- 后端：只在确有需要时富化；限制 worker 数（如 4）；或对富化做缓存预热（索引 ready 后空闲遍历常用目录的
  `.exe` 的版本信息不值得，建议按查询结果惰性缓存 + 容量上限即可）。
- 长期：把 `OriginalFilename/ProductName` 或 `IsHelper` 在索引构建时抽成轻量可选字段（仅 exe 条目，索引体积增加
  有限），彻底移出查询路径；或把富化放到返回后的二段异步响应。

---

## P2 详情

1. **脚本被算作应用**：`APP_EXTENSIONS` 含 `BAT/CMD/PS1/URL/LNK`。磁盘索引里 `node_modules\.bin\*.cmd`、
   `venv\Scripts\*.bat` 数量很大，应用 Tab 会被脚本淹没，而且 `enrichDriveAppIdentities` 只处理 exe/com/msi，
   脚本没有 `app`，不会合并也不会被 helper 过滤。建议磁盘侧应用只保留 `EXE/MSI/COM/APPX/MSIX/APPREF-MS`，
   `LNK` 可留（指向应用），`BAT/CMD/PS1/URL` 归文件。
2. **`shell:` 目标**：`ParseShortcut` 对 UWP/MSI 快捷方式可能给出 `shell:AppsFolder\…`，`scanner.go` 的
   `!filepath.IsAbs(target)` 会把它与桌面目录 join 成 `C:\Users\…\Desktop\shell:AppsFolder\…`；
   `ReferenceIdentity` 里 `strings.HasPrefix(lower, "shell:")` 检查的是拼接后的路径，失效。结果只是身份为 nil
   （保守，不会误合并），但这些快捷方式本来可通过 IconLocation 拿到 exe 的机会也丢了。
   建议 scanner 先判断 `strings.Contains(target, ":")` 且非盘符 / 以 `shell:`、`uuc:` 开头时不要 join。
3. **preview 路径转义**：`src/preview.ts` 有 9 行被写成 `C://Program Files//…` / `C:////Program Files////…`，
   运行时是 `C:\\Program Files\\…`（双反斜杠），与 Go 侧单反斜杠规范化结果不同；之前预览里 Chrome 去重能通过
   全靠 FileID 撞上，路径/根维度实际是失效的。本次已把这 9 行改为 `C:\\Program Files\\…`。
   顺手建议 `normalizeResultPath` 增加 `.replace(/\\{2,}/g, "\\")` 并补一条用例，防以后再出类似脏数据。
4. **缓存**：`exeCache` 是无界 `sync.Map`；搜索命中范围大时会一直增长（每条很小，但无淘汰）。建议按大小
   （如 4096 条）简单清理或 LRU；`os.Stat` 失败分支每次重新 `EvalSymlinks + CreateFile`，可加短 TTL 负缓存。

---

## P3 / 已知限制

- **自定义标签与后端**：`state.tags` 只在 `localStorage`；选中自定义标签时 `backendSearchCategory()` 返回
  `tag:xxx`，Go `Engine.Query` 只认 `dev/ai/daily/game/file/folder`，结果恒为空，提示“该标签下暂无桌面项目”
  容易让用户以为标签坏了。要么先在前端筛（按 `localStorage` 模拟归类），要么后端短期把未知 category 当 `all`
  并显示“标签归类尚未接入”。
- **排序**：合并后按 `score` 降序，磁盘项分数高时会排在桌面项之前；若要求桌面永远在前，需要显式两段排序。
- **未使用导出**：`InstallRootForPath`、`NormalizePath` 没有调用方，内部 `installRootFromNormalized` 重复了
  `InstallRootForPath` 的逻辑，建议合并成一份实现。
- **`go vet`**：`identity_windows.go:473,488`（VerQueryValue 指针转换）和旧的 `mmap_windows.go:144` 有
  `possible misuse of unsafe.Pointer` 提示；当前用法在 Windows 下可工作，但建议按 `x/sys/windows` 惯例封装或注释说明。

## 前序问题状态（本次未变）

`docs/disk-search-review.md` / `docs/optimization-review.md` 里的项仍未处理：

- `internal/driveindex/index.go:463-465`：`removedSnap` 直接引用 `idx.removed`，与 delta 写入并发读写；
- `internal/driveindex/manager.go:297` 使用 `rp.idx.search` 与 `204/388/522` 的 `dw.idx.Close()` 存在解映射竞态；
- `internal/driveindex/mmap_windows.go:262`：监听 `bytesRead == 0` 溢出被直接忽略；
- 宽泛查询候选池 O(400)/命中、每查询拷贝 delta 并逐条 `ToLower`、36ms 防抖无查询合并。

## 修复记录（本轮已落地）

| 原问题 | 修复 |
|---|---|
| P1 安装根单独判重 | `searchMerge.ts`：安装根只在 exe 基名也相同（且两边 ProductKey 不冲突）时才算佐证；磁盘内部折叠同样要求同根 + 同基名。新增 4 条回归测试（便携目录不合并、版本目录同基名合并、同根不同名不折叠、跨版本同基名折叠） |
| P1 Windows 系统 ProductKey 碰撞 | `appidentity`：`isGenericProduct` 过滤 `microsoft windows operating system` / `windows installer` / `setup` 等通用产品名，这些 exe 不再产出 ProductKey，靠 FileID/路径识别；新增系统 exe 与真实应用（Chrome）单测 |
| P1 冷查询同步富化 | `Desk.SearchDrives(query, limit, enrich)` 新增标志（已 `pnpm run generate` 刷新绑定）；前端改为先桌面搜索，仅「全部桌面 + 应用 Tab + 桌面命中带 app 身份」时 `enrich=true`；helper 名称判定始终执行；worker 上限 8→4，且仅对有候选 exe 时创建 |
| P2 脚本被算应用 | `APP_EXTENSIONS` 收窄为 EXE/MSI/COM/MSIX/APPX/APPREF-MS/LNK；BAT/CMD/PS1/URL 归「文件」 |
| P2 `shell:` 拼接 | `scanner.go`：仅对不含冒号的普通相对 target 做 join；`shell:AppsFolder\…`、`ms-settings:` 不再被拼接（新增 `ReferenceIdentity` shell/URI 单测） |
| P2 `preview.ts` 路径转义 | 已修 9 行为 `C:////…`；`normalizeResultPath` 增加重复分隔符折叠并补测试 |
| P2 `exeCache` 无界/失败不缓存 | 增加 8192 条上限（满后停止接收新路径、已有项仍原位刷新）；`os.Stat` 失败写负缓存（mtime=-1），文件重新出现自动失效 |
| P3 unsafe vet | `readVersionStrings` 改用 `unsafe.Pointer` 变量接收 VerQueryValue 出参，`go vet ./internal/appidentity` 已清零（`mmap_windows.go:144` 旧提示仍在，属前序遗留） |
| P3 自定义标签空结果提示 | 选中 `tag:*` 且无结果时显示「自定义标签暂未接入归类存储，归入后这里会显示对应桌面项目」并补英文文案；后端暂未支持标签归类 |
| P3 合并排序 | 保持现有按 score 混排（既有测试 `应用 blends desktop apps…` 明确要求磁盘高分项可排在前面），未改行为；如要桌面固定置顶需单独确认 |

未改动（前序遗留，见 `docs/disk-search-review.md`）：`removedSnap` 并发读写、`rp.idx.search` 与 `dw.idx.Close()` 竞态、监听溢出、宽泛查询候选池、delta 拷贝与 ToLower、36ms 防抖无取消。

## 验证记录

- `go test ./internal/appidentity ./internal/desktop ./internal/driveindex ./...` 通过
- `node --test tests/searchMerge.test.mjs`：16/16 通过；`tsc --noEmit` 通过；`go build ./...` 通过
- 实测数据：系统 exe ProductKey、`D:\Tools` 同根、200 exe 冷/热富化耗时（见上）
- 本次改动：仅修 `src/preview.ts` 9 行路径转义；其余为评审发现，未改逻辑
