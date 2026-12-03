# P0a：播放头分割入口一致性

2026-11-14实施，2026-11-15收尾；同一长任务R485–R488，生产扩展 **0.96.402**。A17/A18继续开放。

## 改动与原因

此前B键和属性“切开”在片段中点切分，右键在播放头切分；焦点在片段时另有局部B拦截，同样切中点。现在属性按钮、B键、右键统一为“在播放头分割”，共用应用层planClipSplit，按明确的时间轴整数帧生成同一blade命令；刀片点击按鼠标位置调用同一校验。

播放头在片头、片尾、片段外或非整数时不提交；缺选择、锁轨/锁片有中文原因。按钮与右键项在无效位置禁用，title说明原因；B非法位置只显示提示，长按重复键不排队分割。保留B/C现有键位，B为所选片段播放头分割，C为刀片工具；没有新增模式或另一个Timeline。

## 门禁和产物

- typecheck、375项UI测试（新增5项明确帧位置/边界/无选择/锁定/1帧片段）、Vite build、Agent前端check:ui均exit0。
- 生产18181 Gateway：预检、工程validate、Go tests100.489s/build、package、包validate、candidate.save、extension.test passed。
- 生产宿主单插件本地启用402并Ctrl+F5；最终源码/包/启用目录142资源同源。SHA256 `5539cd6511d5a1193c233992974744ae440482777c88245c08bb50a0f1d97d6c`。
- 最终包 `%LOCALAPPDATA%/HiMindAgent/plugin-drafts/com.himind.media-workbench/0.96.402/com.himind.media-workbench-0.96.402.hmpkg`；启用目录 `%LOCALAPPDATA%/HiMindAgent/plugin-development-versions/com.himind.media-workbench/5539cd6511d5a1193c233992974744ae440482777c88245c08bb50a0f1d97d6c`。
- 宿主Rust未改，未重建、替换或重启Agent。无commit/push/publish。

## 真实生产e2e

pytest/pywinauto连接现有窗口3673844“自媒体创作台”、PID24844；现有R27已保存第30版。所有测试写入为timeline.apply返回的临时预览（persisted=false），没有点击保存，每次分割立即一次Undo恢复。

最终6/6通过（31.81s）：

| 路径 | 期望与实际 |
| --- | --- |
| 属性按钮→第23帧分割→Undo | 80帧片段变23/57帧，右段从23帧开始，片段数6→7→6，回到无dirty |
| 聚焦片段→B→Undo | 相同23/57帧，仅提交一次；不再被局部keydown切中点 |
| 片段右键→在播放头分割→Undo | 与按钮/B相同结果，一次撤销恢复 |
| 播放头0/80/139 | 按钮禁用；B不写入，片段集合不变、无dirty |
| AI输入框/快捷键弹窗中输入B | 不触发剪辑，输入原文恢复，未请求AI |
| 402全屏入口回归 | 编辑器真实DOM0,0/1536×960=viewport，退出后保留片段集合与无dirty |

新增按钮真实DOMleft1232/right1336/104×32，位于1536px视口内；截图显示属性操作区正常换行。不是截图估算。宿主外部蓝色角色和ToDesk遮挡保留，未干预，不外推遮挡范围视觉结果。

首轮在setup选择R27超时：硬刷新进入了宿主当前himind-short-video工作区，没有执行测试剪辑。通过真实“切换工作区”目录选择器选择现有himind-extensions后全6项重跑通过，没有建新目录、profile或Agent。失败JUnit/日志保留attempt1-wrong-workspace。宿主恢复工作区后搜索异步导致一次行等待超时，重新取现有UIA行并Invoke完成恢复，不重启服务。

结束时恢复himind-extensions / R27 / Timeline第30版、播放头139、原片段2选择、素材开/属性关、搜索清空、项目侧栏收起；宿主恢复himind-extensions/媒体资源库详情，创作台保持前景。授权保存后54保护文件重新hash未变，测试未保存。原件 `evidence/r487-split402-e2e/`，最终资源/保全 `evidence/r488-final402/`。

## 范围与后续

本批只关闭分割入口的帧位置与边界路由子项。未将剪映专业版CG01或整个A18标完成；Shift Delete、波纹工具拖动、固定15帧的秒值、多轨同步/锁轨原子性、拖放意图与吸附、保存重开/恢复仍开放。锁定分支有语义单测，本轮未在真实项目上切锁状态造样本。

额外源码风险已登记：现有timelineBlade右段SourceInFrame未乘speed，左段SourceOutFrame未截到切点；变速分割及颜色/转场/关键帧连续性还需独立整改和样片核对。本次1×片段命令一致性通过不证明这些分支成熟。完整Resolve方括号快捷键及多轨自动选择/同步策略没有在本批开放。

401完整全屏六项与R484独立24/24原件继续有效；402本轮对全屏入口做了回归，没有把旧原件冒作402六项全屏全覆盖。详见 `media-studio-editor-fullscreen-2026-11-14.md`。

生产保持PID24844 / 18181 / profile production，Agent0.3.93 release/0173691，`C:\Users\mrma6\AppData\Local\HiMindAgent\versions\0.3.93\himind-agent.exe`。只改himind-short-video应用层，媒体领域不进入Agent Core。

局部备份 `evidence/r486-split-command402/before`、rollback.json；当前变更精确diff在 `r488-final402/scoped-split.patch`。保留既有dirty，不整体回滚。用户排除窄屏/读屏/200%及穷举专项，未执行；本轮全程Gateway+e2e，没有使用computer-use。
