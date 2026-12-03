# 时间轴拖动取消与波纹实时预览

范围：同一长任务 A17/A18、CG01/CG02，Windows 生产创作台。仅修改应用层，不增加 Timeline 或宿主媒体模型。

## 生产问题与验收标准

| 编号 | 0.96.414 实机现象 | 改法与判定 |
| --- | --- | --- |
| UI73 | 波纹拖动片尾 −10 帧，按 Esc 后松手仍提交 51→41 帧 | Esc 消耗本次手势，恢复临时几何，松手及随后移动都不得提交；取消不需要 Undo |
| UI74 | 波纹片头 +10 帧时预览入点右移约42.12 CSS px；后续片段原位，松手才跳到新位置 | 波纹片头入点固定，后续同轨按净时长实时移动；预览与提交后的 left/width 差均≤1 CSS px |

复现原件：`../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r546-drag-audit/`。两次审计各自 Undo 恢复 R27 第46版；held 状态均未 dirty。第一版审计脚本未处理诊断节点 testid=null，在按下鼠标前报错，失败日志保留，修正后复现。

## 实现

- `ui/src/features/timeline/clip-drag.ts` 仅计算瞬态几何，原始 Timeline 不变；波纹片头固定入点，同轨后续按净时长跟随，其他轨道保持原位。
- `canvas.tsx` 的片段与选中带共用这份几何。普通片头修剪仍移动入点，移动操作的预览限制在时间轴起点之后。
- 片段手势捕获对应 pointerId，Esc、pointercancel、丢失捕获、窗口失焦和组件卸载均清理监听和捕获。拖动期间隔离其他编辑快捷键，保留现有界面诊断命令。
- 全屏层遇到活动手势标记时让出 Esc；系统全屏变化与 resize 也同步取消拖动，防止退出全屏后松手提交。
- 锁定目标/轨道/波纹后续在开始拖动时拒绝，不显示会被拒绝的锁定片段预览。范围、来源不足和重叠仍由既有应用层命令校验。

依据：现有唯一 Timeline/命令架构；软件界面规范中的用户可控、实时反馈和可撤销要求。用户排除的窄屏、读屏、200%及纯键盘穷举不纳入本批。

## 验证状态

0.96.415 首次真实验收为4通过、1失败：普通编辑取消及实时几何通过，全屏层的捕获监听先消费 Esc，退出后松手仍提交。失败 JUnit、DOM、UIA和截图见 `evidence/r549-drag415-e2e`。核对为测试唯一的 −10帧修剪后，单次 Undo 恢复r46，未保存。

0.96.416 补全全屏手势优先级与 fullscreenchange/resize 同步取消。typecheck、405项 UI 测试、前端构建和宿主 `check:ui` 通过；生产 Gateway Go测试99.972s及候选测试通过。宿主/Rust未改，本批未重建或替换宿主，未重跑Rust；既有bundle体积提醒保留。

真实production单次6/6通过，JUnit84.108s（pytest汇总84.14s）；只读原始DOM/UIA/JUnit和新鲜哈希独立复核33/33：

- 波纹片头/片尾各缩短及延长10帧，4组预览与提交的left/width差≤1 CSS px，片头入点固定，同轨第三段同步移动；其他轨道不动。每组一次Undo恢复。
- 普通移动、普通片头/片尾、波纹片头/片尾5种手势均在Esc后恢复原几何，继续移动和松手不提交，不需要Undo。
- 原生窗口失焦取消后，下一次拖动可以提交且一次Undo恢复；锁轨时不显示误导预览、不发生局部修改。
- 全屏预览/提交一致，Undo/Redo/Undo通过；Esc取消不提交。无选择切换工具无编辑，正常Esc清空选择仍有效。

原件：`evidence/r552-drag416-e2e`；制品与保全：`r553-drag416-final`；独立复核：`r554-drag416-review`。生产PID24844、18181、profile production、Agent0.3.93 release/0173691，安装路径为 `C:\Users\mrma6\AppData\Local\HiMindAgent\versions\0.3.93\himind-agent.exe`，保持运行。

最终启用包SHA256：`f9678070542e5cf574b7cb90341e8a571a5b1a836283b7f324cfb53d158beba9`，142资源源码/包/active一致、54业务文件未变、R27r46 clean。Gateway包与宿主重打包容器SHA不同，但143个条目（含checksums）字节完全一致，见`gateway-vs-enabled-package.json`；以上以实际启用包为准。

## 保全与遗留

局部备份：`evidence/r547-drag415-implementation/before`与`r550-drag-fullscreen416/before`；精确5文件补丁：`r553-drag416-final/scoped-drag416.patch`。只回退本批修改，不整体还原现有未提交修改。用户保存授权已经消费于R27r46，本批不保存测试修改。

本批不关闭完整 CG01–CG14。跨轨同步、关联音画移动预览、来源不足/重叠预览提示、转场/轨高/框选等其他手势取消、保存重开、字幕批量及文本像素等价仍需后续验证。`pointercancel`/组件卸载等清理有实现，但不得在未触发真实分支时宣称生产验收通过。
