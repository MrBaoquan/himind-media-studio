# 字幕导入与空轨道稳定性实施

同一长任务 R651 起，属于 CG07/A18 的字幕能力增量；A17/A18 保持开放。当前验收进度以同任务 state.json 和下列原始证据为准。

## 改动

- 三个原“导入项目字幕”入口统一为“导入字幕”，可选 UTF-8 SRT 文件、粘贴内容或项目字幕。
- 先验证并预览，用户确认后以既有 add_track/overwrite 命令批次新增字幕轨道，单次撤销；保留既有字幕、普通文本、锁定轨道以及预览/导出偏好。
- 时间按唯一 Timeline 的实际有理时基换算；重叠字幕分轨，换行保留；格式、空文本、不足一帧、超出序列结尾均明确阻断，不静默裁短。限制 2 MB/2000 条，SRT 常见样式标签转纯文本，不执行 HTML。
- 项目源字幕先读原始 cues；保留对白源文件回退。没有源文件时在弹窗内给出选择 SRT 的恢复路径；不能因为 Timeline 中已有字幕就推断源文件仍存在。
- 修复旧 attach 预览修改调用方轨道切片的副作用；返回原始 source_cues 供预览独立验证，不用裁切后的结果掩盖越界。
- 0.96.431 修复被通用样式覆盖为 32px 的文本框：真实 DOM 高度104px。弹窗560×577，位置270/91.5，位于1100×760视口内；诊断标记支持直接测量。
- 0.96.432 修复 timelineEditCopy 将空轨道 clips 从[]变成null的问题；连续删除后前端依赖数组而崩溃，已通过非落盘接口复现并新增 wire JSON 回归。媒体模型仍在应用层，未改宿主。
- 0.96.434 修复文稿时间编辑：精确到帧的秒值、不改值失焦 no-op、Enter 确认、Esc/原生全屏取消、空值/越界保留原值，并在 UI 与能力层同时尊重锁定轨道/片段。统一复用 NumberField，数字编辑期间忙状态也禁用。
- 0.96.435 修复首次实机截图发现的精度显示裁切和输入框溢出父标签：正常桌面 DOM 实测字段 112×32，标签宽度匹配且完整包含输入；`3.366667`、`7.333333` 等实际完整可读。

## 门禁与证据

- UI typecheck/build、437 UI 测试、宿主 frontend check:ui通过；宿主未修改，不重建或重启 Agent。
- 432 Gateway 完整 Go 测试102.335s、构建、目录/包校验、打包、候选、extension.test通过；记录于 `evidence/r672-empty-track432-candidate/`。
- 430 首次构建被新增副作用回归拦下，失败原件保留；修复后430/431候选通过。
- 431真实空输入、格式错误、越界、缺源恢复、UTF-8 BOM/CRLF文件选择、多行/重叠预览、整批Undo/Redo、精确帧保存到74以及刷新后字幕合成已有证据，见 `evidence/r667-subtitle431-e2e/`。其finally清理失败，不能宣称单次套件全过。
- 多次原生驱动失败原件保留：WebView子进程文件选择器owner、UIA骨架加载、分片文字、项目异步加载/并行导航与控件重建。测试数据授权允许保存并继续，不再询问未保存测试编辑。
- 432连续删除两条字幕后编辑器存活，清理保存74→78并刷新，原内容恢复。旧431空轨崩溃已关闭；其失败原件仍保留。
- 433修复实机发现的时间轴右键菜单下沿/右沿裁切：按真实尺寸夹入视口，8px边距、超高可滚动，窗口变化或失焦时关闭。菜单保留在剪辑全屏树内。
- 433生产真实单次完整e2e：1套/9项通过，96.78s（JUnit96.735s），涵盖入口、空输入/格式/越界/缺源、真实BOM/CRLF文件选择、多行重叠预览、取消、整批Undo/Redo、精确帧保存刷新、多行监视器合成及真实可见菜单清理恢复。原件 `evidence/r680-subtitle433-full-e2e/`。
- 菜单两轨实测5项全部位于视口，真实点击删除；右下角专项另测1536×890视口下菜单1338/675/190×207，边距8px。SRT输入框104px；当前正常桌面视口验收，不做用户排除的窄屏/读屏/200%。
- 433 Gateway完整Go106.269s、validate/package/包validate/candidate/extension.test、434UI/typecheck/build与host check:ui全过。宿主代码未改，未跑Rust或重建/替换宿主。
- 实际保存版本105→109→113；最终8片段clean，Timeline内容与本轮105基线严格一致，52其他业务文件字节不变，命令日志历史前缀保留，新增导入4命令指向109、清理4命令指向113。较早基线后出现的文本位置/片段测试编辑原样保留，不回滚到70。
- 143资源源码/候选包/生产启用目录完全同源；生产宿主包与Gateway包ZIP全部条目字节一致（ZIP容器SHA不同）。最终宿主包SHA `9a6869016e84c92525d4c597dd35ff15be45ae60f29784ce394e63c2a32b161a`，Gateway包SHA `e8bf884e127c3992203506538c7c457502fc754bf0cc0d9805ec567099abf52c`。
- 独立只读32/32复核真实JUnit、DOM/截图/UIA、精确帧、字幕合成、保全、命令日志与制品。见 `evidence/r681-subtitle433-final/summary.json`、`independent-review.json`、`scoped-subtitle433.patch`。此前所有失败原件保留，只有r680最终一次套件计为单次完整通过。
- 0.96.435 Gateway完整 Go 测试118.184s、validate/build/package/package-validate/candidate/extension.test全过。生产单次完整 E2E 11项/91.48s：六个时间框不改值失焦、空值/反向/序列外错误、同帧归一化、Enter/Esc、Undo/Redo、开始时间编辑、锁定、原生全屏 Escape、DOM几何、保存/刷新/反向恢复。制品和截图见 `evidence/r689-subtitle-timing435-candidate/`、`evidence/r690-subtitle-timing435-e2e/`。
- 保存快照115→116→117，首条字幕时长80→81→80帧，其他Timeline内容严格恢复；命令日志文件字节完全不变，另53个受保护业务文件不变。独立只读复核21/21、143资源源码/包/active同源、Production身份和锁定轨道/片段 Gateway 拒绝证据见 `evidence/r691-subtitle-timing435-final/`。

## 本地边界与回滚

固定 production18181/PID37440/Agent0.3.93 release0173691，程序为 `C:\Users\mrma6\AppData\Local\HiMindAgent\versions\0.3.93\himind-agent.exe`。宿主/创作台 HWND22417856/7999858，保持运行；未commit/push/publish。

局部备份分别位于 `r651-subtitle-import-audit/before/`、`r665-subtitle431-layout/before/`、`r671-empty-track432-fix/before/`、`r677-timeline-menu-audit/before/`；严禁整体回滚已有未提交工作。

## 继续开放

ASR仍未调用或计为完成；文稿面板独立 SRT 导出/回读已由 0.96.436 实施并验收，详见 `media-studio-subtitle-srt-export-implementation-2026-11-15.md`。字幕批量改字/样式/字体、字幕动画、预览/导出字体与像素一致性仍开放。当前不支持 GBK/UTF-16、富文本样式或自动延长序列；导入会给出明确限制。文本缩放旋转、连续变速、音频原声/响度/ducking、长时同步和完整项目/任务恢复继续开放。
