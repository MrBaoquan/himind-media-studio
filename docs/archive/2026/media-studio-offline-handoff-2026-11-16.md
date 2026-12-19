# 本地精剪交换包与 Resolve 在线操作分离

同一长任务 R755–R758，production 插件 0.96.454。修复在 Resolve 未运行时无法准备本地交换包的问题：本地准备只要求时间线已保存，发送继续要求 Resolve 在线。FCPXML 同时保留 `30000/1001` 有理时基、绝对入点和既定 Solo 音轨语义。

## 门禁与制品

- UI 类型检查、469/469 测试、Vite 构建与宿主 `check:ui` 通过。Vite 仍有既有大 chunk 提醒。
- production Capability Gateway 的 `extension.plugin.validate/build/package`、候选测试/确认与 `extension.test` 通过；完整 Go 测试 112.726s。
- 通用 transport probe 返回 `unsupported media workbench capability`，候选系统把可识别的错误响应判为传输通过；该 probe 不作为业务正确性证据。真实交换包准备另有界面与文件证据。
- 源码、active 目录与包内 144 个资源逐项 SHA-256 一致；宿主包与 Gateway 包 ZIP 内容一致。宿主包 SHA-256 `e2bb1fb9c8544a3135229d366f51689296194e05177aeb9fb5a6d48c052a316a`，Gateway 包 SHA-256 `3f3fdcb1aacf2bf0c3c73a90c2061872f5f64685ea4d2a7ff15705af81224e07`。

## 真实生产验收

通过现有 Agent 主窗口快捷入口重开创作台，仅关闭旧插件子窗口以释放旧资源；Agent 未重启。选择既有 `himind-extensions` 工作区的“R749 导出绝对时序验收”，从“更多 → DaVinci 精剪”进入。

最终一次完整链 9.262s：界面显示 Resolve 当前不可用，准备按钮可用，点击后真实生成 `nle-1794822627374563100` 交换包，显示“精剪包已准备”，发送按钮保持禁用。FCPXML 为 150 帧、`1001/30000s` 每帧、`1001/200s` 全长，含 3 条所需音频片段。没有发送到 Resolve、启动 Resolve 或调用 `delivery.publish`。

R749 第 2 版时间线前后 SHA-256 均为 `4ac33c2578987bb04691e89a7b398ba98dc66d1abe23297266b04fd94f7fbfdd`。截图、UIA 原件和独立哈希复核见 `.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r757-offline-handoff-gate/` 的 `11-offline-prepare-enabled454.png`、`12-offline-prepared-send-disabled454.png`、`offline-e2e-result.json`、`resource-hashes.json`、`summary.json`。

实例：PID 37440，18181，profile production，Agent 0.3.93，`C:\Users\mrma6\AppData\Local\HiMindAgent\versions\0.3.93\himind-agent.exe`；新创作台窗口 3474640，主窗 22417856，均保持运行。

## 未完成与限制

首次旧视图和两次测试驱动失败保留，第一次误截 Codex 的 `panel-offline-old-view.png` 不计为生产证据。原生 UIA 边界已记录，DOM 几何未验证；没有 CDP，未为调试重启宿主。在线发送/渲染/回导未在本批重新执行。

离线准备完成后页脚仍提示“下一步发送”，应改为启动 Resolve 并重新检测；交换包版本失效及外部修改后的操作保护继续审查。字体有界目录已验，真实对白/歌词识别仍受无 ASR Provider 阻塞。A17/A18 继续开放，本批不替代实时合成、复杂工程、导出控制等剩余验收。

回滚点是该证据目录 `before/` 的逐文件副本；不整体回滚既有未提交改动，不 commit/push/publish，媒体模型仍在应用层。
