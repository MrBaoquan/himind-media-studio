# 画中画创建与定位 · 0.96.476

画中画副本创建到独立最上层轨道，片段与轨道 ID 避免碰撞；保留原视频与时间区间。完整素材适配画布 32% 框、上/右 4% 边距，兼容原素材尺寸缺省时的实际探测。上层支持就地定位到右上角，主画面属性明确为裁切，上层明确为位置；重置与定位使用紧凑图标。

门禁：501 UI tests、typecheck、Vite、宿主 check:ui、Gateway 完整 Go 134.864s、候选统一门禁通过。没有 Agent 宿主源码变更。

真实生产六组：主画面图标入口、叠轨片段入口、重复创建独立轨道与一次撤销重做、重置/就地定位、锁定/隐藏保护、保存与真实重开。独占测试素材句柄使尺寸读取失败，出现明确错误且无新修改；释放句柄后真实重试成功，撤销回到 clean。实际按钮导出 180 帧 / 30000:1001 fps / 6.006s，13 采样帧中的已知层序、混色、起止边界与核对帧一致。

独立复核 144 资源源码/active/宿主包/Gateway 重打包逐项一致，8 个旧验收工程 SHA 保全。初次 Gateway 包二进制的 VCS stamp 与稍后宿主构建不同（外部已有仓库提交变化）；保留原包和差异，没有冒称首次全等。通过 Gateway 重新打包当前宿主构建，输出 host-audit 包并验证逐资源一致。宿主等待超时、构建期间 UIA COM 失效及补充脚本 AttributeError 原件保留，恢复并修正驱动后完成验收。

生产实例 PID 37440 / 18181 / production / Agent 0.3.93 release0173691，执行文件 C:/Users/mrma6/AppData/Local/HiMindAgent/versions/0.3.93/himind-agent.exe，保持运行。插件激活 SHA b8d63976f1453add376a36e719fd69500480a5892533f70755fe8a0c6e9ea02f。

证据：.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r822-pip-command/summary.json、e2e-result.json、boundary-e2e-result.json、output-e2e-result.json、真实 DOM 与窗口截图。回滚点 before/。

只关闭画中画创建/定位子项。监视器直接拖动、变换动画、蒙版、实时调色/转场及性能和完整创作流程继续开放；A17/A18 不变。未 commit/push/publish 或整体回滚未提交改动。

## 0.96.477 · 监视器直接拖动

选中画中画后可直接拖动；中心/边缘吸附，Alt临时取消吸附。拖动只显示临时画面，释放产生一条update_clip；Esc、失焦、尺寸/全屏变化取消，锁定或播放时保护。真实生产五项通过，单次撤销/重做、保存实际重开、180帧导出及13已知帧采样一致。504 UI、TypeScript、Vite、Agent check:ui、fmt/check和Gateway候选门禁通过；Go本轮缓存通过。独立144资源同源，9旧工程保全。

证据：evidence/r825-picture-drag/summary.json（长任务目录）。历史验收PID37440/0.3.93；R827期间外部换成PID35932/0.3.92 local/fdfcb8d，仍18181/production/原state，477激活未变。本任务没有停止或启动宿主。当前执行文件C:/Users/mrma6/AppData/Local/HiMindAgent/versions/0.3.92/himind-agent.exe，保持运行。下一补角点缩放，再推进关键帧与缓动；A17/A18保持开放。
