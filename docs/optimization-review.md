# DeskMagnet 优化评审（"反重力"产物）

评审方式：静态通读主要链路。命令执行（构建/测试）在本工作区被 Windows 文件权限挡住（pwsh 报 `SetNamedSecurityInfoW failed (Win32 5): grantWrite(...)`），未跑 `go test` / `tsc`；以下结论均可在源码定位。

结论一句话：**方向对、手艺细、文档诚实；但优化偏"单点极限"，把复杂度推到了并发与生命周期的边角。先补 3 个崩溃隐患（改动都不大），再谈体验和算法。**

---

## 一、做得确实好的地方

1. **零 GC 全盘索引**：`.idx` 用 `CreateFileMapping`/`MapViewOfFile` 映射到 Go 堆外（`internal/driveindex/mmap_windows.go:116-151`、`index.go:46-59`），按需分页、不占 GC。构建用流式写盘（`index.go:61-107` + `streamScanDirectoryTree`，`internal/driveindex/manager.go:587-696`），峰值 Go 堆与盘大小解耦。
2. **多关键词目录级掩码**：同目录连续文件复用 `cachedDirMask`，token0 不在目录也不在名字时 O(1) 拒绝（`index.go:570-631`），命中池有界（`addCandidate`）避免无界内存。这是懂行的写法。
3. **图标管线**：singleflight 去重 + RAM/磁盘/提取三级缓存 + 本机 HTTP 并行取图 + 提取并发限 2（`internal/desktop/icons.go:61-92,169-278`）+ 池化浮点缓冲做 EDT 烘焙。避免每张卡片走 IPC。
4. **前端交互**：36ms 防抖 + `searchSeq` 丢弃过期响应（`src/main.ts:1119-1135,1207-1229`）；卡片 DOM 复用 + 事件委托 + FLIP（`src/main.ts:1502-1610,2396-2411`）。20 条/页的规模下很扎实。
5. **生命周期分层降级**：`SetMemoryTarget(Low)`+`Suspend` → 1200ms 兜底 trim → 45s Destroy（`main.go:845-910`），思路正确。
6. **文档自曝边界**（`docs/release-1.0.0.md`）：把没做完的、没测的写清楚，工程诚实度高于多数同类项目。

## 二、风险与改进空间（按优先级）

### P0 — 正确性隐患（会崩，改动不大）

1. **数据竞争：搜索读到正在被写的 map。**
   `index.go:465` `removedSnap = idx.removed` 是**共享 map 引用**（没拷贝），`deltaMu.RUnlock()` 后 `scanChunk` 仍在并发读（`index.go:663,684`）；而 watcher 的 `recordAdd/recordRemove` 会写同一 map（`index.go:403-428`）。Go 运行时对"并发读写 map"是**直接 fatal**。修：拷贝快照，或整段扫描持 `deltaMu.RLock()`，或改用不可变 delta 结构。

2. **用后解映射：搜索途中 mmap 被 Unmap → 访问违例。**
   `Manager.Search` 在 `RLock` 里只拷了 `idx` 指针就放锁（`manager.go:247-263`）；`runScan`/禁用盘会在持锁时 `idx.Close()` 立即解映射（`index.go:379-385`；`manager.go:514-519,381-384`）。并发搜索读到已 Unmap 地址 = 访问违例崩溃。修：`mappedIndex` 加引用计数（搜索期间 +1，Close 延迟到归零）或 RCU 式延迟释放。

3. **监听溢出被静默吞掉。**
   `mmap_windows.go:262-264` 对 `bytesRead==0` 直接 `continue`；而 `ReadDirectoryChangesW` 缓冲溢出正是返回 0 字节。整盘子树的变更流量一旦超过 64KB 缓冲，变更**静默丢失**，索引悄悄变旧，直到用户手动重建。修：溢出时标记 dirty 并触发 `Rebuild`。

### P1 — 体验 / 指标口径

4. **默认 45s 卸载 UI = 下次呼出冷启动。**
   `IdleSuspend` 默认 `true`（`config.go:74`），收起 45s 后 `suspendIdlePanel` 直接 `oldWin.Destroy()`（`main.go:620-647,905-908`），下次 Alt+Space 走 `createPanelWindow`（`main.go:771-775`）重建 WebView2。`main.go:789` 注释的 "<30ms 唤醒" 只对 `Suspend` 态成立，Destroy 后是**全量冷启动**（WebView2 创建+页面加载通常 150–400ms）。建议：默认关，或保留一个预热池，或把唤醒时延按两种状态分别如实标注。

5. **"待机 0.6MB" 是 Go 堆口径，容易误导。**
   `README.md:91` 写"待机仅约 0.6 MB"，而发布文档自己记录常驻进程树私有提交 **242–275 MiB**（`docs/release-1.0.0.md:14-16,28-31`）。二者不在同一坐标轴（`HeapAlloc` 对 `Private Commit/RSS`）。建议 README 明写口径，否则易被当成虚假宣传。

6. **每次置顶/分类/贴纸/访问都全量重扫。**
   `main.go:299-346` 这些只改一个字段的服务方法都调用 `rescanAndBroadcast(true)`（`main.go:940-985`）：重扫桌面 + `search.Rebuild` 对**每条重算拼音**（`internal/search/search.go:90-203`）+ 全量 `Prewarm`（`main.go:970`）。是 O(全部项) 的重活却只改一处。建议：按 ID 增量更新索引、只广播变更项、拼音按 ID 缓存复用。

### P2 — 算法 / 结构

7. **全盘搜索仍是 O(entries) 线性扫描**（`index.go:453-552`），只是并行化到 mmap。1000 条测到的 8.8ms 不代表百万文件。可做：文件表按名排序后前缀二分 + 首字符倒排/三元组，把常见前缀查询降到亚线性。
8. **候选池满时 O(pool) 找最小分**（`index.go:647-656`）每次命中都扫一遍——换小顶堆。
9. **图标 RAM 缓存 24 条、随机淘汰非 LRU**（`icons.go:340-348`）：一页 20 + 轨道图标会抖动。建议真 LRU 或按页 pin。
10. **GC 调参在瞬时高峰会抖**：`SetGCPercent(25)+SetMemoryLimit(24MB)`（`main.go:406-407`）让 rescan/prewarm 的突发分配引发 GC 尖刺（CPU 抖动），idle 指标看不到。建议构建期临时放宽、结束恢复 + `FreeOSMemory`。
11. **`go vet` 未过**：`internal/hotkey/hotkey_windows.go:182` 的 `unsafe.Pointer`（发布文档已列），建议修或显式豁免说明。
12. **`FirstSeen` 无上限**（`config.go:345-378` 从不清理）：`meta.json` 随桌面项历史持续增大（发布文档实测 5 万项 1.35MB）。建议按最后出现时间清理，保护 pinned/自定义分类。

## 三、建议的落地顺序

1. P0-1（delta map 快照）→ P0-2（search 期间引用计数）→ P0-3（溢出触发重建）。三个都很局部，风险低。
2. P1-4/P1-5：定口径 + 定默认值（一行配置 + 一段文案）。
3. P1-6：增量重扫，收益面最大。
4. P2-7/P2-8：搜索数据结构升级，需要设计，最后做。
