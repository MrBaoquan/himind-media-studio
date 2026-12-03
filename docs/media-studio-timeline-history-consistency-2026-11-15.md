# 时间线保存历史一致性（0.96.429）

同一长任务 R640–R650，UI88。本批修复批量保存历史指向不存在的未来版本；0.96.429 已从现有生产宿主入口启用并刷新。A17/A18及完整版本恢复能力仍开放。

## 问题与改动

428字幕保存重开审计发现快照第62版，但最后日志指向第66版。`timelineSaveCapability`把最终快照版本传入日志，日志又逐条加index，导致五命令保存57记为57–61、恢复保存62记为62–66。旧日志前缀保全已通过哈希确认，该问题不是额外未知编辑。

429将日志每条revision关联到实际提交的快照版本。同一原子保存的命令保持原顺序和内容，共享该保存版本；内存预览中的中间版不作为已保存版本。未改API字段、未改历史日志、未增加媒体领域模型或第二Timeline。

新增回归覆盖普通/归一化快照版本、三命令批量保存、第二批连续保存、版本冲突拒绝及快照/日志不变、旧日志前缀保全和日志Capability返回。保留既有并发一次提交及写日志失败回滚测试。

## 门禁与生产验收

生产Capability Gateway预检、validate/build/package/candidate/test全部通过，Go全量测试103.699秒；gofmt无输出，Agent frontend `check:ui`再次通过。429的UI打包资源与已验428字节相同，继续引用428的425/425 UI、typecheck/build和字幕10/10。宿主/Rust未修改，本批未重建或替换Agent，未新增Rust门禁运行。

真实pytest/pywinauto路径为“4剪辑→已有文本→文本属性→内容/字号→保存修改→刷新→重新进入剪辑”。空文本就地提示，快照和日志不写入；首批两个字段保存第68版，日志[68,68]，刷新后监视器及属性显示新文本和字号68；恢复两个字段保存第70版，日志[70,70]，刷新后监视器显示原标题与字号64，字幕仍并存。

验收跨轮完成，未宣称整条路径单次套件全过。R643旧数字控件重建引发COM失效，finally通过真实UI恢复并保存第66版；四条清理命令都关联第66版。R644首批保存/重开通过，恢复阶段焦点等待失败；R645改用原生UIA SetFocus+真实Enter完成第70版保存，刷新后项目加载重置导航至概览而等待失败。保留三次原始失败JUnit；读取实际概览状态后，R646重新进入真实剪辑页，最终重开验证1/1（8.080秒）通过。失败没有被改写为成功。

R648143资源同源/业务保全/精确补丁通过，R649独立只读30/30通过；复核原始DOM、UIA错误提示、实际保存字段差异、快照与日志版本及制品哈希。原件相对现有长任务目录：

- `evidence/r642-command-log429-candidate/`：Gateway请求、返回、制品哈希。
- `evidence/r644-command-log429-e2e/`：空文本、首批第68版及首次刷新读回。
- `evidence/r645-command-log429-restore/`：恢复保存第70版、日志四条、刷新及失败原件。
- `evidence/r646-command-log429-reopened/`：最终监视器DOM、截图、通过JUnit与clean恢复记录。
- `evidence/r648-command-log429-final/summary.json`、`evidence/r649-command-log429-review/independent-review.json`：最终审计与独立复核。

## 保全、制品与回滚

从本批第66版基线看，54业务文件中52字节不变；Timeline第70版与原数据仅revision不同，命令日志仅追加四条[68,68,70,70]，原前缀字节不变。项目保留8片段、原字幕和普通标题、原位置和样式，dirty=false。旧有日志错误不自动迁移；不得据此宣称全部历史可重放或完整崩溃恢复已验。

Gateway包SHA256 `d6dfaa1ba2afdb9f795d2a33e422c38d5a63e71ad6bc900c58d8a69431c25a7c`；宿主实际启用包SHA256 `137f9ade300fd01249defa4a4c2ca2686f00fdaf4d65e8de483c6528c1d340d0`。ZIP元数据不同、条目内容相同；143资源源码/包/active逐项一致，与428相比仅plugin.json和应用二进制不同。实际包 `C:/Users/mrma6/AppData/Local/HiMindAgent/plugin-drafts/com.himind.media-workbench/0.96.429/com.himind.media-workbench-0.96.429.hmpkg`。

源码2修改+1新增，局部备份 `evidence/r641-command-log429-fix/before/`，精确补丁 `evidence/r648-command-log429-final/scoped-command-log429.patch`；不整体回滚既有未提交改动。所有当前项目为测试，按用户持续授权自主保存/编辑/刷新，不再逐项询问。

生产PID37440 / 18181 / profile production / Agent0.3.93 release0173691持续运行；可执行文件 `C:/Users/mrma6/AppData/Local/HiMindAgent/versions/0.3.93/himind-agent.exe`，宿主22417856、创作台7999858。未停止/重启/替换/另起Agent，未使用18082，未commit/push/publish。

## 剩余范围

UI88只关闭后续保存的日志版本引用错误。历史自动迁移、完整项目/创作稿/Timeline版本链与异常恢复仍开放。字幕识别、SRT导入与批量编辑/样式、字体字形一致、动画、文本缩放旋转、连续变速、原声/响度/ducking及长时同步继续推进。累计88发现，矩阵仍14已验/21部分/1移出，A17/A18继续开放；窄屏、读屏、200%及组合穷举继续排除。
