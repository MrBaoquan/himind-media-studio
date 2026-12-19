# 文本属性输入安全（0.96.423）

同一长任务R599–R604，UI87。此前422已完成精确音频控件17/17、独立73/73，本批继续修普通文本编辑的确认/取消语义。A17/A18保持开放。

## 问题与实现

422真实审计：字号64改72后Esc关闭属性却留下未保存修改；Enter仍聚焦且未提交。文本内容Esc同样关闭属性并提交。各项只撤销本轮明确编辑，R27r46 clean与54业务文件保全。原件r599/result.json及截图；首次按Edit标题寻找等待超时，改UIA name谓词后完成三分支，未把驱动等待当产品缺陷。

423文本五个数字字段统一复用NumberField：Enter确认、Esc恢复，范围/空值提示贴近字段；同值不产生修改。开始/时长输入归一到工程帧，同帧秒数无重复编辑。文本内容Enter换行、Ctrl+Enter确认、Esc丢弃当前草稿；Tab失焦仍确认。原生全屏退出先恢复未确认内容，再恢复焦点，避免退出时blur误提交。保持现有紧凑字号/颜色/字重和位置图标，不新增媒体模型或第二Timeline。

## 验证

421项UI测试、typecheck、Vite build、Agent frontend check:ui通过；生产Gateway validate/build/package/candidate/test通过，Go101.655秒。宿主/Rust未改、未重建替换或重启Agent。

真实production单次10/10，83.203秒，独立只读44/44。真实路径为“文本”→选择已有条目→文本属性；覆盖五字段原值导航、字号Enter提交及监视器实际字体比例、五字段Esc、空/越界错误、内容Esc/空文本、Enter换行/CtrlEnter确认、Tab确认、同帧no-op与开始/时长各一次Undo、数字和内容两种原生全屏Esc，以及音频数字输入回归。

普通桌面真实DOM1100×760 CSS px、DPR2；五个数字输入在属性页横向边界内，输入高≥28px。图片与UIA原件r602的01–10及99-restored-r46，JUnit与restoration.json保留。全屏使用系统既有行为，不通过重启或新Agent模拟。

## 制品与保全

当前生产启用0.96.423，包SHA256 `61f7e36f1b4098cf23ea49569624d8d3f27dcb8bb047f59b20d8aa9b43f1234c`。142资源源码/包/active同源，Gateway与宿主包条目相同；r603/summary.json记录实际启用包与路径。54业务文件未变，R27第46版8片段、原4帧转场和“输入文本”保留，无测试保存。旧4项保存授权不用于新修改。

PID37440 / 18181 / production / 安装版Agent0.3.93 release/0173691保持运行；可执行文件C:/Users/mrma6/AppData/Local/HiMindAgent/versions/0.3.93/himind-agent.exe。局部4文件备份r600/before，精确补丁r603/scoped-text423.patch，不整体回滚其他dirty，不commit/push/publish。

本批只关闭普通文本输入安全。字幕文稿/批量编辑、实际输入法组合、文本缩放旋转、保存重开与预览导出像素等价仍未验。用户排除的窄屏/读屏/200%/尺寸主题与纯键盘穷举不恢复；36编号矩阵仍14已验21部分1移出，累计87发现。
