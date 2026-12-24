# 磁盘搜索内存 / CPU 专项评审

范围：`internal/driveindex`（mmap 索引、构建、监听、查询）、`main.go` 相关生命周期、以及 `src/main.ts` 里触发磁盘查询的链路。  
验证：`go test ./internal/...` 全部通过；`TestMmapSearch100kEntriesSpeedAndSize` 100k 条、单命中 `1.07ms`；临时基准（200k 条且全部命中查询 `"a"`、`limit=200`，基准文件已删除）约 **`39.6ms/次`**。说明"单命中很快"不代表真实常见查询便宜。

前序评审 `docs/optimization-review.md` 已记录的问题仍然存在（共享 map、解映射竞态、监听溢出）；以下是专门针对磁盘搜索内存与 CPU 的补充，按性价比排序。

## 一、CPU 真正花在哪

| 优先级 | 位置 | 现象 | 代价 | 建议 |
|---|---|---|---|---|
| P0（性能） | `internal/driveindex/index.go:566,647-656` | 每个 chunk 的候选池上限 `capHits = max(limit*2, 80)`；前端固定传 `DRIVE_RESULT_LIMIT=200`，即每 chunk 400 个候选、8 chunk。池满后**每个命中**都线性扫 400 个候选找最小分 | 查询 `"e"`/`"a"` 这类高频字符时是 O(命中数 × 400) 次比较；200k 全命中实测约 40ms/次，百万文件会到几百 ms，且随每次按键重复 | 候选池换小顶堆（O(log k) 替换）；每个 chunk 只需保留 `limit` 而不是 `2*limit` |
| P0（性能） | `index.go:592-600,709-720` | 单关键词路径先 `indexFoldBytes(nameBytes, tok0)` 判命中，进入 `scoreSingleToken` 后又对同一名字完整 `indexFoldBytes` 一遍 | 所有命中条目被扫描两遍；命中越多浪费越大 | 把第一次得到的 `nIdx` 传进评分函数，立即可省一半匹配扫描，改动最小 |
| P1 | `index.go:709-720,790-825` | 索引里存原始大小写，每次查询逐字节做折叠加比较（`indexFoldBytes` 是纯 Go 循环） | 每字节成本远高于 `bytes.Index`（SIMD 汇编） | 索引格式升 v3：写盘时直接存一份**已转小写**的名字（ASCII 折叠加中文原样），查询直接 `bytes.Index`；需要重建旧 `.idx` |
| P1 | `src/main.ts:1129,1184` + `internal/driveindex/manager.go:247-292` | 桌面搜索和磁盘搜索共用 36ms 防抖；每敲一个字符立即对全部已启盘并行发起全盘扫描，8 chunk/盘 × N 盘；Go 侧无取消、无查询合并，前端只丢弃过期响应 | 连续输入 5 个字符可能同时有叠加的 40~200ms 级全盘扫描并发跑，CPU 尖刺；旧查询仍占满核 | 磁盘查询单独更长的防抖（例如 120~150ms）或放到桌面结果之后；Go 侧加 latest-query generation / context 取消 + 短期查询结果缓存（LRU 几十条即可覆盖退格和重复输入） |
| P1 | `index.go:29`（`numSearchChunks = 8`）、`manager.go:287-293` | 每盘固定 8 协程，多盘同时开启时总协程数是 8×盘数，不随核数/索引大小调整 | 4 核机器过订阅，多盘叠加时上下文切换和 cache 争用 | 全局 worker 配额（`GOMAXPROCS` 级别），或按 `min(GOMAXPROCS, 索引条数/阈值)` 动态分块 |
| P2 | `index.go:585-590` | 每次切换目录用 `bytes.Count(dirBytes, '\\')` 计算深度，目录串只在首次访问时扫描 | 目录数多时是稳定的小开销 | 目录记录写入时预存 1 字节 depth（或首次读取时把 depth 一起算好） |
| P2 | `manager.go:462-474` | 监听事件累计 delta ≥ 3000 条直接触发 `Rebuild`（整盘重新遍历 + 重建 + 解映射） | 解压压缩包、批量编译等写盘高峰会触发整盘重建，CPU/IO 尖刺 + 搜索短暂不可用 | 提高/自适应阈值、按时间窗口合并重建；长期可做增量合并进 `.idx` |
| P2 | `manager.go:620-696` | 建索引用 `os.ReadDir` 递归遍历 + 逐目录写盘；每个目录一次 `ReadDir` + 每条 `rawEntry` 分配 | 建库 CPU 高于 MFT 方案（Everything），但这是"免管理员"取舍，不建议直接改 | 建库期可临时放宽 GC（见下）；不要为了建库速度默认放弃免管理员 |

## 二、内存账目在哪

磁盘 `mmap` 本身在 Go 堆外，但用户看到的"工作集/内存占用"包含被触碰的文件页，且查询/构建/现场监听的分配仍会进入 Go 堆。

1. **查询期的瞬时分配（可立即优化）**
   - `index.go:467-473`：每次查询都 `make([]deltaEntry, 0, len(idx.added))` 拷贝整个 delta，并且为每个 delta 项 `strings.ToLower(ae.path)` 生成 `seenDelta` 的 key。delta 上限 3000 条时，**每次按键约 3000 次字符串分配 + 一个 3000 项 map**，即使查询与 delta 完全无关。
     - 改法：`deltaEntry` 里存 `lowerKey`（`recordAdd` 时算一次）；查询直接复用；`len(added)==0 && len(removed)==0` 时跳过拷贝和 map 分配，`addCandidate` 对 nil map 读取是安全的。
   - `index.go:566`：候选池 `capHits=400`/chunk，8 chunk 最多 3200 个 `searchCandidate`（每个约 72~80 字节）+ 命中高分的候选会立即 `string(dirBytes)`/`joinWinPath` 物化字符串。高频查询每次按键可产生数百 KB 到 MB 级短命对象，被 `main.go:406-407` 的 `GCPercent(25)` + `MemoryLimit(24MB)` 放大成更频繁的 GC（GC 本身吃 CPU）。
     - 改法：候选只存 `(dirID, nameOff, nameLen, score, hl)` 偏移，排序取 top-K 后再拼字符串/路径；配合小顶堆后分配量可降一个数量级。
2. **常驻但较小的部分**
   - `openMappedIndex` 的 `dirOffsets []uint32`：每目录 4 字节（10 万目录约 0.4MB/盘），可接受；若目录数极大可考虑存 mmap 侧或压缩。
   - `delta.added` / `removed`：上限 3000 条/盘；每条 delta 含 key + `deltaEntry`（3 个字符串 + bool），约 100~200 字节，约 0.5MB/盘。达到阈值立即 Rebuild 会释放，但峰值和重建尖刺需注意。
   - `recOffs` 最多 512 项（构建期），`streamingIndexWriter` 缓冲 128KB+256KB+512KB；这部分控制得不错。
3. **mmap 与"低内存"的取舍（不是泄漏）**
   - `.idx` 是文件映射，空闲时看起来不占 Go 堆；但搜索会扫到整个 entry 区，被扫过的页进入进程工作集。收起/休眠时的 `TrimProcessTreeMemory()`/`FreeOSMemory()`（`main.go:638-643,888-902`）会把工作集/文件页清掉，下次搜索重新缺页读盘，这就是"内存更低但比 Everything 慢"的主要来源之一。
   - 现在请以 OS 工作集/私有提交口径记录内存指标，不要只看 Go `HeapAlloc`；如果用户开启磁盘索引，建议提供"性能优先：保留磁盘索引热页、不随收起 trim"的选项，而不是对所有用户一刀切 trim。
## 三、可落地的顺序（小步、可测）

1. **立刻可做（不改索引格式）**
   - 单关键词复用 `nIdx`，去掉重复 `indexFoldBytes`（`index.go:592-600`）。
   - delta 空时零分配；`deltaEntry` 缓存 lower key（`index.go:40-45,403-428,465-473`）。
   - 候选池小顶堆 + 去掉 2× 容量（`index.go:566,647-656`）。
   - 磁盘查询前端独立防抖 / Go 侧查询合并与结果缓存（`src/main.ts:1124-1135`、`manager.go:247-292`）。
2. **随后做（需要重建一次索引）**
   - 索引 v3 预折叠小写 + `bytes.Index`，可选前缀排序二分 / trigram 倒排；用 100k、200k 全命中、真实百万级盘各跑一次基准对比。
3. **和性能改动一起排期**
   - 先修前序 P0：`removedSnap` 不能共享 map（`index.go:465` + `403-428` 并发写是 fatal）；`Manager.Search` 与 `idx.Close()` 的用后解映射竞态（`manager.go:247-263` 出锁后 `runScan`/禁用盘会在 `382/516/199` 处 `Close`）；监听 `bytesRead==0` 溢出要触发重建（`mmap_windows.go:262`）。做查询缓存/取消前必须先加 `mappedIndex` 引用计数，否则并发只会在更快路径上更容易踩到崩溃。
4. **指标口径**
   - 同时报告：Go `HeapAlloc`、进程私有提交、工作集、冷/热查询 P95、首字符/宽泛查询/多关键词三类耗时。宽泛查询才是用户敲键盘时的真实负载；只测"唯一命中"会掩盖 40ms 级的宽泛查询成本。

## 五、修复记录（本轮已落地）

| 原问题 | 修复 |
|---|---|
| P0 `removedSnap` 共享可写 map | `searchWithAbort` 在 `deltaMu.RLock` 内把 `removed` 复制为只读快照；delta 为空时不建 `seenDelta` map、不拷贝；`deltaEntry` 新增 `lowerPath` 在 `recordAdd` 时缓存，查询期不再逐条 `strings.ToLower` |
| P0 搜索途中 mmap 被 `Close()` 解映射 | `mappedIndex` 增加 `refs/closed` 引用计数：`Manager` 持 owner ref，`Search` 与 watcher 回调在持锁时 `acquire()` 并 `defer release()`；`Close()` 只释放 owner ref，最后一个 pin 释放才 `unmap`。磁盘重建时 `Finalize` 的替换 rename 带 10ms×20 重试；禁用盘的 `.idx` 先立即删、失败则后台重试到解映射且确认仍禁用（避免删掉重新启用后的新索引） |
| P0 监听溢出被吞 | `watchDriveSubtree` 新增 `onOverflow`：`bytesRead==0` 与 `GetOverlappedResult` 返回 `ERROR_NOTIFY_ENUM_DIR` 都视为事件丢失，回调 `Rebuild` 重建该盘索引，不再悄悄变旧 |
| P0 宽泛查询候选池 O(400)/命中 | `scanChunk` 改用小顶堆 `candidateHeap`（根为最弱候选：低分、长名字）：池满后每个命中只与堆顶比较一次，通过才物化路径并 `heap.Fix`；chunk 容量由 `2*limit` 降为 `limit` |
| P0 单关键词重复 `indexFoldBytes` | `scoreSingleToken` 改为接收已算好的 `nIdx`，`scanChunk` 命中判定与评分共用一次扫描；`scoreBytes` 同步更新 |
| P1 多盘固定 8×盘数并发 | 全局 `searchSlots` 信号量（容量 `GOMAXPROCS`）限制所有盘/所有查询同时活跃的 chunk 扫描数；单核或单 chunk 走串行路径不加锁 |
| P1 旧查询继续占满 CPU | `Manager.searchGen` 每次查询自增；旧查询在 delta 扫描后与 chunk 每 4096 条检查 `abort`，被新查询取代即提前结束；被取代的响应不写缓存 |
| P1 无结果缓存 | `Manager` 增加 32 条版本化响应缓存（key = limit/query/enrich/indexVersion：delta 变化、状态变更、索引替换都会自增 `indexVersion`），退格/重复输入直接命中；缓存响应返回副本头（Items 只读） |
| P1 前端 36ms 防抖直接触发全盘扫描 | 桌面搜索仍 36ms 防抖并立即渲染；磁盘查询延迟 120ms 再发起（`runBackendSearch(opts, driveDelayMs)` + `mergeDriveSearch`）；等待期间空态提示「正在搜索磁盘索引...」，快速连续输入只保留最后一次查询 |
| P2 `go vet` unsafe 提示 | `mmap_windows.go`（MapViewOfFile 返回值）与 `hotkey_windows.go`（钩子 lParam）改用 `ptrFromUintptr` 辅助转换；`go vet ./...` 现已全部无输出 |

**验证（本轮）**

- 200k 条全部命中 `"a"`、`limit=200`：**39.6ms → 1.64ms/次**（临时基准已删除）；100k 单命中 `1.07ms → 1.04ms`
- `go test -count=1 ./...` 全通过；新增 `TestMappedIndexRefCountDefersUnmap`、`TestMappedIndexConcurrentDeltaSearch`、`TestMappedIndexHeapKeepsTopScores`
- `go vet ./...` 无输出；`go build ./...`、`pnpm run typecheck`、`node --test tests/searchMerge.test.mjs`（22/22）、`pnpm run build:web` 通过
- headless Chrome 预览实测：文件 Tab 输入 `chrome` 时先出现桌面空态并提示「正在搜索磁盘索引...」，约 120ms 后合并出 `chrome_100_percent.pak`；快速连续输入 `c→chrome` 最终只保留最后查询结果；应用 Tab 仍正确合并为桌面 `Google Chrome`；无控制台错误

**仍未做（后续可选）**

- 索引格式 v3（预折叠小写名字 + `bytes.Index`）、目录 depth 预存、建库期 GC 放宽、重建阈值/时间窗合并——需要改 `.idx` 格式或较大调参，留待后续单独排期
- `optimization-review.md` 里的非磁盘项（Idle Destroy 默认值/口径文案、置顶/分类全量重扫、图标 LRU、`FirstSeen` 清理）未在本轮改动

## 四、验证记录

- `go test ./internal/...`：`config` / `desktop` / `driveindex` / `hotkey` / `search` 全部 ok。
- `go test ./internal/driveindex -run TestMmapSearch100k -v`：100k 条、单命中 `1.07ms`。
- 临时宽泛查询基准（200k 条全部命中 `"a"`，`limit=200`）：`39.6ms/次`（44 次迭代平均，基准文件已删）。
