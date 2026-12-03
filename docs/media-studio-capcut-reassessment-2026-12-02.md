# 自媒体创作台剪辑成熟度复评

2026 年 12 月 2 日，Windows 生产创作台 0.97.20。样本《艺路繁华 · 中国舞 02 · 扇舞合拍》为已保存时间线第 16 版，3 段视频、1 条配乐、626 帧、约 20.9 秒。

**现阶段适合课程和系列短片的素材组织、粗剪、基础精修与成套交付。作为剪映专业版的独立替代，成熟度尚不足。** 同一条片子，手工改切点、看完整动态效果、确认封面、保存成套文件，需要在多个状态间切换。用户看到的代理、暂停核对图、已有成片和最终输出，也可能属于不同处理配置或版本。

核对依据包括 0.97.20 真实 UIA 操作与 WebView2 DOM、当前剪辑源码、历史真实导出及剪映官方资料。剪映中国版官网用于确认国内功能范围，CapCut 官方桌面指南用于补充具体交互。没有在指定剪映 Windows 构建、账户和同一素材上计时，不给双方性能或操作效率打分。旧报告里的缺项按当前状态复核。 [上次差距清单](C:/Users/mrma6/Documents/HiMindExtensions/himind-short-video/docs/media-studio-capcut-professional-gap-audit-2026-11-14.md) · [剪映官网](https://www.capcut.cn/) · [CapCut 桌面操作指南](https://www.capcut.com/resource/how-to-use-capcut)

## 高频操作的实际差距

| 优先级 | 环节 | 0.97.20 的体验与原因 | 应达到的验收标准 |
| --- | --- | --- | --- |
| P0 | 播放、暂停和审片 | 真实暂停在第 185 帧显示导出核对图。播放到约第 209 帧时，DOM 记录音视频均在播放，监视器回到代理预览。常规构图、文字和叠轨有交互路径，LUT 与转场的最终观感仍主要靠暂停核对或成片。字幕预览与烧录也由两个开关控制。 | 同版本、同设置下，以正在播放的画面听看切点、LUT、基础叠轨、字幕、转场和配乐时序。可以先提供 5–10 秒区间效果预览，改动后自动失效。区间预览无需生成正式成片。在两个剪接点用相同帧号核对导出画面，状态明确告知正显示哪种效果。 |
| P0 | 素材入轨、裁切与同步 | 已有分割、刀片、吸附、拖边、同轨波纹、插入/覆盖、多选、框选、锁轨、Undo。素材库拖放使用内部素材引用。素材库的「加入当前项目」还会加入现有时间线，若只是整理素材，需要明确「仅导入」的入口。同轨波纹不会同步其他轨道，显式 A/V 联动已有，属性区的快捷联动取第一条重叠的其他轨片段。实测分割按钮在第 270 帧把 195 帧片段分成 88/107 帧，一次撤销恢复。播放头滑块仍有焦点时 B 未触发，焦点移到片段后同键触发。 | 落点先显示目标轨、入点、插入或覆盖与受影响对象。把「吸附」「主轨补空」「字幕和音效跟随」做成彼此可见的独立行为。删同一段时，可选择保留整段 BGM 节拍，同时让对应字幕和音效随镜头移动。锁轨提前提示，一次动作一次撤销。 |
| P0 | 窄窗与连续操作 | 1536×912 视口中，外侧项目栏 254px，编辑器另给媒体和属性预留 280/360px，中央约 634px。竖屏节目画面约 100×178px，监视器到时间线中间还有 AI 操作区域。757×493 时剪辑区滚动溢出 269px，时间线初始顶边 y=563，视口底为 y=493。 | 在测得的窄窗下，默认即可同时看到节目画面、时间标尺、播放头和主轨部分。左侧根据需要展开，属性从当前选择进入，保留面板局部滚动。验收时实测 DOM、拖切点和连续播放，不以整个文档没有横向滚动作为唯一标准。 |
| P0 | 封面与交付 | 「视频／封面」是主入口，逐帧选封面、后台取消和已有视频复制都已具备。实际项目登记 8 条视频，最新一组视频与封面绑定正确。新渲染产生新的产物 ID，勾选附带封面而无这条成片对应的封面时，流程停在产物库，需确认封面，再从已有成片保存配套文件。恢复后台任务完成目前也落到产物库。默认时间戳文件名让多次交付难分辨。 | 导出页默认显示当前版本的视频和封面，清楚提示可用、缺失或已过期。当前版本产物满足参数时可直接交付，失败可重试保存。封面可以先选定版本和帧，最终用实际输出核对绑定。文件名可设，重名时提供替换或另存，历史记录可追溯。 |
| P0 | 画质与规格反馈 | 同为 1080×1920、20.9 秒的两份成片，视频码率约 8.25 和 22.07 Mbps，分别约 22.1 MB 和 58.4 MB。默认看到的是平台预设，难以预先判断输出差异。3 个手机原片以 1920×1080 编码并标记旋转 −90°，显示为 1080×1920，检查仍提示尺寸低于目标及画幅不符。 | 规格检查使用显示方向和真实缩放比例，再分别说明源画面、代理、导出压缩。预设旁显示实际尺寸、帧率、格式、质量与估算大小，核对清晰度可先看局部短段。保留高质量母版与平台预设。 |
| P1 | 字幕与口播 | 已有本机/服务转写、识别范围、逐条校正试听、SRT 导入导出、拆合和查找替换。现场读取本机运行时显示 small 模型就绪，样片以配乐为主，本轮没有重新转写。主要差距是识别后的集中批量精修、样式全局与局部覆盖、字幕预览与导出规则，以及从文稿直接删口头词并带动真正的镜头和声音。 | 用 3 分钟口播从识别、统一样式、批量改字、个别断句、重排切点走到最终烧录。默认字幕策略可在导出首屏确认。核对字体和位置、文本/视频/声音联动。 [剪映](https://www.capcut.cn/) · [CapCut 桌面字幕](https://www.capcut.com/resource/how-to-add-subtitles-in-capcut) · [批量字幕帮助](https://www.capcut.com/help/batch-edit-to-recognize-subtitle) |
| P1 | 音频 | 有波形、轨道和片段音量、正增益、淡变、电平、Solo/Mute；导出有响度规范和对白压低配乐。当前音轨试听主要是增益和淡变，视频监视器静音播放，不能由此推定所有源视频原声和最终母带都可试听。剪映公开提供降噪、人声处理、响度统一等。 | 从视频原声开始，能明确保留、分离或静音。能试听降噪、自动压低和最终母带，并检查 3 分钟首尾音画同步。 [剪映](https://www.capcut.cn/) |
| P1 | 调色、转场、关键帧和速度 | LUT 卡片、调色关键帧与跨片复制已有。剪映公开提供 HSL、色轮与曲线。创作台可调亮度、对比、饱和、Gamma，尚无同等局部调色和经验证的片段增强链。转场主入口是淡入淡出，连续画面缺效果核对。静态构图和画中画已有，通用变换动画和基础蒙版缺口明显。「速度曲线」会按固定 1→2→1 请求拆段，缺可编辑的连续速度图。 | 优先覆盖同场景镜头曝光/白平衡统一、滤镜强度与前后对比、真正相邻时域的溶解预览、可视位置/缩放/透明度关键帧、可撤销的自由变速、基础蒙版与羽化。逐项核对暂停/播放/导出。 [剪映](https://www.capcut.cn/) · [CapCut 桌面指南](https://www.capcut.com/resource/how-to-use-capcut) |
| P1/P2 | 工程规模、恢复与专业扩展 | 有预加载、代理、可见区片段渲染、明确保存、时间线版本检查和本机草稿。素材 Blob 按块读取后重新拼整文件，URL 缓存有 80 条淘汰，独立 Blob 数据缓存没有跟随这处分支淘汰，源码上存在长会话内存风险。项目重开、离线重关联后的表现和多轨长工程上限缺当前验证。剪映官方明确列出多机位、多时间线。 | 先在参考机做 3–5 分钟项目的时钟、内存和恢复基线，再决定多机位、复合片段、多时间线、硬件编码与资源库规模。记录切点首帧延时、掉帧、峰值内存、保存重开及导出状态恢复，用真实样本和测量区分性能与功能。 [剪映](https://www.capcut.cn/) · [CapCut PC 代理与快捷键说明](https://www.capcut.com/resource/pc-professional-video-editor) |

时间线的快捷键和流程优先对齐结果：在按钮、右键和键盘使用相同作用域，明确吸附和跟随差别。CapCut 官方桌面资料把导入、分割、转场和导出组织在同一个流程里，也明确区分轨道磁吸与自动吸附。中国剪映的具体键位仍以安装版本和设置为准。 [CapCut 桌面入门](https://www.capcut.com/resource/capcut-desktop-download) · [CapCut 官方分割指南](https://www.capcut.com/features/how-to-split-a-video-capcut-workflow)

## 下一批怎么收敛

1. **先消灭为核对画面而导出的次数。** 从《扇舞合拍》两处切点做可播放的区间效果预览，把代理清晰度和效果模式明确分开。修正旋转规格误报，同一输出设置可让编辑者直接判断字幕、调色、转场和画质。
2. **把剪辑留在一个工作区。** 优先打通镜头拖放、边缘修剪、主轨补空、字幕/音效跟随和保留 BGM 节拍，确保常用面板同时可见。先用 20–60 秒样片按同一脚本跑一遍，记录每步点击、撤销以及恢复结果。
3. **把视频和封面变成一个交付对象。** 在选封面、确认、保存和打开文件的位置始终指向当前视频版本。新版本及覆盖由用户主动选择。复用当前版本已有结果，允许只重试未完成的封面或保存步骤。
4. **再补短视频高频精修。** 先做口播批量字幕、原声与配乐处理、少量可预览转场、基础关键帧和变速。多机位、高级抠像、宽色域与多层合成按真实项目需求排序，已有 DaVinci 精剪交接可覆盖部分复杂制作。

创作台值得保留的产品方向是来源和授权记录、可复用系列资产、AI 粗剪先预览差异、时间线版本与视频/封面的关联。剪映同样有 AI 剪辑，需用「AI 粗剪后人工修正切点、字幕和调色，再请求一次只改指定片段」验证创作台的人工编辑保护。对于《艺路繁华》，最有价值的指标是同类下一期复用同一素材筛选、调色、标题和封面风格所需的手工操作数。

## 取证与范围

- **真实界面**。Win32 窗口「自媒体创作台」，生产 PID 24036、端口 18181、profile production，宿主为 0.3.94；应用通过能力描述核对为 0.97.20。真实验证了剪辑入口、播放/停帧、调色属性、视频和封面入口。若干首次脚本在窗口聚焦、键盘选中状态或诊断捕获失败，后续分段补齐上述证据。使用分割按钮及 B 的焦点测试均撤销且未保存。全屏按钮追加验证未获取可确认的退出状态，未据此评价全屏能力。 [暂停画面](C:/Users/mrma6/Documents/HiMindExtensions/.codex-temp/inspector-ux-20261202/editing-audit-pause-frame.png) · [播放界面](C:/Users/mrma6/Documents/HiMindExtensions/.codex-temp/inspector-ux-20261202/editing-audit-play-proxy.png) · [分割结果](C:/Users/mrma6/Documents/HiMindExtensions/.codex-temp/inspector-ux-20261202/editing-audit-split-observed.json) · [封面页](C:/Users/mrma6/Documents/HiMindExtensions/.codex-temp/inspector-ux-20261202/editing-audit-export-cover.png)
- **真实几何**。宽窗编辑器 x=254–1530，内边距左 280、右 360，时间线 x=535–1169、y=590–883，节目画面 x=801.9–902.1、y=255–433。窄窗编辑器 x=0–757、y=144–465，时间线 x=0–747、y=563–733，初始滚动为 0。编辑区时间线距立即可见区域底部 98px，距整个视口底部 70px，预期为进入剪辑时至少露出标尺及主轨。标尺左边与轨道头右边分别同为 x=719 和 x=184，对齐差 0px。其他面板模式、320px、200% 缩放和无障碍全文扫描未纳入。 [宽窗 DOM](C:/Users/mrma6/Documents/HiMindExtensions/.codex-temp/inspector-ux-20261202/editing-audit-inspector-wide-dom.json) · [窄窗 DOM](C:/Users/mrma6/Documents/HiMindExtensions/.codex-temp/inspector-ux-20261202/editing-audit-editor-narrow-dom.json)
- **源码位置**。预览 [监视器](C:/Users/mrma6/Documents/HiMindExtensions/himind-short-video/ui/src/features/timeline/program-monitor.tsx:285) 和 [暂停核对](C:/Users/mrma6/Documents/HiMindExtensions/himind-short-video/ui/src/features/timeline/use-frame-verification.ts:51)。剪辑 [吸附与拖边](C:/Users/mrma6/Documents/HiMindExtensions/himind-short-video/ui/src/features/timeline/canvas.tsx:353) 和 [同轨删除规则](C:/Users/mrma6/Documents/HiMindExtensions/himind-short-video/ui/src/features/timeline/delete-command.ts:3)。成套交付 [渲染和保存](C:/Users/mrma6/Documents/HiMindExtensions/himind-short-video/ui/src/features/timeline-editor.tsx:1011)、[恢复任务](C:/Users/mrma6/Documents/HiMindExtensions/himind-short-video/ui/src/features/timeline-editor.tsx:1072)、[封面绑定](C:/Users/mrma6/Documents/HiMindExtensions/himind-short-video/plugins/com.himind.media-workbench/media-workbench/delivery_publish.go:65)。画质 [规格检查](C:/Users/mrma6/Documents/HiMindExtensions/himind-short-video/plugins/com.himind.media-workbench/media-workbench/timeline_delivery.go:202)、[编码](C:/Users/mrma6/Documents/HiMindExtensions/himind-short-video/plugins/com.himind.media-workbench/media-workbench/timeline_export.go:224)。性能 [媒体缓存](C:/Users/mrma6/Documents/HiMindExtensions/himind-short-video/ui/src/features/timeline/hooks.ts:7)。
- **定向核查**。37 项既有定向测试通过，覆盖分割、修剪、波纹删除、时间换算、色彩复制、封面来源、导出版本与后台作业身份。生产重跑时间线 QA 通过，保留旋转规格警告和素材权利提示。目测和测试适用本样片，尚无同机双端任务计时、长项目性能与 A/V 同步、VFR、工程恢复全链路的新证据。此次为审查，未修改业务实现，无页面构建批次，样本时间线第 16 版与审查前完全一致。 [项目核对](C:/Users/mrma6/Documents/HiMindExtensions/.codex-temp/inspector-ux-20261202/editing-audit-integrity.json) · [QA 原件](C:/Users/mrma6/Documents/HiMindExtensions/.codex-temp/inspector-ux-20261202/editing-audit-timeline-qa.json)
