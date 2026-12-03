# 字幕 SRT 独立导出与回读验收

同一长任务 `20261108-unified-media-studio-maturity` 的 R693–R695 增量，属于 CG07/A18。此项已完成；A17、A18 与整体成熟度矩阵仍开放。

## 改动

- 新增应用层 Capability `media.workbench.timeline.subtitle.export`，将时间线字幕导出为 UTF-8 SRT 到当前工作区 `.himind-media/timeline/exports/`，生成唯一文件名并返回相对路径、条数、大小和 SHA-256。
- 文稿/字幕面板增加带下载图标的“导出 SRT”入口。导出不写回 Timeline；媒体领域模型与唯一 Timeline 均留在应用层。
- 限制 2000 条与 2 MiB，并校验时间区间、空行和工作区路径。
- 生产扩展启用版本为 `0.96.436`；候选包 SHA-256：`ddcbfe3e7840c51875161d3947bafd48d98f84dbcee743f26bf643181db59e37`。

## 静态门禁

- `npm run test:ui`：438/438 通过；`npm run typecheck` 通过；Vite build 通过（415 ms）；Agent 前端 `check:ui` 通过。
- Production Gateway 的源码校验、Go 全量测试/构建、打包、包校验、候选保存/测试/确认与统一扩展测试均通过。最终 Go 输出三个 package 全绿，media-workbench 测试 119.034 秒；R695 另独立重跑能力描述元数据测试通过。
- `evidence/r693-subtitle-srt-export/go-tests.log` 保留着早期一次描述长度失败原件；候选最终构建 `02-build.json` 为 `ok: true`，输出全量 Go 包通过。没有覆盖或删除失败证据。

## Production 验收

- 使用现有 Agent PID `37440`、端口 `18181`、`profile=production`、Agent `0.3.93`；健康接口为 online。没有停止/重启 Agent，也没有使用 `18082`。
- 真实文稿面板点击导出，生成三条字幕的 SRT；再通过真实原生文件选择器回读。R27 项目 Timeline 时长为 240 帧（8 秒），既有第三条字幕为 220–300 帧（到 10 秒）：原始文件按源值保留 10 秒，真实预览明确报越界并禁用“添加到时间轴”。
- 通过 UI 将该测试字幕结束点临时调整到 240 帧后再次导出；第二份实际文件第三条时间码为 `00:00:07,333 --> 00:00:08,000`，真实预览显示三条字幕且“添加到时间轴”可用。两个预览均取消，测试没有添加字幕；临时时间修改撤销，项目保持 clean。
- 最终只读回读用例单次 `1 passed / 23.905 s`。生产 Timeline revision 117 的前后 SHA-256 均为 `d959b9757248fdb9e4e7e2db8f36c90c6e3efc11057435c71068aa95a4a3745b`；命令日志前后 SHA-256 均为 `663e8f6f20b82e32589628abb36e17b3db92ce2eac7125de1f7e1b1be2179ddb`。最终 UIA 状态 `dirty=false`。
- 截图与 UIA 原件：`evidence/r694-subtitle-srt-roundtrip-e2e/08-invalid-export-readback.png`、`09-valid-export-readback-preview.png`；完整 JUnit 与文件哈希在同目录 `junit-readback-final.xml`、`readback-final-result.json`。

## 边界与遗留

- 导出忠实保留 Timeline 中已有的字幕时间，不自动裁切到序列结尾；因此遗留越界字幕能正常导出，但导入预览会按现有规则拒绝。修正区间后可回读。当前没有自动延长序列或静默裁短行为。
- 导出与回读分别在真实 UI 用例中验证：真实导出按钮确实生成了两份文件；最终单次用例覆盖两份文件的拒绝/接受预览和取消。早期整合脚本因弹窗内 UIA 状态探针、滚动区控件可见性及第二次通知等待谓词返回字符串而非布尔值失败，原始 JUnit 全部保留；不把失败尝试计为通过，也不声称同一套件一次性覆盖完整导出到回读链。
- 未保存项目编辑、未新增字幕轨、未改变命令日志。ASR、字幕批量样式/字体、字幕动画和预览/导出像素一致性仍开放；当前矩阵 14 已验、21 部分、1 项排除不变。

## 证据索引

- R693 实施、Gateway 候选和首次真实导出：`evidence/r693-subtitle-srt-export/`。
- R694 回读脚本、保留的失败 JUnit、真实截图、SRT 文件哈希和最终 production 回读：`../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r694-subtitle-srt-roundtrip-e2e/`。
- 当前工作区原件与边界值：`../himind-extensions/.himind-media/timeline/exports/`；测试前后版本均保留在 R694 证据目录。

## R696–R699 错误恢复补验（0.96.437）

含空行字幕原被拒绝，但技术包装导致界面只给泛化刷新提示；现映射为空行、无字幕、条数/大小超限、无效时间五类中文修正提示。439/439 UI、typecheck、Vite、host check:ui及Gateway全量Go102.505s/候选/统一测试通过。

真实production单次1/1、24.556s：隐藏字幕轨使导出禁用；输入空行点击导出，明确显示“字幕中有空行，SRT 无法保留。请删除空行后重新导出。”且无新文件；删除空行直接重导出成功，实际SRT保留两行文本；两次撤销回到clean，r117与命令日志字节不变。超限等其余四类仅有映射回归测试，未宣称生产逐项覆盖。

R699独立复核143资源source/package/active一致；生产Agent仍PID37440/18181/production/0.3.93，程序保持运行。宿主制品SHA `95571a358abdd798a3c3ebc167bea740a57670f3d2192cf25d5e0bed2e1528c1`，Gateway制品SHA `421fda21288bad3699a3aad62d87c1ad4422b6e198b98bdd944a7c29941fd86f`，ZIP条目完全一致。局部备份r697/before与补丁r699/scoped-recovery437.patch；截图/原始JUnit在r698，复核summary在r699。A17/A18、矩阵14/21/1保持开放。

## R704–R707 空白行保真修复（0.96.439）

438真实界面复现含空格/Tab的空行漏校验：3条字幕被分隔成4块。首次文本未提交的驱动失败不计产品证据；改用确认焦点后的真实失焦提交后，第二次正确暴露导出缺陷，失败JUnit与实际文件原件均保留。

现按行检查空白，含空格、Tab、混合空白、CRLF/CR及Unicode空白均拒绝，且不创建目录或文件；非空缩进和多行仍保留。Go回归覆盖7拒绝、2保留；Gateway全量Go102.530s、439 UI、typecheck/build/check:ui及候选/统一门禁通过。仅改应用插件，宿主Rust未改，本段未重复编译宿主。

439真实单次1/1、23.844s：隐藏轨导出禁用；空格/Tab空行明确中文拒绝，无文件；删除空行立即重导出，3条字幕和两行文本正确；双Undo恢复clean，r117/日志SHA与上文完全相同。R707独立复核143资源同源；439 UI资源与438逐字节一致，几何参考字幕面板报告。

宿主制品SHA `4cbca0ae794a58b3078806260655feea4035639882ec4d330711b4e9369bded3`；Gateway SHA `39dc277602ccec9da2f806025449a3c2ff826f2605a25f3d0bd1fed33c335d84`，ZIP条目内容完全一致。生产仍PID37440/18181/production/0.3.93保持运行，启用目录 `\\?\C:\Users\mrma6\AppData\Local\HiMindAgent\plugin-development-versions\com.himind.media-workbench\4cbca0ae794a58b3078806260655feea4035639882ec4d330711b4e9369bded3`。备份r705/before；局部补丁r707/scoped-whitespace439.patch；E2E/JUnit/截图r706，独立summary r707。ASR、批量纠错/样式、拆合及其他成熟度仍开放，见字幕批量与ASR规格。
