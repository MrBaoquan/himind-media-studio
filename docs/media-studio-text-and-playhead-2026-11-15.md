# 播放头与文本创作整改

同一长任务 R491 起。桌面剪辑页；生产 Agent 24844 / 18181 / production / 0.3.93 release/0173691。

## 问题与产品判断

- UI66：标尺轨道栏仍使用 220px flex-basis，片段区域和竖线按 184px 定位，造成上下 36px 错位；标尺已为 32px，竖线仍从 30px 开始。统一 gutter 与标尺高度变量，并让标尺线覆盖边框接缝。
- UI67：此前只有项目字幕导入、改字、时间调整和导出烧录。入口藏在素材/更多文稿；没有普通标题的添加、属性和监视器文字层。不能将“有字幕接口”等同于“具备文本创作”。

参照剪映的任务划分：**文本负责标题/说明，字幕负责台词与时间，属性负责当前所选对象，监视器负责判断画面结果。** 不新增简易/专业入口，不复制第二条 Timeline。参考能力方向沿用剪映差距报告的官方公开资料，未声称对某个剪映版本逐项实测。

## 本批实现范围

独立“文本”入口→添加文本→时间轴标题片段→文本属性→监视器→成片导出。支持多行内容、字号、颜色、常规/加粗、水平/垂直位置和三种位置预设、起点/时长、删除及原有 Undo/Redo。默认在播放头添加，3 秒或剩余序列时长；相交标题使用另一文字轨，不挤动视频、配音或台词。

普通文本复用应用层 `himind.timeline.v1` 的文字轨道，使用 `role=text` 区别台词，附加 `text_style`；字号以 1080px 画布宽度归一，位置使用画面中心锚点。后端保存与导出使用相同字段，普通文本作为画面内容始终导出；“烧录字幕”只控制台词。字幕导入、对话搜索与粗剪不把标题当台词。媒体模型留在应用层。

标题预览使用微软雅黑；导出使用 libass。两条管线的字形/行距尚未建立像素等价验收，不宣称完整所见即所得。字幕既有烧录路径仍保留，尚未补齐字幕实时合成。

## 后续对齐剪映的批次

| 批次 | 用户可完成的任务 | 必须一起交付的验证 |
| --- | --- | --- |
| 文本基础 | 添加、改字、样式、时长、预览、撤销、导出 | 正常/空态/错误、真实入口；保存重开与预览导出一致性单独核验 |
| 字幕编辑 | 项目字幕与本机 SRT、手动字幕、分割/合并、批量样式；再接自动识别 | 台词准确性、时间校正、可撤销；自动识别需具备明确服务与任务反馈 |
| 排版与精修 | 字体、描边/阴影/底色、对齐、行距/字距、画面内拖动与吸附 | 字体可用/缺失替代、长句与多行、预览和导出一致 |
| 动画与复用 | 入场/出场/循环、逐字效果、参数关键帧、文本模板 | 相同时间基准、边界/复制/分割/保存后效果一致；不用静态假预览 |

花字、动画、模板、自动识别为后续能力；窄屏、读屏及200%按用户要求不验收。R490 已复现的变速分割源映射、锁轨与效果边界问题仍在后续 P0，A17/A18 不整体关闭。

## 构建与验收记录（R491–R505）

生产已本地启用 **0.96.406**，没有商业发布。最终宿主制品 SHA-256：`ba1bb0f5786e014775b5636f6788f3dc039cc741f90348eeca5ef3e95b4ed40b`。

- 类型检查、378 项 UI 测试、UI build、宿主前端 `check:ui`、本批 Go 文件格式检查通过，保留既有 500kB chunk 提醒；未改宿主/Rust，没有重建或替换 Agent。
- 生产 Gateway `extension.plugin.validate/build/package/candidate.save`、包校验和 `extension.test` 通过。406 Go 构建输出：`ok  	himind-plugin/media-workbench	100.185s / ok  	himind-plugin/media-workbench/internal/canvascontract	(cached) / ok  	himind-plugin/media-workbench/internal/himindjsonrpc	(cached)`。请求、结果与候选初包 SHA 在 `r502-text406-candidate/`，最终宿主重打包 SHA 以本报告为准。
- 真实 production pytest/pywinauto **5/5**（33.08s）：播放头6组、文本入口/空态/添加/预览/Undo、多行/字号/字重/位置/时间/空内容与越界字号/结束边界、删除/Undo/Redo、原3条字幕与搜索无匹配/返回文本。
- 播放头帧0/157/230 × 时间轴100%/125%共6组真实DOM：gutter/head均184px，上下线的横坐标和接缝差均≤0.5px。文本左栏280px，时间轴从其右边开始；添加后文本属性与节目文字层实际可见。不是由截图推测几何。
- 样式路径在真实监视器看到“专业文本验收 / 第二行”、80号/常规/顶部居中；开始3秒、时长1秒，结束帧120不再显示。空内容与999号拒绝且保留旧值，406按字段保留错误，避免被别的字段blur清掉。
- Gateway实际导出2秒MP4，`burn_subtitles=false`、未传project_id：0.1秒黑、0.8秒两行金色标题、1.6秒黑，像素最大灰度0/213/0。PNG图像检查确认两行字形可见、颜色为金色，输出 SHA `bd7b7d642a1ff742e111359b711af29ad9c33c32cf9c9aad0e16bb688f8350d7`。
- 142项包内资源/源码产物/显式激活目录三方hash相同；54保护业务文件与最新R27r42基线一致。测试文本全部Undo，未保存测试编辑；恢复播放头0、素材栏开、文本/属性关、非全屏。
- 独立只读复核 **24/24**，重算包/资源/业务/输出hash并审阅原始JUnit、DOM与UIA；详见 `r505-text406-review/review.json`。

早期失败保留：403文本属性的UIA定位超时；404主分支遗漏`data-text-open`导致遮挡，405已修；405随后发现公共校验提示被其他字段清空，406已修。textarea/number的UIA `title`会匹配输入值，脚本改以Name定位；窗口激活使用Win32、输入使用UIA Value及真实Tab。`r494/r497/r500`的失败JUnit与调查原件保留，没有以失败证据判通过。

## 使用入口与验收证据

剪辑工具栏“文本”→“添加文本”；选中文本后右侧编辑内容、样式、位置与时间。左侧“台词字幕”进入现有字幕编辑，支持返回文本。文字对象不显示媒体源监视。

- 实机：长任务 `evidence/r503-text406-e2e/`；图 `04-styled-text.png`、`05-text-validation.png`、`99-restored-r27-latest.png`；真实几何 `seam-measurements.json`。
- 成片：`himind-short-video/evidence/r503-text406-render/text406.mp4` 与 `during.png`；请求、结果和像素证据在 `r503-text406-e2e/render*.json`。
- 制品与保护：`r504-text406-final/summary.json`、`activation.json`、`resource-hashes.json`、`business-preservation.json`。
- 生产身份：PID24844 / 18181 / production / Agent0.3.93 release/0173691；窗口3673844创作台、3543392宿主。程序 `C:\Users\mrma6\AppData\Local\HiMindAgent\versions\0.3.93\himind-agent.exe` 保持运行。
- 最终包：`C:\Users\mrma6\AppData\Local\HiMindAgent\plugin-drafts\com.himind.media-workbench\0.96.406\com.himind.media-workbench-0.96.406.hmpkg`；激活目录：`C:\Users\mrma6\AppData\Local\HiMindAgent\plugin-development-versions\com.himind.media-workbench\ba1bb0f5786e014775b5636f6788f3dc039cc741f90348eeca5ef3e95b4ed40b`。

## 未完成与边界

本批完成普通文本第一阶段，不代表剪映文本全套成熟度已对齐。保存/重开尚未做真实页面验收（已有JSON样式往返测试）；颜色值已由模型/ASS与实际彩色导出验证，系统调色器UI未专项验收。预览/导出字形、行距与描边未做像素等价；既有台词字幕的实时合成、手动字幕创建、本机SRT、分割合并、批量样式与自动识别仍待后续；花字、动画、字体选择和模板未交付。窄屏、读屏和200%按用户要求排除。

R490变速分割源映射3/3复现、锁轨与效果边界，以及其余P0仍保留；A17/A18开放，原36场景14已验/21部分/1移出不变。

回滚仅限本批局部：`r492-text-playhead403/before`、`r495-text-layout404/before`、`r498-text-layout405/before`、`r501-text-validation406/before`及 `r504-text406-final/scoped-text-playhead.patch`。不整体回滚dirty，不commit/push/publish，不启动或停止Agent，媒体模型与唯一Timeline留在应用层。
