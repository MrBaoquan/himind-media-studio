# 自媒体创作台全创作流程 UI 与真实体验审查

日期：2026-11-12 · 平台：Windows / WebView2 桌面扩展 · 轮次：R50–R57 · 性质：审查与整改方案，未修改业务实现。

> 最新实施：同一任务R474 active，无轮次上限；生产0.96.399，UI63事实范围与UI64/65角色库增量e2e各4/4，已恢复原工作区。正常桌面35项14已验21部分，另1项移出非通过；累计65项发现，A17开放。

## 结论

当前界面还没有形成专业创作软件所需的连贯体验。主要阻力来自项目上下文、内容组织、版本状态与后期流程：创作者在两套导航之间切换，在大量检查卡和工程表单中寻找内容，到审片与导出时又遇到不同的版本与就绪规则。继续局部调整按钮或颜色不足以解决这些问题。

本轮形成 **23 项问题：11 项 P1、12 项 P2**。其中 20 项有现场观察支持，3 项明确作为源码风险或待实测度量记录；未实测的丢失、错片、裁切、对比度等，不作为已经发生的事实。P1 表示影响核心流程、版本信任或交付可用性；P2 表示显著操作与理解成本。未证实 P0。

覆盖矩阵有 28 区，其中 22 区完成真实页面走查，均不等于验收通过。付费生成、写入真实样例、完整新导出、专用样本跨阶段保存、全流程键盘/读屏/极端尺寸仍有边界，见覆盖表。

## 1. 被审查的实际版本与方法

- 全程使用 **18181 / production**，Agent **0.3.93 release/0173691**，既有 PID **39276**。未停止、重启或替换 Agent，未启动 development/18082。
- 真实扩展为 **com.himind.media-workbench 0.96.337**，激活 SHA256 `5f554f89d6bc04bdb50f1066c1315956ffc8d2add7da3aeea1402fa64398479d`。运行路径：`C:\Users\mrma6\AppData\Local\HiMindAgent\versions\0.3.93\himind-agent.exe`。
- 工作区打包产物与生产激活目录的 manifest、Go 可执行文件、HTML、JS、CSS **5/5 哈希一致**。115 个 UI 源文件均未晚于该 JS 产物，五条关键问题文案也存在于激活同哈希 JS 中。这支持本轮审查对象新鲜度；不把产物相同当成全部 TS 源码可重现构建的证明。
- 样例为 `r31-a7-ai-e4d8eaef` 混合成片、`90-fddf33c6` /“AI短剧验收·90秒”及 `video-project-78338f3a` /“央视科晚航拍快剪”。三者项目详情和 Timeline 在只读审查前后 **6/6 完全一致**。
- 以真实原生窗口截图、刷新后的辅助树、18181只读能力返回和源码交叉核对。UIA出现过一帧滞后，已以settled记录为准；例如素材最终9个，不使用初始0个误判空态。
- R53曾因“打开最新成片”启动外部PotPlayer，`review-after-open.jpg`被遮挡，**排除该图的页面视觉证据资格**；采用`review-unoccluded.jpg`。未对外部播放器内播放质量作结论。
- 原窗口1377684随后不在窗口清单，主窗口快捷入口重开得到14159872；原生工具状态捕获及一次恢复均报 `foreground window did not report a process id`。从此停止原生输入，转只读复核，未用重启production绕过限制。窗口消失原因未查明，不归因于产品崩溃。

证据：[身份与激活](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r50-flow-audit-baseline/identity.json) · [产物5/5哈希](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r50-flow-audit-baseline/fresh-hashes.json) · [115文件与bundle新鲜度](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r55-flow-source-review/source-freshness.json) · [数据保全](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r54-save-protection-audit/business-data-preservation.json) · [原生工具限制](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r54-save-protection-audit/native-automation-limitation.json)。

## 2. 全创作流程覆盖与真实结果

| 编号 | 体验区域 | 本轮状态 | 期望与实际 | 证据 |
| --- | --- | --- | --- | --- |
| C01 | 真实扩展入口/项目切换 | 已走查（含问题） | 0.96.337，20项目/12创作稿；项目名及对象区分待整改 | [identity.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r50-flow-audit-baseline/identity.json) |
| C02 | 新建/空名称/取消 | 已走查（含问题） | 空名称被阻止、Esc可退出；未提交新业务项目 | [new-project-blank-submit.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r50-flow-audit-baseline/new-project-blank-submit.json) |
| C03 | 项目需求 | 已走查（含问题） | 旧计划优先、成片计数口径差异 | [aerial-brief.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/aerial-brief.json) |
| C04 | 项目创意/分镜入口 | 已走查（含问题） | 只读摘要可继续分镜，编辑回创作稿 | [plan.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/plan.json) |
| C05 | 创作稿上下文/导航 | 已走查（含问题） | 四阶段与六阶段缺映射，短剧AI模式错误 | [drama-loaded.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/drama-loaded.json) |
| C06 | 故事/剧集设置 | 已走查（含问题） | 结构化ID与高级字段前置 | [series-settled.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/series-settled.json) |
| C07 | 脚本/审校/问题列表 | 已走查（含问题） | 内容低于首屏，检查范围不清 | [script.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/script.json) |
| C08 | 角色库/角色导演入口 | 已走查（含问题） | 已有AI生成入口；本轮不重新生成角色 | [characters.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/characters.json) |
| C09 | 视觉/参考视频 | 已走查（含问题） | 参考视频被当默认主线 | [visual-phase.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/visual-phase.json) |
| C10 | 分镜/生成前检查 | 已走查（含问题） | 已有结果与重新生成准备混排 | [storyboard.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/storyboard.json) |
| C11 | 画布/选择生产链 | 已走查（含问题） | 可选中并加载视频，但图像语义错误 | [canvas-shot-selected.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/canvas-shot-selected.json) |
| C12 | 镜头编辑/预览/关闭 | 已走查（含问题） | Esc可关；高级表单前置 | [shot-editor.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/shot-editor.json) |
| C13 | 创作素材库 | 已走查（含问题） | 最终9素材，初始0是UIA滞后，不作为空态证据 | [creative-assets-settled.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/creative-assets-settled.json) |
| C14 | 制作设置/Provider呈现 | 已走查（含问题） | renderer与意图耦合、重复能力名 | [production-settings.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/production-settings.json) |
| C15 | 创作交付/检查摘要 | 已走查（含问题） | 就绪与阻断同屏且范围不清 | [creative-delivery.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/creative-delivery.json) |
| C16 | 任务中心/错误与历史 | 已走查（含问题） | 失败100%、原始堆栈；未重试/取消/归档 | [creative-task-center.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/creative-task-center.json) |
| C17 | 任务→镜头回链 | 已走查（通过该动作） | 已保存shot01打开到正确镜头 | [task-open-shot.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/task-open-shot.json) |
| C18 | 真实航拍剪辑工作区 | 已走查（含问题） | 12片段/50fps/12秒，代理已加载；本轮未重测连续播放性能 | [aerial-editor-loaded.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/aerial-editor-loaded.json) |
| C19 | 剪辑素材/不可播放反馈 | 已走查（含问题） | 15视频，若干原生无法播放错误 | [timeline-media-manager.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/timeline-media-manager.json) |
| C20 | 共享资源库选择/预览/退出 | 已走查（含问题） | 预览可加载、Esc未关；未加入项目 | [external-media-library-settled.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/external-media-library-settled.json) |
| C21 | 审片/空态/打开成片 | 已走查（含问题） | 静帧中心空态；按钮实际启动PotPlayer，播放器内未作审阅结论 | [review-unoccluded.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/review-unoccluded.json) |
| C22 | 导出/保存目录/封面/权利入口 | 已走查（含问题） | 读参数和按钮；未执行导出、保存、权利检查或封面确认 | [aerial-export.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/aerial-export.json) |
| C23 | 专用样本跨阶段未保存保护 | 源码风险；实机受阻 | 原生工具及一次恢复失败，未创建样本 | [native-automation-limitation.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r54-save-protection-audit/native-automation-limitation.json) |
| C24 | 完整新生成→确认→成片交付 | 本轮未执行 | 本轮只读审查，不用既有项目重渲染/重生成代替体验审查；沿用历史样片只作背景 | [business-data-preservation.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r54-save-protection-audit/business-data-preservation.json) |
| C25 | 纯键盘完成核心创作链 | 部分验证 | 局部Esc已验；完整Tab顺序/focus trap/回焦/读屏未验 | [library-selector-escape-settled.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/library-selector-escape-settled.json) |
| C26 | 全流程浅深主题/200% | 本轮未验证 | 本轮主要深色默认窗；R47剪辑浅深证据不能外推全流程 | [native-automation-limitation.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r54-save-protection-audit/native-automation-limitation.json) |
| C27 | 全流程900/1100/1440/320 | 部分验证 | 默认约1100宽已见问题；历史剪辑四档不能替代全流程四档 | [aerial-export.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/aerial-export.json) |
| C28 | 生产DOM几何/对比度/命中区 | 未验证 | 生产DOM通道不可用；9311是旧development，不使用 | [geometry-unverified.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r55-flow-source-review/geometry-unverified.json) |

需要保留的现有能力：角色导演已有 AI 入口；画布选镜头能加载对应视频；任务中心“打开镜头”实际返回shot01；新建项目空名称会被阻止；项目抽屉、镜头编辑器的Esc退出可用。整改应统一这些可用交互，不另建平行项目或时间线。

本轮没有从零重新完成付费短剧、代码动画或混合成片交付。历史 R29–R31 的真实产物只作背景，不用来替代本次全流程体验验收。

### 关键现场截图

| 页面 | 截图 | 本图可核对的现象 |
| --- | --- | --- |
| 脚本 | [打开截图](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/script.jpg) | 内容前叠加多层总览与检查 |
| 画布视频镜头 | [打开截图](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/canvas-shot-selected.jpg) | 视频预览与图片生成文案并存 |
| 航拍审片 | [打开截图](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/review-unoccluded.jpg) | 代码项目/静帧空态；此图无遮挡 |
| 航拍导出 | [打开截图](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/aerial-export.jpg) | 参数条横向滚动与封面空间压缩 |

## 3. 问题总表

| 编号 | 优先级 | 方向 | 证据性质 | 问题 |
| --- | --- | --- | --- | --- |
| FLOW-01 | P1 | 信息架构 | 现场+源码 | [项目与创作稿切换时丢失统一工作上下文](#flow-01) |
| FLOW-02 | P1 | 创作意图 | 现场+源码 | [短剧被底层渲染方式误识别为代码动画](#flow-02) |
| FLOW-03 | P1 | 保存安全 | 源码风险，实机未验证 | [跨阶段或切项目可能卸载未保存时间线](#flow-03) |
| FLOW-04 | P1 | 状态信任 | 现场+源码 | [成片数量、阶段完成与一致标签的口径不清](#flow-04) |
| FLOW-05 | P1 | 需求版本 | 现场+源码 | [需求摘要优先展示旧计划而非当前创作目标](#flow-05) |
| FLOW-06 | P2 | 首次使用 | 现场 | [新建项目默认要求选择模板与风格，缺少任务起点](#flow-06) |
| FLOW-07 | P2 | 错误反馈 | 现场+源码 | [普通必填校验显示为系统故障](#flow-07) |
| FLOW-08 | P2 | 内容优先 | 现场+源码 | [脚本与分镜首屏被总览及检查卡占满](#flow-08) |
| FLOW-09 | P2 | 检查适用性 | 现场 | [虚构剧情的事实覆盖提示与审校结果缺少范围](#flow-09) |
| FLOW-10 | P2 | AI与属性 | 现场+源码 | [AI入口并存，默认创作仍暴露大量结构化技术表单](#flow-10) |
| FLOW-11 | P2 | 阶段组织 | 现场 | [视觉阶段默认指向参考视频，缺少可选与必需区分](#flow-11) |
| FLOW-12 | P1 | 媒体语义 | 现场+源码 | [视频镜头生产链显示图片生成与原图加工](#flow-12) |
| FLOW-13 | P2 | 素材工作区 | 现场 | [创作素材是长表单，剪辑素材又是覆盖层](#flow-13) |
| FLOW-14 | P2 | 素材识别 | 现场+源码 | [同名成片缺版本，视频元信息被标成静态素材](#flow-14) |
| FLOW-15 | P2 | 键盘与模态 | 现场+源码 | [创作导航和媒体资源库选择器的Esc行为不一致](#flow-15) |
| FLOW-16 | P2 | 任务反馈 | 现场 | [失败任务显示100%且默认暴露原始堆栈](#flow-16) |
| FLOW-17 | P1 | 审片主线 | 现场+源码 | [真实剪辑仍进入代码静帧审片页](#flow-17) |
| FLOW-18 | P1 | 交付状态 | 现场+源码 | [交付就绪、检查通过和全稿阻断缺少总判定](#flow-18) |
| FLOW-19 | P1 | 导出版面 | 现场+源码 | [导出沿用剪辑壳，主操作横向溢出且封面被压缩](#flow-19) |
| FLOW-20 | P1 | 封面通用性 | 现场+源码 | [通用项目的封面被固定品牌与比例锁定](#flow-20) |
| FLOW-21 | P1 | 交付版本 | 源码风险，实机未验证 | [保存视频与封面默认取首个video，缺当前版选择](#flow-21) |
| FLOW-22 | P2 | 监视器 | 现场，画面一致性未验证 | [节目画面叠层与真实输出边界不够清楚](#flow-22) |
| FLOW-23 | P2 | 视觉与无障碍 | 源码风险，实测度量未验证 | [关键状态与表单大量使用低于正文令牌的字号](#flow-23) |

## 4. 逐项整改说明

“源码风险”必须在专用样本上复验后才能改成现场缺陷。下列选择器表示整改定位，不表示已经获得真实DOM测量。

<a id="flow-01"></a>

### FLOW-01 · P1 · 项目与创作稿切换时丢失统一工作上下文

- **现象与影响**：项目六阶段与创作稿四阶段分别占据顶层，项目/创作稿同名列表并存；短剧回项目后显示来源稿346版，而当前创作稿为358版。用户不能直接判断当前编辑对象、应用状态及下一步。
- **证据**：现场+源码；[creative-navigation.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/creative-navigation.json)、[back-to-project.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/back-to-project.json)。
- **根因与定位**：两套工作外壳分别管理导航、保存和主操作，缺少项目、创作稿版本、时间线版本的稳定上下文。 定位：`ui/src/app.tsx:495；ui/src/features/creative.tsx:4668`；元素/组件：`.workbench-shell / .creative-phase-nav`。
- **整改方案**：保留唯一项目外壳和项目切换器；四阶段作为前期创作子导航，显式映射到需求/创意/分镜；显示“创作稿358版 · 已应用346版”，提供差异预览后应用。
- **可复验标准**：来回切换项目/创作稿/镜头/剪辑时项目名、当前对象、保存状态始终可见；不新增平行项目/Timeline；应用前说明影响，取消不改持久化。
- **规范依据**：MASTER Shell、Rail、Phase Navigation；NN/g 1、4、6。

<a id="flow-02"></a>

### FLOW-02 · P1 · 短剧被底层渲染方式误识别为代码动画

- **现象与影响**：90秒AI短剧的AI栏显示“代码动画”，示例要求五座城市3D数据动画；制作设置确为browser-code。
- **证据**：现场+源码；[drama-loaded.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/drama-loaded.json)、[production-settings.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/production-settings.json)。
- **根因与定位**：isCodeCreative依production.mode/renderer推断用户创作模式，混用了渲染实现与内容意图。 定位：`ui/src/features/creative.tsx:812、4589`；元素/组件：`.ai-creation-bar`。
- **整改方案**：由应用层项目创作意图选择drama/source_cut/code_animation，renderer仅作执行参数；旧数据给兼容映射和可确认纠正。
- **可复验标准**：相同browser-code渲染器下的短剧与代码动画显示各自任务提示和正确AI计划；混合项目可按对象使用对应能力。
- **规范依据**：MASTER 对象/动作分词；NN/g 2、4。

<a id="flow-03"></a>

### FLOW-03 · P1 · 跨阶段或切项目可能卸载未保存时间线

- **现象与影响**：goStage直接setStage，切到审片会卸载TimelineEditor；dirty及撤销栈在组件内。未找到共享离开拦截。此次没有在既有项目试造丢失；专用样本因原生工具故障未能创建。
- **证据**：源码风险，实机未验证；[source-excerpts.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r54-save-protection-audit/source-excerpts.json)、[native-automation-limitation.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r54-save-protection-audit/native-automation-limitation.json)。
- **根因与定位**：页面级导航没有收到编辑会话的脏状态和异步保存结果。 定位：`ui/src/app.tsx:434、673；ui/src/features/timeline-editor.tsx:97、422`；元素/组件：`goStage / TimelineEditor dirty`。
- **整改方案**：应用层共享编辑会话及统一离开守卫；保存并继续/放弃/取消，保存失败停留；覆盖阶段、项目、创作稿、窗口关闭和任务回链。
- **可复验标准**：专用样本修改后逐一离开；取消保持当前内容和选择，保存后重开一致，放弃恢复已保存版；保存失败不跳页。
- **规范依据**：NN/g 3、5；MASTER Topbar、操作可逆。

<a id="flow-04"></a>

### FLOW-04 · P1 · 成片数量、阶段完成与一致标签的口径不清

- **现象与影响**：航拍需求与审片显示15个视频/成片，底栏成片10；“阶段5/6”是完成数而非当前阶段；项目存在即可算剪辑完成。“一致”与时长冲突也可同时出现。不能据此推断数据损坏，但用户无法理解各自检查范围。
- **证据**：现场+源码；[initial.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r50-flow-audit-baseline/initial.json)、[aerial-brief.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/aerial-brief.json)、[aerial-review.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/aerial-review.json)。
- **根因与定位**：同名指标采用不同video筛选条件，阶段由对象存在性推断，事实一致与交付就绪未区分范围。 定位：`ui/src/features/brief-pane.tsx:88；ui/src/features/status-bar.tsx:16；ui/src/app.tsx:400`；元素/组件：`StatusRow / StatusBar / stageDone`。
- **整改方案**：共享应用层状态投影，分开源素材、成片、当前版交付；底栏写“已完成5/6”；一致标签注明核对对象和版本。
- **可复验标准**：同项目同一成片指标跨页面完全一致；有空Timeline不标剪辑完成；当前阶段与已完成数不混用。
- **规范依据**：NN/g 1、4；MASTER 状态与反馈。

<a id="flow-05"></a>

### FLOW-05 · P1 · 需求摘要优先展示旧计划而非当前创作目标

- **现象与影响**：航拍快剪项目真实creative_brief要求4段航拍/12秒保留环境声，需求摘要却重复显示计划中的“灯火排练”，没有标明来源或版本。
- **证据**：现场+源码；[aerial-brief.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/aerial-brief.json)。
- **根因与定位**：plan.brief优先于detail.brief和project.creative_brief，且界面不说明优先级。 定位：`ui/src/features/brief-pane.tsx:18–22`；元素/组件：`BriefPane`。
- **整改方案**：需求页呈现已确认当前Brief和版本，计划保留其引用版本；有差异时给明确比较和采纳动作。
- **可复验标准**：修改需求但尚未重生成计划时，同时识别当前目标和计划来源，不静默覆盖或展示旧摘要为最新。
- **规范依据**：NN/g 1、2、5。

<a id="flow-06"></a>

### FLOW-06 · P2 · 新建项目默认要求选择模板与风格，缺少任务起点

- **现象与影响**：新建入口首屏是13个图形/多镜头模板和4个风格，无法直接选择AI短剧、真实素材剪辑或代码动画。
- **证据**：现场；[new-project.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r50-flow-audit-baseline/new-project.json)。
- **根因与定位**：以实现模板组织入口，用户必须先理解技术方案。 定位：`ui/src/features/create-dialog.tsx:49`；元素/组件：`CreateDialog`。
- **整改方案**：新建先询问创作目标或接受一句话想法，提供三类起点和空白项目；模板与风格作为后续推荐。
- **可复验标准**：三种任务都能不理解renderer/template完成创建；空白剪辑可直接进入导入素材。
- **规范依据**：NN/g 2、6；既定A10 AI-native。

<a id="flow-07"></a>

### FLOW-07 · P2 · 普通必填校验显示为系统故障

- **现象与影响**：只缺名称、模板风格已选时提示“请填写项目名称，并选择模板与风格”，并提供“重新创建/复制诊断”。空名称确实被阻止。
- **证据**：现场+源码；[new-project-blank-submit.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r50-flow-audit-baseline/new-project-blank-submit.json)、[new-project-blank-result.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r50-flow-audit-baseline/new-project-blank-result.json)。
- **根因与定位**：字段校验与请求错误复用一套错误容器。 定位：`ui/src/features/create-dialog.tsx:103`；元素/组件：`CreateDialog / UserError`。
- **整改方案**：名称下就地提示“请输入项目名称”，aria-invalid关联说明，焦点定位名称；请求失败才显示重试与折叠诊断。
- **可复验标准**：只标实际错误字段；正常校验无堆栈/诊断；输入合法名称后提示消失，网络错误保留内容。
- **规范依据**：WCAG 3.3.1、3.3.3；NN/g 9。

<a id="flow-08"></a>

### FLOW-08 · P2 · 脚本与分镜首屏被总览及检查卡占满

- **现象与影响**：约1100×790窗口打开脚本，先看到总览、四阶段、统计、审校与诊断，实际段落在下方；分镜已有12镜头仍先展示大幅生成前检查和成本。
- **证据**：现场+源码；[script.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/script.json)、[storyboard.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/storyboard.json)。
- **根因与定位**：状态汇总层层追加在内容区上方，没有把创作对象作为主工作面。 定位：`ui/src/features/creative.tsx:4668、5150、5240`；元素/组件：`[data-script-row] / [data-script-diagnostic] / .creative-phase-nav`。
- **整改方案**：脚本/镜头列表和当前内容直接占主体；检查合为一条摘要和侧面问题列表，生成前检查只在重新生成时展开。
- **可复验标准**：在1100×790和900窗口进入脚本即见可读首段；进入分镜即见已有镜头；主内容只有一个纵向滚动路径。
- **规范依据**：MASTER 专业工作台、每屏一个主CTA；NN/g 8。

<a id="flow-09"></a>

### FLOW-09 · P2 · 虚构剧情的事实覆盖提示与审校结果缺少范围

- **现象与影响**：同一原创短剧显示审校0待处理、需要处理12、事实0/12待补；这些可能是不同检查，界面却没有解释它们是否影响短剧交付。
- **证据**：现场；[script.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/script.json)、[creative-delivery.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/creative-delivery.json)。
- **根因与定位**：事实型内容和虚构剧情共用默认检查呈现；缺少检查域、适用条件和阻断级别。 定位：`ui/src/features/creative.tsx:5150、5246；ui/src/utils/creative-script-model.ts`；元素/组件：`[data-review-queue-summary] / [data-script-issues]`。
- **整改方案**：按创作意图定义检查适用性；明确内容审校/事实核对/制作检查，并统一阻断摘要和跳转位置。
- **可复验标准**：原创剧情不把所有无事实引用段落默认视为同级问题；显示“无需事实核对”或用户明确启用；每条阻断能定位。
- **规范依据**：NN/g 1、2、8；MASTER 状态与反馈。

<a id="flow-10"></a>

### FLOW-10 · P2 · AI入口并存，默认创作仍暴露大量结构化技术表单

- **现象与影响**：侧栏“生成故事/角色/场景”复制给助手，顶部直接生成计划；剧集/镜头/制作默认显示角色ID、连续性键、Provider、Voice、asset_refs csv、renderer等。角色导演入口已存在，但默认编辑仍偏工程表单。
- **证据**：现场+源码；[creative-navigation.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/creative-navigation.json)、[series-settled.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/series-settled.json)、[shot-editor.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/shot-editor.json)、[production-settings.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/production-settings.json)。
- **根因与定位**：AI入口来自不同迭代，手工schema表单成为默认页面而非高级属性。 定位：`ui/src/features/creative.tsx:4589、5820；ui/src/features/drama-series-panel.tsx`；元素/组件：`.ai-creation-bar / creative-panel / 镜头编辑器`。
- **整改方案**：统一一个AI命令入口，生成可审阅计划并保留上下文；中心是脚本、角色卡、镜头预览，结构字段进“高级属性”，名称选择器代替ID输入。
- **可复验标准**：三种创作主路径无需输入ID/路径/provider即可形成计划；高级模式仍可查引用、来源和费用；执行前能预览、取消和定位结果。
- **规范依据**：既定A10、D7；NN/g 2、6、8。

<a id="flow-11"></a>

### FLOW-11 · P2 · 视觉阶段默认指向参考视频，缺少可选与必需区分

- **现象与影响**：视觉阶段首先是参考视频路径、来源JSON、srcID与版权字段，主继续动作也是参考视频；没有参考视频的原创项目缺少清晰主线。
- **证据**：现场；[visual-phase.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/visual-phase.json)。
- **根因与定位**：功能tab顺序替代了按任务条件的下一步判断。 定位：`ui/src/features/creative.tsx（视觉阶段默认tab）；参考视频表单`；元素/组件：`.creative-phase-nav / creative-panel`。
- **整改方案**：视觉默认镜头/场景与风格预览；参考视频作为可选辅助，导入后再渐进披露来源与权利信息。
- **可复验标准**：无参考视频可直接进入已有分镜；导入参考后能看解析进度/失败恢复，不要求手填JSON或srcID。
- **规范依据**：NN/g 2、6、8；MASTER Phase Navigation。

<a id="flow-12"></a>

### FLOW-12 · P1 · 视频镜头生产链显示图片生成与原图加工

- **现象与影响**：shot01加载5秒视频且目标7.5秒，生产链仍显示“图片生成”“原图已挂载”，并给裁切操作；Artifact/domain_ref/V2生产节点也在默认面板。没有点击裁切验证其执行结果。
- **证据**：现场+源码；[canvas-shot-selected.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/canvas-shot-selected.json)。
- **根因与定位**：生产链展示和加工入口按通用generated状态渲染，文案硬编码image。 定位：`ui/src/features/atelier-production-chain.tsx:117、138`；元素/组件：`.atelier-production-step-copy`。
- **整改方案**：根据应用层Asset/Take实际媒体类型显示视频/图片生成、时长差和兼容加工；诊断引用收进高级详情。
- **可复验标准**：image/video/audio分别显示正确结果和兼容动作；视频Take时长不足明示；不对视频暴露只支持静态图的动作。
- **规范依据**：NN/g 2、4、5；既定唯一媒体内核。

<a id="flow-13"></a>

### FLOW-13 · P2 · 创作素材是长表单，剪辑素材又是覆盖层

- **现象与影响**：创作稿9个素材默认逐条展示ID/type/path/许可/model/seed/prompt；剪辑15个视频混入输出，素材面板覆盖并模糊监视器和时间线，难以同时浏览与剪辑。
- **证据**：现场；[creative-assets-settled.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/creative-assets-settled.json)、[creative-assets.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/creative-assets.json)、[timeline-media-manager.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/timeline-media-manager.json)。
- **根因与定位**：同一素材对象没有统一浏览投影，表单和插入列表各自发展。 定位：`ui/src/features/creative.tsx（assets分支）；ui/src/features/timeline/panels-media-inspector.tsx`；元素/组件：`creative-panel / .timeline-side-panel`。
- **整改方案**：共用应用层素材索引；默认缩略图/列表，按源素材/生成镜头/音频/成片分组；支持源监视与选择驱动属性，1100宽可固定停靠。
- **可复验标准**：同一素材在创作稿/画布/剪辑引用同一ID；可边预览边插入；素材属性只在选中时显示；缺预览有明确恢复动作。
- **规范依据**：OpenCut媒体→监视器→Timeline→Inspector心智；NN/g 4、6。

<a id="flow-14"></a>

### FLOW-14 · P2 · 同名成片缺版本，视频元信息被标成静态素材

- **现象与影响**：多个“央视科晚航拍快剪·DaVinci成片”名称、大小相同；已可播放的视频显示“静态素材”，project generated直接充当许可文案。素材预览有若干“无法播放媒体”原生错误，无明显就地恢复动作。
- **证据**：现场+源码；[external-media-library-settled.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/external-media-library-settled.json)、[timeline-media-manager.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/timeline-media-manager.json)。
- **根因与定位**：缺duration就兜底静态素材，未提供版本/来源/生成时间以区分输出；元数据和许可未产品化。 定位：`ui/src/features/external-media-library.tsx:214–216`；元素/组件：`.external-library-item`。
- **整改方案**：未知时长写“时长待读取”；显示版本、日期、尺寸和来源，许可与来源分别表述；预览失败给重试/重新关联。
- **可复验标准**：至少三份同名输出可不展开文件路径区分；video缺时长不标静态图；预览失败不影响选择但清楚说明。
- **规范依据**：NN/g 2、6、9；WCAG 3.3.3。

<a id="flow-15"></a>

### FLOW-15 · P2 · 创作导航和媒体资源库选择器的Esc行为不一致

- **现象与影响**：两次读取确认Esc后创作侧栏仍开；资源库选择器Esc也未关闭，点击关闭按钮可退出。项目侧栏和镜头编辑器Esc可正常退出。焦点trap和回焦尚未完整实测。
- **证据**：现场+源码；[creative-escape-settled.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/creative-escape-settled.json)、[library-selector-escape.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/library-selector-escape.json)、[library-selector-escape-settled.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/library-selector-escape-settled.json)。
- **根因与定位**：关闭/焦点逻辑分散；Timeline键盘监听遇任意dialog会提前返回，外部库自身没有Esc处理。 定位：`ui/src/features/creative.tsx:1135；ui/src/features/external-media-library.tsx:191`；元素/组件：`.external-library-dialog / 创作侧栏`。
- **整改方案**：统一应用层模态/抽屉原语，维护最上层关闭优先级、focus trap、触发器回焦，桌面与窄窗行为一致。
- **可复验标准**：键盘Tab不离开模态；Esc仅关顶层并回到触发器；输入法候选/提交中保护明确；全部抽屉行为一致。
- **规范依据**：ARIA APG Dialog Modal；WCAG 2.1.1、2.4.3、2.4.7。

<a id="flow-16"></a>

### FLOW-16 · P2 · 失败任务显示100%且默认暴露原始堆栈

- **现象与影响**：历史导出显示“未完成100%”，正文直接出现file:///…render.mjs:123；用户要自行判断100%为何不是成功。
- **证据**：现场；[creative-task-center.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/creative-task-center.json)。
- **根因与定位**：执行进度与结果状态分开渲染，错误未按任务语义转换。 定位：`ui/src/features/task-center.tsx`；元素/组件：`任务历史失败条目`。
- **整改方案**：失败优先显示“导出失败”，说明产物是否保留、建议动作；进度只表示执行中，堆栈进入可复制诊断。
- **可复验标准**：失败/取消/成功/待归档四态各有明确标题和下一步；失败不会在主标签出现成功式100%；已保存任务仍可回到正确镜头。
- **规范依据**：NN/g 1、9；WCAG 3.3.1、3.3.3。

<a id="flow-17"></a>

### FLOW-17 · P1 · 真实剪辑仍进入代码静帧审片页

- **现象与影响**：12秒4K航拍项目已有Timeline与成片，审片主体仍为空，标“代码项目、未选择风格、生成关键帧总览”；成片只能经“打开最新成片”交给外部播放器，当前页无法围绕该视频审阅。
- **证据**：现场+源码；[aerial-review.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/aerial-review.json)、[review-unoccluded.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/review-unoccluded.json)。
- **根因与定位**：统一ReviewPane实际以代码渲染预览图片和确定性检查组织，未按当前交付候选构建播放器。 定位：`ui/src/features/review.tsx:62、365、439；ui/src/app.tsx:673`；元素/组件：`ReviewPane`。
- **整改方案**：审片以明确版本的交付候选视频为主体，时间码意见/问题列表/定位镜头为旁侧；关键帧和代码一致性是辅助工具。
- **可复验标准**：源剪辑、短剧、代码动画、混合样例都可在本页播放明确候选，记录时间码意见并定位唯一Timeline；没有成片时给真实下一步。
- **规范依据**：NN/g 2、4、6；既定D1审片管交付门禁。

<a id="flow-18"></a>

### FLOW-18 · P1 · 交付就绪、检查通过和全稿阻断缺少总判定

- **现象与影响**：短剧交付顶部写“交付就绪”，同屏仍有2阻断、创意100/100通过、事实0/12待补、底部成片未检查。这些检查范围可能不同，但没有统一显示哪些阻止最终交付。
- **证据**：现场+源码；[creative-delivery.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/creative-delivery.json)、[back-to-project.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/back-to-project.json)。
- **根因与定位**：内容、制作、成片、权利检查由不同组件各自汇总，缺少绑定候选版本的总交付状态。 定位：`ui/src/features/creative.tsx（交付分支）；ui/src/features/review.tsx:85；ui/src/utils/project-status.ts`；元素/组件：`交付状态摘要 / qaStatusView`。
- **整改方案**：一个总状态列明对象、版本和阻断项，内容/技术/权利分组；旧QA须标过期，不用其他版本的passed替当前候选背书。
- **可复验标准**：任一有效阻断存在时总状态不能显示交付就绪；每项说明影响与修复入口；旧检查显示所绑定版本。
- **规范依据**：NN/g 1、5；MASTER 状态与反馈。

<a id="flow-19"></a>

### FLOW-19 · P1 · 导出沿用剪辑壳，主操作横向溢出且封面被压缩

- **现象与影响**：约1100宽真实窗口导出条只看到预设，目录、检查、导出和保存动作在横向滚动区；封面内容被压在很矮区域，下方大片留白和可编辑Timeline仍占主体。未取得CSS几何，不能报像素差值。
- **证据**：现场+源码；[aerial-export.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/aerial-export.json)。
- **根因与定位**：导出是TimelineEditor内部模式，大量参数挤入nowrap命令条；剪辑布局高度链继续约束交付内容。 定位：`ui/src/features/timeline-editor.tsx:1320；ui/src/styles.css:349、4960；ui/src/features/cover-dock.tsx:251`；元素/组件：`.timeline-commandbar-deliver / .cover-dock / .timeline-editor`。
- **整改方案**：导出专用任务面：预览+输出设置+可选封面/检查摘要，固定唯一主动作；Timeline仅只读摘要或按需返回，长路径可折叠。
- **可复验标准**：900/1100/1440与320重排中目录、阻断、主导出按钮无需横向滚动；标题/正文基线差≤1 CSS px，真实DOM验证；保留唯一Timeline。
- **规范依据**：MASTER 单一主CTA、无核心横向溢出；WCAG 1.4.10适用区域；几何审计基线。

<a id="flow-20"></a>

### FLOW-20 · P1 · 通用项目的封面被固定品牌与比例锁定

- **现象与影响**：航拍和混合项目导出均出现“皖美拾光·封面工作台”“模板锁定：皖美拾光·中英联署”，固定3:4规格；不是用户在此确认选择的通用品牌方案。
- **证据**：现场+源码；[aerial-export.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/aerial-export.json)。
- **根因与定位**：专项交付需求硬编码进通用封面组件。 定位：`ui/src/features/cover-dock.tsx:253、278`；元素/组件：`.cover-dock-head / .cover-template-fixed`。
- **整改方案**：品牌、联署、比例属于项目可选封面预设，默认中性；根据输出平台推荐可替换模板，封面不应阻止只导出视频。
- **可复验标准**：新建无品牌项目不出现皖美拾光；旧专项项目保留已选品牌且可预览确认；视频/封面来源与版本清晰绑定。
- **规范依据**：NN/g 2、3、4；应用层Creation Mode Pack边界。

<a id="flow-21"></a>

### FLOW-21 · P1 · 保存视频与封面默认取首个video，缺当前版选择

- **现象与影响**：videoArtifacts直接过滤全部video；保存视频与封面取videoArtifacts[0]，按钮不因dirty禁用。与按预设导出需先保存的规则不同。不能据此声称已保存错片，本轮未点击保存。页面默认目录也是既有e2e输出路径。
- **证据**：源码风险，实机未验证；[source-excerpts.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r54-save-protection-audit/source-excerpts.json)、[aerial-export.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/aerial-export.json)。
- **根因与定位**：保存现有输出与渲染当前Timeline的对象/版本范围未显式区分。 定位：`ui/src/features/timeline-editor.tsx:480、910、1344`；元素/组件：`[data-testid="timeline-publish-bundle"] / publishCurrentDelivery`。
- **整改方案**：保存操作要求明确选择交付候选，标Timeline版本、生成时间和检查状态；未保存编辑可另存旧成片，但须清晰说明，默认推荐先渲染当前版；保存目录标明作用范围。
- **可复验标准**：多源素材、多输出、dirty并存时，确认页准确显示被保存文件与版本；不会把源视频当默认成片；不重导出也能显式保存旧版。
- **规范依据**：NN/g 1、3、5；既定A5/QA/Delivery事实源。

<a id="flow-22"></a>

### FLOW-22 · P2 · 节目画面叠层与真实输出边界不够清楚

- **现象与影响**：节目画面内显示素材标题、轨道与时间码，竖屏项目中的横屏素材有黑边；这影响净画面判断。没有逐帧比较新导出，因此不把letterbox直接判作裁切错误。
- **证据**：现场，画面一致性未验证；[aerial-editor-loaded.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r51-brief-creative-audit/aerial-editor-loaded.json)。
- **根因与定位**：编辑元信息和实际画面共享画面层，预览安全区与导出裁切缺少明确提示。 定位：`ui/src/features/timeline/program-monitor.tsx`；元素/组件：`.nle-monitor-stage / 画面内名称与时间码`。
- **整改方案**：名称/时间码移到监视器chrome或可切换叠层；明确安全框、原画比例和项目裁切；源监视与节目监视职责分明。
- **可复验标准**：可一键看纯净节目画面；选取同一帧比对导出尺寸、裁切、变换与叠层；时间码始终可读且不入成片。
- **规范依据**：OpenCut监视器心智；MASTER专业工作台；NN/g 1、8。

<a id="flow-23"></a>

### FLOW-23 · P2 · 关键状态与表单大量使用低于正文令牌的字号

- **现象与影响**：源码阶段状态9.5px、资源库详细元数据10px，生成错误也有10px；这些包含可决策信息。生产DOM、对比度、200%与读屏本轮不可测，不判定实际CSS尺寸或对比度通过。
- **证据**：源码风险，实测度量未验证；[source-style-audit.json](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r55-flow-source-review/source-style-audit.json)。
- **根因与定位**：紧凑样式没有区分辅助时间码和关键任务信息，分散字面字号绕过令牌。 定位：`ui/src/styles.css:3635–3638、4459–4460；ui/src/features/creative.tsx:5992–5993`；元素/组件：`.creative-phase-status / .external-library-detail-copy / 镜头任务错误`。
- **整改方案**：关键正文13–14px、辅助11–12px；只有非关键时间码/快捷键可9–10px，集中令牌控制；按实测检查命中区/对比度/放大。
- **可复验标准**：真实DOM关键文本遵守令牌；文本对比≥4.5:1，图标/状态≥3:1，关键命中≥32且绝对≥24；200%不丢信息，焦点可见。
- **规范依据**：MASTER Typography、Controls；WCAG 1.4.3、1.4.4、1.4.11、2.5.8。

## 5. 统一工作台的设计方向

稳定项目上下文比新增工具更优先。项目外壳持续显示项目、当前对象、创作稿/Timeline版本和保存状态；前期、制作、后期之间共享选择与任务结果。

```mermaid
flowchart LR
  P[唯一项目上下文与编辑会话] --> A[前期：需求·创意·脚本]
  P --> B[制作：角色·场景·分镜·画布]
  P --> C[后期：剪辑·审片·导出]
  A --> B --> C
  L[统一素材索引] --> B
  L --> C
  S[选择驱动属性] --- B
  S --- C
  T[任务与版本状态] --- P
```

1. **保留一个项目和一个Timeline。** 六阶段是项目流程；四阶段是前期创作子导航。把映射写进导航和返回动作，避免同一层级出现两套相互替代的流程。
2. **中心永远是内容。** 脚本显示段落，角色显示形象与设定，分镜显示镜头，剪辑显示节目与时序，审片显示交付候选。检查结果压为摘要，问题定位到内容。
3. **AI围绕当前任务操作。** 用户给目标、素材或修改意见；AI给计划与可审阅预览。ID、路径、provider/model、连续性键属于高级检查器。意图与renderer解耦。
4. **借鉴OpenCut的工作关系。** 素材→源监视/节目监视→时间线→上下文属性；高频剪辑直达，低频功能随选择出现。参考[OpenCut](https://github.com/opencut-app/opencut)的交互心智，不复制源码或替换内核。本轮未重新审查OpenCut上游代码。
5. **检查绑定对象与版本。** “内容通过”“技术通过”“权利可交付”各自有范围，汇总为一个候选的交付状态。既有成片不代表当前编辑版已通过。
6. **导出有自己的工作面。** 输出预览、规格、目录、检查、可选封面和进度构成任务；剪辑时间线不再占据导出主体。唯一主CTA始终可见。

所有新增状态投影、模式映射和媒体语义继续位于 `himind-short-video` 应用层，Agent只提供通用Capability/Workflow/Job/Artifact能力。

## 6. 分批实施与退出条件

本表扩展既有[剪辑整改矩阵](media-studio-desktop-ui-remediation-matrix-2026-11-11.md)，本轮只提出方案，没有激活新实现。先解决版本与保存，再调整工作面，最后集中验收全流程。

| 批次 | 范围 | 主要文件 | 退出条件 |
| --- | --- | --- | --- |
| W1 项目与版本信任 | FLOW-01/03/04/05/18/21 | app、Timeline编辑会话、project-status、BriefPane、交付候选 | 跨阶段/项目/关闭统一保存保护；版本与成片指标一致；交付不静默选择错误对象 |
| W2 创作意图与入口 | FLOW-02/06/07/10 | create-dialog、creative、ai-creation-bar、应用层模式投影 | 短剧/真实剪辑/代码动画三起点；同renderer提示正确；字段校验准确；AI计划预览后执行 |
| W3 内容优先的前期与制作 | FLOW-08/09/11/12 | creative、drama-series-panel、atelier-production-chain | 首屏直接编辑脚本/镜头；参考可跳过；检查有范围；视频/图片动作语义正确 |
| W4 素材与任务 | FLOW-13/14/16 | 素材投影、external-media-library、timeline面板、task-center | 一个素材索引、多视图；同名输出可区分；失败/待归档有恢复路径；结果回正确对象 |
| W5 审片与交付工作面 | FLOW-17/19/20/22 | review、timeline-editor导出分支、cover-dock、program-monitor | 候选视频内嵌审片与时间码定位；导出无需横向滚动；品牌可选；净画面可核对 |
| W6 全流程桌面验收 | FLOW-15/23及全部回归 | 共用模态/抽屉、styles令牌、真实生产验收脚本 | 四档/双主题/键盘/200%/DOM/读屏及各态形成证据；不得用原型替代真实扩展 |

## 7. 整改后的完整复验场景

这些是待执行验收条件，不是本轮通过清单。新建、AI应用/撤销、保存失败和新导出使用工作区专用样本；不覆盖或删除用户既有项目，不用付费Provider造测试。

| 编号 | 复验路径与判定 |
| --- | --- |
| RV01–04 | 三类任务和空白项目创建；精准必填校验；当前Brief与旧计划差异；项目/创作稿/Timeline版本始终可辨 |
| RV05–08 | 相同renderer下AI模式正确；脚本/分镜首屏有内容；虚构内容事实检查适用；角色AI计划与版本确认可用 |
| RV09–12 | 无参考视频可继续；视频/图片/音频生产链文案与动作正确；成本/计划预览后执行；选中镜头同步预览与属性 |
| RV13–16 | 三份同名成片可区分；未知时长不标静态；缺媒体重试/重关联；任务失败诊断折叠且回正确镜头 |
| RV17–20 | dirty离开阶段/项目/创作稿/窗口四类路径保护；保存失败停留；版本冲突不覆盖；自动剪辑/AI预览→应用→撤销→保存重开一致 |
| RV21–24 | 审片当前候选、时间码意见回Timeline；QA绑定版本；时长冲突各入口使用同一门禁；900/1100/1440与320导出主操作可见 |
| RV25–28 | dirty与多视频并存时显式选择要保存的版本；中性/专项品牌封面可选；目录记忆范围明确；专用样本实际本地导出并登记媒体库、输出回链 |
| RV29–32 | 长任务运行/失败/取消/待归档可理解；所有模态Esc/trap/回焦；只用键盘走核心链；200%不丢内容 |
| RV33–36 | 全流程双主题；真实DOM四档几何；文本4.5:1/图形3:1/关键命中32且下限24与读屏；窗口重开恢复正确对象与已保存版 |

## 8. 几何、视觉与无障碍审计边界

**生产DOM几何未验证。** 当前只有原生截图和辅助树，不能取得元素left/right/computed padding；旧9311属于development，不拿来替代。截图上可见溢出与裁切，但没有以截图推算CSS像素并判通过。

| 关键元素 | left/right | 实测padding | 期望 | 差值/结果 |
| --- | --- | --- | --- | --- |
| 创作总览/阶段导航 | 未取得 | 未取得 | 标题/正文/尾部同基线，差≤1 CSS px；采用24px页面或12/16px紧凑令牌 | 未取得；几何未验证 |
| 脚本标题/段落正文 | 未取得 | 未取得 | 标题/正文/尾部同基线，差≤1 CSS px；采用24px页面或12/16px紧凑令牌 | 未取得；几何未验证 |
| 分镜/生成前检查 | 未取得 | 未取得 | 标题/正文/尾部同基线，差≤1 CSS px；采用24px页面或12/16px紧凑令牌 | 未取得；几何未验证 |
| 镜头编辑器 | 未取得 | 未取得 | 标题/正文/尾部同基线，差≤1 CSS px；采用24px页面或12/16px紧凑令牌 | 未取得；几何未验证 |
| 剪辑工具栏/属性 | 未取得 | 未取得 | 标题/正文/尾部同基线，差≤1 CSS px；采用24px页面或12/16px紧凑令牌 | 未取得；几何未验证 |
| 媒体资源库模态 | 未取得 | 未取得 | 标题/正文/尾部同基线，差≤1 CSS px；采用24px页面或12/16px紧凑令牌 | 未取得；几何未验证 |
| 审片页 | 未取得 | 未取得 | 标题/正文/尾部同基线，差≤1 CSS px；采用24px页面或12/16px紧凑令牌 | 未取得；几何未验证 |
| 导出参数/封面 | 未取得 | 未取得 | 标题/正文/尾部同基线，差≤1 CSS px；采用24px页面或12/16px紧凑令牌 | 未取得；几何未验证 |

正文13–14px、辅助11–12px、关键命中≥32×32且绝对≥24×24来自本产品MASTER；正文对比≥4.5:1，非文本≥3:1来自WCAG。FLOW-23只记录源码字面值风险，不用该值冒充computed style；200%/320重排、全流程键盘、focus trap与读屏不得勾为通过。

## 9. 本轮门禁、改动与保全

| 验证 | 本轮结果 | 证据 |
| --- | --- | --- |
| UI `npm run typecheck` | 通过，exit 0 | [log](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r55-flow-source-review/ui-typecheck.log) |
| UI `npm run test:ui` | 336/336，通过 | [log](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r55-flow-source-review/ui-tests.log) |
| 插件 `go test ./...` | 通过，主包104.943s | [log](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r55-flow-source-review/go-tests.log) |
| 三既有项目详情/Timeline | 6/6不变 | [JSON](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r54-save-protection-audit/business-data-preservation.json) |
| 42个问题证据引用 | 文件全部存在 | [JSON](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r55-flow-source-review/evidence-reference-check.json) |

R57以评审者身份只读复核20/20项报告与证据一致性，见[复核原件](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r57-flow-audit-review/review-checks.json)。这表示报告结论有依据，不表示UI问题已修复。

本轮只新增审查报告、结构化问题/覆盖/几何未验清单、验证日志及长任务记录。业务源码保留既有dirty；未新建业务样本，未提交/推送/发布，未重建/激活插件或替换正在运行的Agent。没有页面实现改动，因此不以重建运行环境替代审查，也不宣称完成页面整改验收。

Agent源码未修改，本轮没有重跑Agent frontend/Rust门禁；历史`cargo check --locked`的MSVC c1.dll D8050仍是未解决环境项，不能用先前release build成功改写成check通过。

回退仅涉及本轮新增文档/证据及任务记录：R50记录原任务文件备份，R56写报告前若已存在则保留report.before；后续只能按这些局部回退点处理，不整体回滚工作树。

原生UI恢复、生产DOM及高风险写入分支属于未验边界；下一实施轮先解决FLOW-03并恢复真实证据通道。A17保持开放。A1–A16是历史里程碑，不代表本次23项问题已经关闭，尤其A1/A10相关体验需在整改后重新复验。

## 10. 证据索引与规范

- [结构化23问题](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r55-flow-source-review/findings.json)；[28区覆盖矩阵](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r55-flow-source-review/coverage.json)；[几何未验证清单](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r55-flow-source-review/geometry-unverified.json)。
- R50新建/身份截图：`r50-flow-audit-baseline/`；R51–R53真实页面截图和树实际均存于`r51-brief-creative-audit/`；R52目录存三项目基线；R54存限制、源码摘录和after。R53命名目录为空，不能把它作为截图证据。
- 自有规范：[MASTER](../design-system/himind-media-workbench/MASTER.md)、[界面用词](ui-copy-terminology.md)。MASTER四阶段适用于创作稿，并非简单过时；与项目六阶段需要明确映射。用词文档中的旧简易/专业模式及18082口径应在实施时同步。
- 外部依据：[NN/g十条启发式](https://www.nngroup.com/articles/ten-usability-heuristics/)、[WCAG2.2](https://www.w3.org/TR/WCAG22/)、[ARIA APG模态对话框](https://www.w3.org/WAI/ARIA/apg/patterns/dialog-modal/)。规范用于给出可复验标准，未把参考条款当作已通过认证。
- 历史剪辑实施结果：[真实激活与验证记录](media-studio-real-extension-activation-2026-11-12.md)；[工作区整改设计](media-studio-editing-workspace-redesign-2026-11-12.md)。这些历史局部证据不能外推本轮全流程通过。


## R301–R315 · 媒体预览异常与恢复

UI46：版本预览读取失败原来只把内部capability错误显示在模态背后，用户看不到失败原因。380改为版本旁的读取、缺文件、失败和重试反馈，错误使用12px文字与语义颜色，按钮32px；状态通过role=status和aria-describedby关联。比较区复用标准键盘播放器。切换创作稿清理请求标记并释放预览URL，过期读取不会覆盖新稿；并发跨稿只做实现核对，尚未实机。媒体模型仍在应用层。

R309–311在production1440浅色实测视频/图片/音频各自的缺文件、损坏文件、无文件九分支，缺视频重试即时显示读取中，未再出现模态背后的原始capability错误。Esc关闭回32px镜头入口，2px焦点可见。R313–314在专用R306目录补回可读文件，原重试入口分别恢复5秒视频、图片和60秒音频；创作稿保持r2。比较区标准播放器播放、Tab到32px静音与2px焦点通过。只覆盖该主题宽度，完整比较失败/跨稿并发/其余宽度主题及读屏不外推。

门禁：UI typecheck/build、最终365/365测试；production capability validate/build/Go测试；Agent frontend check:ui/build、cargo fmt/check（进程内DEBUG0）及release构建通过。运行中的Agent保持PID39276与原0.3.93二进制，未替换。回退点为r307-preview-feedback380/before局部备份，不整体回滚dirty。

下一轮原件复核R312为18/18、R315恢复复核6/6；62保护文件未变。矩阵维持13/22/1，RV10/RV15增加本批局部证据；RV32真实200%仍pending，A17开放。

[380身份与142资源](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r308-production380/identity.json) · [异常原件复核](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r312-error-evidence-review/review.json) · [恢复原件复核](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r315-recovery-review/review.json) · [音频三态截图](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r311-audio-empty380/audio-all-errors.png)。


## R316–R326 · 导出布局与草稿恢复收纳

UI47：320窗口的常驻恢复块挤压导出主按钮。381使用原生details/summary，默认“未保存草稿 · 恢复选项”，摘要32px；恢复/下载/较早稿/使用已保存版的处理逻辑不变，存储错误仍直接显示。Space/Enter开合、Tab进入恢复动作、2px焦点已在production实测。展开后Tab到主导出会自动滚动，未清除或恢复真实旧稿。

381已通过单插件本地启用；正式注册目录142资源与源码完全一致，包SHA256 eaf3df7969e6d74849728879e2dc327084356ca5110cb1367237e31581667f52。Agent PID39276/18181/production保持运行。UI365/365、typecheck/build、Go tests/build、Agent前端check:ui/build、Rust fmt/check（进程内DEBUG0）及release构建通过；候选测试确认与启用原件保留。局部备份见r321-recovery-disclosure381/before。

真实320/900/1100/1440双主题八组导出主按钮均32px、完整位于可视区、无横溢，RV24转verified。下一轮只读复核R324为8/8，R326六组补验均通过，62保护业务文件未变。R320旧light320实际为dark，已改名theme-click-no-change并保留limitation，不计浅色通过；本次浅色重新取得原件。当前媒体库读取出现不可用，尚未处理，不将布局证据外推为整链通过。

矩阵14 verified/21 partial/1 pending；A17开放。真实200%、创作稿完整键盘链、全流程四档双主题、运行任务与读屏实听仍待。

[381生产身份](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r322-production381/identity.json) · [320原件复核](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r324-recovery381-review/review.json) · [六组几何](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r325-export381-widths/geometry.json) · [最新矩阵](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r326-export381-review/matrix.md)


## R327–R349：预览焦点与创作稿键盘保存

生产当前已本地启用 **0.96.384**，18181 / production / PID39276；Agent仍0.3.93 release/0173691。142资源与源码同源，包SHA256：`c72d7988f92188677dfa4c66465edf0f6a644de511737d850581bd94ac3ff5e0`。Agent重新构建通过，运行中的二进制未替换、未停止。

- **UI48（P1）**：预览读取时native disabled导致焦点落body；382保留焦点后，播放器插在按钮上方又把按钮推到top823.8、超出模态。383保留ARIA加载状态与请求防重，将播放器移到操作后。1440深色载入前后按钮top579.8不变，高32px、2px焦点；浅色按钮top225.8可见。Tab进入进度、方向键0→0.1、Enter播放/暂停、Esc回编辑镜头1。结论限本次成功视频路径，不外推全部媒体。
- **UI49（P1）**：318浅色空路径错误提示插在操作上方，重试按钮bottom626.8被固定页脚约606遮挡。384将错误/读取提示移到操作后，保留role=status与aria-describedby。实测浅色top503.8/bottom535.8、深色top459.8/bottom491.8，重试前后位置不变，32px/2px、无页面横溢。318是实际窗口宽度，不能记作320或真实200%。已测条件修复通过。
- **RV31新增局部证据**：90秒保护稿仅只读键盘导航；专用R306稿完成纯键盘筛选选择→Tab到分镜编辑→追加验收文字→Esc/CtrlS→重开，真实revision2→4。版本增长来自现有分镜与宫格两次更新，不据此认定重复保存。保存也执行旧Take候选状态与连续性默认值规范化；媒体路径、镜头ID和未选择状态不变。该稿保留验收文字，回退点r340/before-fixture。62份受保护业务文件未变。

门禁：384 UI typecheck、365项UI测试、UI build、Go tests/build（130秒）、Agent check:ui/前端build、cargo fmt/check(DEBUG0)/release（3m23s）、包校验、候选测试与确认均通过。原件复核R338为6/6、R340为4/4、R342为7/7、R348为8/8。已有编译warning和bundle体积提示保留，未将其当作失败。

当前矩阵 **14 verified /21 partial /1 pending**，A17保持开放。RV32真实200%、完整定义/叙事/生成/交付键盘链、三媒体完整动作与各态、真实任务运行、全流程四档双主题、读屏实听、宿主关闭确认仍未完成。导出页媒体库加载曾失败，串行API读取恢复成功，但界面缺少就地重试，根因未闭；布局通过不代表该分支通过。

[384门禁](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r345-error-order384/gates-index.json) · [384启用](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r346-production384/identity.json) · [1440焦点原件复核](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r338-preview383-review/review.json) · [键盘保存复核](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r342-keyboard-save-review/review.json) · [318浅色几何](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r347-narrow-error384/validation.json) · [318深色复核](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r348-narrow-dark384/review.json) · [最新矩阵](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r349-final-document-review/matrix.md)。


## R350最终复核与预算停止

下一轮只读原件复核 **20/20**；384的142资源同源，62保护业务文件和R78/R82两条测试Timeline未变。生产Agent PID39276保持运行，路径`C:\Users\mrma6\AppData\Local\HiMindAgent\versions\0.3.93\himind-agent.exe`；仅构建了工作区`HiMind-Agent/target/release/himind-agent.exe`，未替换运行实例。窗口恢复1440×760深色。

授权上限R350已用完，按long-task-driver记stopped，非done。A17仍开放，矩阵14/21/1；延长同一任务后从R351继续，优先媒体库异常就地恢复与完整叙事/分镜键盘链，再补真实200%可用入口、三媒体全态、真实任务运行及读屏。没有commit/push/publish，也未整体回滚dirty。

[20/20原件复核](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r350-final-review/review.json) · [最终矩阵](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r350-final-review/matrix.md) · [R350恢复上下文](../../.himind/long-tasks/20261108-unified-media-studio-maturity/session-context-20261113-r350.md)。


## R351–R365 · 媒体库恢复与选择器桌面布局

同一任务已获授权延至R400，当前active。生产插件0.96.386，SHA256 63f392e0292fb244fbae883e29b0cfcf1ca57fa255ce9d220572482c76fdd3cc；Agent仍PID39276 / 18181 / production / 0.3.93 release/0173691，运行路径未替换。142资源同源，62保护文件未变，R82 Timeline仍第3版。

|问题|修复与原因|已验范围与边界|
|---|---|---|
|UI50 · P1|共享媒体库读取合并进行中请求；目标切换不重复读取；失败保留目标与列表，未确认/离线/只读目标阻断采纳；增加就地重试。选择器类型自动搜索，忽略过期请求。|385真实1440双主题刷新/目标保留、真实4视频类型/查询恢复、Esc回焦通过；loader失败恢复单测通过。真实读取失败未复现，不判生产错误恢复完成。|
|UI51 · P2|类型命中25.5px→32px；标题/工具栏/列表共用16px内容基线，窄窗12px；工具栏换行，窄窗正文单一滚动；条目有pressed语义。|386真实1440与320×641双主题；主操作键盘可达、Tab循环与2px焦点通过。900/1100、三媒体全态和读屏未在本批补齐。|

几何：1440标题/工具栏/列表内容left177px；320为22.60px，差值0px；内边距分别16/12px。四类型按钮均32px；320主操作top557.27/bottom589.27，完整处于641px视口内。四组scrollWidth=clientWidth。依据本地MASTER桌面控件/内容基线、WCAG2.1.1/2.4.7/2.5.8；DPR2不等于真实200%。

门禁：368/368 UI测试、typecheck/build、生产validate/build/package/candidate/test/confirm、Agent check:ui/frontend build、cargo fmt/check(DEBUG0)/release均通过；release3m16s，既有warning保留。UI51为可逆样式改动，复用现有测试与真实几何，不增加镜像断言。局部回退点r352/before和r359/before，保留全部原dirty。下一轮只读原件10/10；A17仍开放，矩阵14 verified /21 partial /1 pending。

[386真实身份](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r361-production386/identity.json) · [门禁](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r360-build386/gates-index.json) · [1440几何](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r362-picker386-1440/geometry.json) · [320几何](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r364-picker386-320-real/geometry.json) · [原件复核](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r365-picker386-review/review.json)。


## R366–R380 · 创作表单与生产恢复

当前production已本地启用 **0.96.387**，18181 / production / PID24844，Agent0.3.93 release/0173691，原安装路径与state保留。R374用户一次性授权重启后，停止/启动命令均被自动审批拒绝（blocked by policy、未执行）；用户手动结束旧PID39276并启动原安装版。后续保持新实例运行。工作区Agent release仅完成构建，没有替换生产二进制。

UI51已补900/1100双主题，与1440/320合计八份真实选择器几何，下一轮原件复核8/8；标题、工具栏、列表基线差0px，内边距16/12px，类型控件32px。未导入素材，真实媒体库失败恢复仍未复现。

UI52（P2）：创作台继承的单行输入只有30px，低于MASTER关键命中32px。应用层统一field/field-input的min-height到control-height-md，多行原高度保留。387真实1100故事双主题10个表单输入及900需求双主题7个表单输入均32px；AI创作栏也为32px。Tab到主角目标/主题，2px焦点可见，无页面横溢。仅本批宽度与主题结论，320/1440待补。局部回退点r371-creative-fields387/before，媒体模型与唯一Timeline未改。

R369–370专用R306稿完成主题与一句话故事纯键盘编辑、CtrlS、dirty切页确认/Esc、Home/End切页，revision10→12；正式稿未改。本批复查专用稿仍r12，62保护业务文件未变。完整创作/生成/交付键盘链仍未完成。

门禁：387 UI typecheck、368/368测试、build，production validate/build/package/candidate/test/confirm，Agent check:ui/frontend build、Rust fmt/check(DEBUG0)/release均通过。宿主本地构建重新打包，实际启用SHA256 **68bad79ef25f3dbdae0d1855e55602a216b525904c2e3097c310e3fce84b2bb4**；142/142资源与源码一致。R372候选b9aaf9ed为重打包前历史证据，不能当作当前启用SHA。R380独立原件复核8/8。

累计52项问题；36场景仍 **14 verified /21 partial /1 pending**，A17开放。真实200%、读屏实听、完整键盘链、三媒体各态及运行任务、全流程四档双主题、宿主关闭与真实媒体库失败恢复仍待验。

[387实际身份与资源](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r377-production387-identity/identity.json) · [1100故事双主题](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r378-fields387-1100/geometry.json) · [900需求双主题](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r379-brief387-900/geometry.json) · [R380只读复核](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r380-review-and-reports/review.json)。

## R381–R399 · 表单窄窗补验与键盘页签显露

当前production本地启用 **0.96.388**，SHA256 `47a0e09ae070db5db4040c314ecb8555e3a0af136370bb6ae86a0960bd972cae`。原Agent仍PID24844 / 18181 / production / 0.3.93 release/0173691，运行路径与state保留；主窗3543392、创作台6883900。R392的142/142应用资源与当前源码一致；checksums.sha256属于包生成元数据。R390候选e6d134e4是宿主重打包前历史SHA，不代表当前启用包。

UI52补充：R381–384取得320×641需求/故事双主题原件，单行表单控件32px、Tab焦点2px且自动滚入可视区，无页面横溢。R384独立复核8/8；结合此前1100故事/900需求证据，仍不外推完整1440表单、全部创作键盘链或200%。

**UI53 · P2 · Windows WebView2**：实际277×641窄窗，视觉页签按End选择“资产锚点”后原left234/right323，标签落到视口外。应用层在接受导航后先focus({preventScroll:true})，再scrollIntoView({block:'nearest',inline:'nearest'})；保留dirty导航保护、单一tabIndex0和唯一Timeline。依据WCAG2.1.1、2.4.7、2.4.11及ARIA页签键盘模式。

388真实验收：对象导航筛选R306→选择专用稿→视觉阶段→End/Home/方向键；资产锚点left169/right258，参考视频left11/right100，分镜left102/right165。选中页签边框盒和名称完整处于277px内，控件32px，计算焦点2px且可见；仅一个Tab停靠点，页面scrollWidth=277。浅色包含Home、右移至分镜/末项、右键循环首项和左键循环末项；深色包含End/Home及左右循环。R394只读复核10/10，R396复核5份键盘原件，R398独立复核双主题10/10。滚动容器外的焦点周长未独立几何测量，不据此声明WCAG2.4.13全项通过。

空态覆盖：参考视频空路径/禁用分析、资产锚点0项均真实可见；未为造态删除业务文件。dirty取消和失败导航本次未重复实测，保留已有边界。R396的62保护文件相对R351基线无变化；本批未单独复查R78/R82 Timeline。专用R306保持第12版，未编辑或保存内容。主题已恢复浅色，生产窗口保持运行。

门禁：R389 UI typecheck、368/368测试、UI build，production插件Go tests/build（119.489秒）、Agent check:ui/frontend build、cargo fmt/check（仅进程内DEBUG0）及release（3m08s）通过；R390 validate/package/candidate/test/confirm通过。144个既有Rust警告保留。工作区新Agent仅构建，未替换运行中的安装版；R388后未再改业务源码，因此不重复构建。

局部回退点：evidence/r388-tab-scroll388/before，基线22abe5e06dc68a04715028c0f870b8098eefef4a；只反向本轮差异，保留原dirty。累计53项问题；A17开放，36场景仍14 verified /21 partial /1 pending。真实200%、完整创作/生成/交付键盘、三媒体全态、真实运行任务、全流程四档双主题、读屏实听、宿主关闭及媒体库真实失败恢复仍未完成。DPR2与scale1不等于200%。

[388实际身份](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r392-production388-identity/identity.json) · [388门禁](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r389-build388/gates-index.json) · [旧裁切原件](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r387-visual-tabs-keyboard/finding.json) · [浅色End截图](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r393-visual-end388/end-light.png) · [浅色键盘几何](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r395-home-arrows388/geometry.json) · [深色几何](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r397-dark-tabs388/geometry.json) · [10份原件复核](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r398-dual-theme-review/review.json)。



## R400 · 最终复核与预算停止

最终原件与当前身份复核 **23/23**；原18181/production/PID24844在线，388实际启用SHA和142资源同源，62保护文件未变。UI53的10份双主题原件通过；全矩阵仍14/21/1，A17开放。达到已授权R400上限，任务记stopped，未记done；延长同一任务后才从R401继续。没有commit/push/publish、停止production或整体回滚dirty。

[最终复核](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r400-final-review/review.json) · [当前身份](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r400-final-review/identity.json) · [最终36场景矩阵](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r400-final-review/matrix.md)。

## R403 当前有效范围 · 2026-11-13

用户明确不需要窄屏、读屏、200%放大等审查。本任务从现在起聚焦正常Windows桌面的完整创作流程、素材/镜头/候选、任务反馈、版本、保存恢复与交付。取消四档尺寸与双主题的组合穷举、完整纯键盘链穷举；保留常用快捷键、正常可读性和每次页面改动的真实production e2e。

36个复验编号保留，RV32标记excluded而非通过；当前35项在范围内，14 verified /21 partial /0 pending，另1项excluded。缩小审查范围不使其他partial自动变为通过。下文历史轮次中的窄屏/读屏/200%待验描述仅保留原时态，当前以本节和R403有效矩阵为准。A17仍开放。

剩余重点：三媒体生产/候选比较采纳/重关联，实际任务运行与回正确镜头，项目/创作稿/Timeline版本链，AI预览→应用→撤销→保存→重开，dirty与多成片保存选择、目录记忆，媒体库真实读取失败恢复，以及脚本/事实引用/角色计划/交付门禁。原生关闭保护仍受保持现有production运行、不替换宿主的边界限制。

[当前有效矩阵](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r403-desktop-scope/matrix.md)。仅更新审查范围与记录，未改业务实现，未把未验分支记为通过。production仍18181 / production / PID24844，创作台0.96.388。



## R408 · UI54 顶部左侧导航整改 · 2026-11-14

生产已启用 **0.96.390**，最终SHA256 `4c5be06e51fedfd5fe4cd07b7e89f442241334000f88ef0f6711dc1def896d52`。工作区、项目与素材、当前项目明确标名，项目工具与创作流程拆为两行各48px；侧栏使用面板图标，创作稿退出为“返回项目”，“搜索”改“搜索命令”。筛选无结果明确显示“没有匹配”，可清除恢复，避免误报无素材或诱导新建。

真实生产入口、侧栏开关、筛选空态/清除、目录选择取消、来源稿返回原项目均通过。1536×890真实DOM：两行左右padding12px，左基线差0，主要按钮32px，六阶段各68×32，无横向溢出；当前项目完整显示。第3版项目/来源稿第11版的19个根文件哈希未变，保留已应用第9版/最新第11版未应用提示。本项未重测dirty离开或全部生成异常，不提高全流程覆盖计数。

R407 typecheck、368/368 UI测试、Vite build、Agent check:ui及生产Gateway Go tests/build、validate/package/candidate/extension.test通过；R405 Rust fmt/check(DEBUG0)通过，后续未改Rust或替换宿主。142/142打包资源与工作区对应资源同源。原Agent仍PID24844 /18181/production，窗口3673844；未commit/push/publish或整体回滚dirty。累计54项，A17开放，35项范围内仍14已验/21部分，另1项移出非通过。窄屏/读屏/200%等专项已按用户要求移出。

[完整整改与几何报告](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r408-navigation-final/RESULT.md) · [真实界面验收](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r408-navigation-final/e2e-result.json) · [顶部实机图](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r408-navigation-final/navigation-top.png) · [当前生产身份](../../.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r408-navigation-final/production-identity.json)。前文版本号与范围保留对应历史轮次时态，当前以本节为准。

## R410–R414 · UI55：应用版本与打开创作稿分离

Windows正常桌面已验证，生产扩展 **0.96.391**，最终激活包SHA256 `06e2a88b0baa2f5ef1fa6020a1675a1252221880c94005e3ff6f5ee22edb2411`。累计55项发现，A17仍开放，RV04完整版本链仍partial。

- 问题：旧按钮标第9版却实际打开第11版，混用了项目已应用版本与当前稿件版本。现在“已应用第9版”为非交互状态，独立按钮“打开创作稿·第11版”；Inspector统一“打开创作稿”，创作稿顶栏统一“搜索命令”。不改变保存、同步与离开保护。
- 真实路径：项目第3版→打开当前创作稿第11版（已保存）→返回项目第3版，仍提示最新11版未应用；从侧栏切到无来源项目，不出现来源组或打开稿件入口，再返回契约版。最终保持正常桌面、浅色、侧栏收起。窗口标题“自媒体创作台”，窗口3673844。
- 真实DOM：1536×890、scale1、scrollWidth1536；两行各48px、左右padding12px；8个顶栏按钮32px且无重叠。已应用状态为SPAN/tabIndex−1，与打开按钮间隔8px；当前位置与来源组间隔12px。8/8几何断言通过。
- 门禁：R411 typecheck、368/368 UI测试、Vite build、Agent check:ui通过；生产Gateway `extension.plugin.build` Go tests 102.483s及build通过。R412 validate/package/包validate/candidate.save/extension.test通过；runtime是transport合约探测，不作业务验收。宿主本地重打包后最终SHA与初始候选不同，按最终06e2a88b记录。未改Rust，引用R405 fmt/check(DEBUG0)门禁，不重建或替换宿主。
- 保全：最终包/激活目录/工作区142资源三方一致；R29契约项目与来源稿19根文件未变，无来源项目project.json额外核对未变。不外推其他项目与Timeline。
- 旁路观察：无来源项目预览露出`not_generated`，字幕区出现“本机服务繁忙”并延续到返回项目；单独待排查，未记恢复通过。缺失真实来源文件的加载失败未造故障验证。用户移出的窄屏/读屏/200%与组合穷举继续排除。
- 证据：`.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r413-source391-production`保存真实AX与截图；`r414-source391-final`保存RESULT、DOM、身份、142资源、19保全、额外无来源保全、6/6交互与8/8几何断言。局部回退R411/before与rollback.json；记录备份R414/record-before。

生产18181 / production / PID24844，安装Agent0.3.93 release/0173691保持运行；两个已配置扩展工作区，未停止、重启、替换或另起18082。未commit/push/publish，既有dirty保留，媒体领域模型和唯一Timeline仍在应用层。

## R416–R420 · UI56/57：字幕项目隔离与状态文案

Windows正常桌面真实验收完成，生产扩展 **0.96.392**。累计57项发现，A17开放，35项范围内仍14已验/21部分，另1项移出。局部错误恢复不外推完整创作流程通过。

- **UI56/P1**：字幕组件跨项目复用，成功读取没有清除旧错误。实机曾观察繁忙错误延续到返回项目；未观察错写，不声称已经错写。现在按工作区/项目隔离组件，读取开始清空旧内容和反馈，分别处理读取中、读取失败、保存失败与已保存。读取失败显示“未读取”、原因和“重试读取字幕”；保存失败保留编辑并独立重试保存。
- **UI57/P2**：预览及交接摘要的not_generated统一显示“尚未生成”；缺少字幕input/data.json显示“当前项目尚无字幕输入；生成旁白或对齐字幕后再读取。”依据：本地设计系统、Nielsen系统状态可见/错误恢复、WCAG3.3.1/3.3.3。修改仅在应用层inspector.tsx、userFacing.ts与插件manifest/界面资源。
- **真实路径6/6**：项目与素材→无来源项目第1版→字幕缺输入错误（不混报空字幕）→点击真实重试，观察读取中后保留同一缺输入原因→切回契约项目第3版，成功显示0条空字幕且无外项目错误→恢复原项目、侧栏收起。预览和交接摘要均中文。窗口标题“自媒体创作台”，ID3673844，1536正常桌面浅色。
- **真实DOM6/6**：1536×890/scale1/scrollWidth1536，两行48px/左右12px，8个顶栏按钮32px无重叠；已应用状态SPAN/tabIndex−1与打开动作间隔8px。错误态字幕section left1233/right1528/width295，scrollWidth=clientWidth295；重试104×32、复制诊断78×32，均在section内，间隔6px。导出诊断未采样字幕内标题/正文边框盒，内部基线几何未验证，不凭截图补判；未做用户移出的专项。
- **门禁**：R417 typecheck、368/368UI、Vite build、Agent check:ui通过；production Gateway extension.plugin.build Go tests104.149s/build通过。R418目录validate/package/包validate/candidate.save/extension.test通过；transport探测不充当业务验收。Vite既有大块警告保留；Rust未改，沿用R405 fmt/check(DEBUG0)，未构建或替换宿主。
- **制品与保全**：宿主单插件本地构建启用后的最终包SHA256为478ee6763c923095a78e49ff793be730b61de7257a82bf939ee45c911ffa4fcb；初始候选1d717906…仅作R418历史。最终包/激活目录/工作区142资源三方一致，19业务根文件和额外无来源project.json未变。生产18181/production/PID24844，安装Agent0.3.93 release/0173691保持运行；未commit/push/publish或整体回滚dirty。
- **证据与边界**：r419-subtitle392-production保存入口、错误、重试、恢复截图/AX；r420-subtitle392-final保存6/6交互、6/6DOM、身份、哈希与保全。局部回退r417-subtitle-context-fix/before及rollback.json，记录备份r420/record-before。保存失败带编辑、快速并发、完整字幕编辑写回未做真实UI测试；三媒体/任务/版本链等A17剩余项保留。


## R423–R428 · UI58：工作区入口修复与任务回链

生产扩展0.96.393，最终包SHA256 18f5ba4fc6b261d82033e00f1c4a9f5a9eb3c0534dda16fbf604d779ec26f2b8；A17开放，累计59项发现（UI59待修），35范围内14已验/21部分、1移出。

- UI58/P1：原生选择器返回{path}，应用误当字符串而静默忽略。仅修app.tsx读取响应对象与manifest，领域模型和唯一Timeline不变。取消选择保留当前项目；真实选择既有himind-short-video后24项目/16稿正确加载；往返原himind-extensions后恢复契约项目第3版、1536浅色、侧栏收起。R408只有取消证据，不外推当时成功分支通过。
- 任务中心12个镜头任务：待归档任务返回镜头4并定位归档按钮；已保存任务返回镜头1及其720p采用版本。未点击生成/归档/采纳/保存，不外推真实运行、失败、取消、重试或候选应用。UI59/P2新发现：已保存镜头1详情仍称“生成已完成，待确认归档”，与任务中心和采用版本矛盾，另轮处理。
- 门禁：R424 typecheck、368/368 UI、Vite build、Agent check:ui、生产Gateway Go tests101.928s/build通过；R425 validate/package/包validate/candidate.save/extension.test通过；Vite既有大块warning保留，Rust未改沿用R405。宿主本地启用后最终18f5…包与初始候选57bff…区分记录。
- 真实DOM：1536×890/scale1/scrollWidth1536；镜头4归档按钮132×32、位于可见区。未改布局；内部标题/正文基线未采样，几何未验证。用户排除窄屏/读屏/200%等专项继续排除。
- 5/5实机断言、142资源三方同源、44业务根文件保护通过（契约项目及来源稿19、90秒稿19、关联项目5、额外无来源project.json1）；不外推全工作区。production18181/PID24844/profile production，安装Agent0.3.93 release/0173691保持运行。未commit/push/publish/整体回滚dirty。
- 原件r427-workspace393-switch；汇总、DOM、身份、资源和保全r428-workspace393-final。局部回退r424-workspace-picker-fix/before与rollback.json；记录备份r428/record-before。

## R430–R435 · UI59归档状态394核对

生产扩展 **0.96.394**，最终包SHA256 `c2701a2428227df8f256ff295f873406cf8baea18cd695ad4e889ca2ec1b4df1`。UI59在本次两状态样本范围内实机通过，A17保持开放。

- 改动与原因：任务成功只表示生成结束，不能直接显示待归档。`ui/src/features/creative.tsx`复用现有`videoArchiveRecoveryState`，匹配任务Take、持久化成功状态及关联项目artifact后，显示“视频已归档为镜头版本。”；待确认与部分归档仍保留待归档提示。未改媒体模型、Timeline或归档写入逻辑。局部回退见`../r430-saved-task-status-fix/before`及`rollback.json`。
- 真实验收：窗口“自媒体创作台”3673844，90秒稿第358版，从任务中心打开镜头1，显示已归档、采用720p Take且无归档按钮；打开镜头4，显示待确认归档、原任务ID及归档按钮。3/3断言通过，未点击生成、归档、采用或保存。AX/截图见`../r433-archive394-real/09-saved-shot1-settled.ax.txt`、`09-saved-shot1-screenshot-1.jpg`、`14-pending-maximized.ax.txt`、`14-pending-screenshot-1.jpg`。
- 门禁：R430 TypeScript、368/368 UI tests、Vite build、Agent `check:ui`通过；production Gateway build第一次240秒客户端超时，未作为成功；确认在线且无残留构建后增加transport超时再试，获得Go tests cached/build成功回执。R431目录validate、package、包validate、candidate.save、extension.test（state=passed）通过。Vite既有大块warning保留。未改Rust，沿用R405已记录门禁，不重建或替换宿主。
- 同源与保护：最终包/启用目录/工作区142/142资源一致；44/44业务根文件未变（契约项目与来源稿19、90秒稿19/关联项目5、无来源project.json1），不外推全工作区。详见`verification.json`、`resource-hashes.json`及`business-preservation.json`。R431初始候选0d68…与R432宿主最终c270…区别保存，以最终包为准。
- 几何边界：1536正常桌面浅色截图已保存；真实诊断在原生Raise恢复窗口后采样为1100×760/scale1/scrollWidth1100。没有新增布局修改，内部标题/正文基线未采样，不声明几何全通过，不补做用户移出的尺寸/主题/读屏/200%专项。
- 未完成：已关闭镜头回90秒项目，但切回原工作区时并行媒体下载窗口抢前景，原生目录选择器的AX缓存及输入焦点不可靠。尝试重绑/Raise/取消后仍存在，停止争用并请用户手动取消；**尚未恢复原himind-extensions契约项目**。这是清场状态，不能写成恢复成功。当前保持himind-short-video工作区，原生目录选择器6490302。后续先核对用户取消结果，再恢复原项目。
- 实例：18181 / production / PID24844，Agent0.3.93 release/0173691，`C:\Users\mrma6\AppData\Local\HiMindAgent\versions\0.3.93\himind-agent.exe`。两扩展工作区仍配置；实例保持运行，无停止/重启/18082/commit/push/publish/整体回滚dirty。

全流程仍为36编号/35范围内、14verified/21partial/0pending/1excluded；累计59项发现。真实运行/失败/取消、三媒体生产与候选采纳、版本链、AI应用撤销保存重开、dirty多成片与目录记忆、前期及交付门禁、真实repository.list故障恢复继续开放。下一轮独立只读复核。



R437独立原件复核最终19/19；截图真实JPEG已另存jpg，生产profile由health确认，首轮校验假设17/19原件保留。R438只读核对项目7/绑定稿346/当前稿358/物化记录329/Timeline2的不同含义，未自动修写历史数据，RV04仍partial。重建预检面板跨项目state未隔离是待实机核实的源码风险，不声称已发生错写。本节完整证据目录为`.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r435-archive394-final`、`r436-archive394-review`及`r438-version-chain-audit`。下一步先等待用户取消原生目录选择器6490302，恢复原工作区；不反复争用下载工具前景。

## R439–R445 · UI60：重建预检跨项目隔离

生产创作台0.96.395已启用，最终包SHA256 c7c070d78d9fad35bd92187b5cb5e00a2ea37d173795d6b086f0f48b99cfd8ae。同一任务继续，A17开放：36编号/35范围内14已验、21部分、0待验、1移出；累计60项发现。UI60仅在本次项目切换样本范围内完成真实验收，不提高完整版本链覆盖计数。

- 改了什么：R440真实复现A项目第3版/稿11的预检残留在B项目第1版无来源画面。inspector.tsx为预检组件加入工作区/项目/来源稿的上下文key，统一重置plan、错误、busy、确认与执行反馈；原实例异步返回不会填到新实例。仅此一处源码和manifest/生成资源变化，未改变重建写入契约、领域模型或唯一Timeline。
- 门禁：R441 typecheck、368/368UI、Vite build、Agent check:ui通过；production Gateway validate/extension.plugin.build通过（Go tests102.424s及编译）。R442目录validate/package/包validate/candidate.save/extension.test passed。Vite既有大块warning保留。Rust本次未改，沿用R405 fmt/check(DEBUG0)已记录结果，未重建或替换宿主。
- 实机：原宿主单插件更多→构建并生成测试制品启用395，再用宿主创作台入口刷新新root。项目与素材→A只读预检r3/稿11→B无来源项目第1版，旧预检消失、生成重建预览禁用→返回A初始入口→重新预检当前版本，显示缺少已采用视频镜头阻断。5/5实机断言，原件r444-rebuild395-real，截图为真实JPEG。窗口“自媒体创作台”3673844，1536正常桌面浅色；最后回原契约项目并收起侧栏。
- 同源与保护：最终包/激活目录/工作区142/142资源一致；45/45去重业务根文件未变，范围为此前契约项目/来源稿、90秒稿及关联项目与R440两个项目根文件，不外推全工作区。R442初始候选776a…不是宿主最终c7c0…，以本节最终包为准。5/5总体核对通过。
- 实例：PID24844 /18181/profile production，Agent0.3.93 release/0173691；可执行文件C:\Users\mrma6\AppData\Local\HiMindAgent\versions\0.3.93\himind-agent.exe。两已配置扩展工作区保持，Agent持续运行。未commit/push/publish、整体回滚dirty、停止重启或另起18082。
- 还没做：未点击任何重建执行/确认，未造生产故障；预检错误、执行确认态、快速切换未在本次生产样本独立触发；工作区与来源稿变化的重置为实现范围，实机覆盖的是跨项目。未新增DOM测量，内部几何未验证，不能把截图当测量；窄屏/读屏/200%等用户排除专项不执行。
- 恢复状态：用户确认取消旧目录框后，R439已真实恢复原himind-extensions契约项目3版，清空筛选并收起侧栏，4/4断言通过；R434–438恢复未完成表述仅属历史，当前已解除。
- 回退点：r441-rebuild-context-fix/before与rollback.json；只可局部回退本次改动，保留其他未提交改动。记录备份本目录record-before。后续独立复核后继续三媒体、版本链、任务与其他正常桌面业务验收。

## R450–R459 · UI61/62：生成提示与图片范围门禁

生产扩展 **0.96.397**，最终包SHA256 `6dcd995405e141328742a54ce8cb32925ffd86e52e6fec4a14b6c374132a89fa`。同一任务active，A17开放，累计62项发现；36编号/35范围内仍14已验、21部分、1移出。局部复验不升级完整生产/候选流程。

- 改动：396仅对实际图片/视频生成入口显示确认单提示，消除不可用audio.tts的误导。e2e发现单张图片按钮提示要求确认单却仍可用（UI62）；397复用既有shotGenerationScopeGate，按钮与函数入口均检查当前稿件版本及范围。有效pending仅重试保存时不要求重新生成；变更后需新请求的pending仍受scope检查。媒体模型、生成服务费用二次确认、唯一Timeline均保留原契约。
- 门禁：397 typecheck、368/368 UI测试、Vite build、Agent前端check:ui通过；production Gateway Go tests108.310s/build、validate/package/包validate/candidate.save/extension.test passed。未改Rust或宿主，未重建Agent；Vite既有大块warning保留。r457初始候选c2d99e74…与本节宿主最终包区分。
- 真实e2e：pytest/pywinauto连接现有production窗口3673844“自媒体创作台”，真实R194画布音频节点→编辑镜头→三媒体切换。6/6通过（13.97s）：音频无确认单提示及生成按钮，图片缺确认单时按钮禁用且提示一致，视频门禁保留；三媒体已有版本预览均加载，音频/视频进度可用且静音往返。没有使用computer-use。前期UIA定位/异步子树失败保留，未当产品通过。
- 原件：`evidence/r458-e2e397/junit.xml`、`pytest-keyboard-entry.log`、三媒体`*-before-preview.json/png`和`*-preview-loaded.json/png`、`context-restoration.json`。路径相对于同一长任务目录。
- 同源与保全：包/激活目录/工作区142/142资源一致；自动生成checksums.sha256另与激活目录一致，不算源码。45/45既有保护文件与R194 17/17根文件未变，不外推全工作区。已恢复himind-extensions、R29契约项目第3版、清空搜索、收起项目与素材。
- 实例：PID24844 / 18181 / profile production，Agent0.3.93 release/0173691，`C:\Users\mrma6\AppData\Local\HiMindAgent\versions\0.3.93\himind-agent.exe`，保持运行。不commit/push/publish，不重启、不另起Agent、不整体回滚dirty。
- 未验：不提交付费生成；有效确认单后图片实际请求、pending真实保存失败恢复及候选采用/拒绝未在本轮生产触发；不写入样本造通过。无CDP，内部DOM几何未验证；本次无布局变更。用户排除专项不执行。
- 回退：r456-image-scope397/before与rollback.json，局部恢复源码/manifest后重建对应资源；不改其他未提交文件。下一轮只读独立复核原件，再继续正常桌面脚本/角色/交付及剩余流程。

## R461–R471 · UI63事实适用范围与UI64/65角色库

生产创作台 **0.96.399** 已本地启用，最终包SHA256 `43aa6e173677a5aeb2a9ce7b43097b9931f9f9e5f6baebd06482649242d4cb85`。累计65项发现；同一任务active、A17开放。36编号/35范围内仍14已验、21部分，另1项移出非通过；本次局部通过不提高完整生成、版本链和保存恢复覆盖计数。

- UI63：原创90秒稿脚本0待处理却被侧栏报缺事实/来源。398让阶段进度和侧栏复用既有factCoverage.applicable；原创无事实要求时不误报，需要事实依据的内容保留提醒。398真实pytest e2e4/4（5.82s）：90秒稿叙事5/6且无两误报、脚本搜索空态恢复、交付文案一致、R144代码动画空稿保留缺事实/来源。398原件r464-fact398-e2e；独立原件复核r466，15/15。399未再次修改该逻辑。
- UI64：角色库参考素材原用内部全路径作按钮，溢出内容区；筛选仅含image而漏掉已有character_ref/location_ref。399按现有稿中的角色/场景名称显示，文件名兜底，完整路径保留tooltip；最大240px且不超父宽度，文本省略；纳入schema已有参考图类型，原id/path与调用契约不变，选择有pressed反馈。未新增媒体模型或第二Timeline。
- UI65：角色卡片approved等改为中文；筛选无结果与角色库为空分别提示，筛选无结果可清空恢复。真实验收覆盖的是已有3角色的筛选空态；库实际为空未删除数据来造样本。
- 门禁：398 typecheck/368UI/Vite build/Agent check:ui通过，Gateway首次240s超时未判成功，延长transport后54.58s取得Go tests cached/build回执；399 typecheck/370UI/Vite build/Agent check:ui、Gateway Go tests120.177s/build通过。两版validate/package/包validate/candidate.save/extension.test均passed。Vite既有500kB大块warning保留。Rust与宿主未改，未重建或替换Agent。
- 399真实e2e4/4（13.80s）：90秒稿→角色库，9张参考图含3角色/6场景、卡片中文；选择参考图→切周岚清空→回林澈；搜索无匹配→点击清空→3角色恢复；声纹/标准/服装三模式与创建空输入的生成动作禁用。未调用生成/导入/QA/采纳/同步/保存。连接原生产窗口3673844“自媒体创作台”，pytest/pywinauto，全程未使用computer-use。
- 驱动记录：399首轮2/4，RECT不可迭代与焦点键盘切换未生效，原junit/日志保留为driver-failure；确认按钮无Invoke而有Toggle后改用真实UIA Pattern并复验全通过。哈希脚本机械版本替换曾误指不存在的r464-fact399基线，纠正为原398基线后通过，不记产品失败。
- 几何与截图：9参考按钮UIA原生矩形右边界均在内容区命令右边界以内；这是原生坐标，不是DOM几何。生产无CDP，内部DOM几何未验证。截图中参考素材与角色卡片可见；外部ToDesk悬浮窗覆盖右下部分区域，未干预该工具，不外推被遮挡区域视觉结论。用户排除窄屏/读屏/200%等专项不执行。
- 同源与保全：399最终包/启用目录/源码142资源一致，checksums另验证；45既有保护文件、R194的17根文件、90秒稿19根文件未变；角色库完整33文件（含索引、历史、生成记录与媒体）未变。范围明确，不外推全工作区。已恢复himind-extensions/R29五城夜间活跃度代码动画·契约版第3版，清空搜索、侧栏收起。
- 实例：18181 / production / PID24844，Agent0.3.93 release/0173691，`C:\Users\mrma6\AppData\Local\HiMindAgent\versions\0.3.93\himind-agent.exe`保持运行。宿主主窗3543392。399最终包位于本机plugin-drafts/com.himind.media-workbench/0.96.399；r469初始候选与最终包分开记录。
- 回退与剩余：局部备份r462-fact-scope398/before、r468-character-picker399/before与各自rollback.json；不整体回滚dirty，不commit/push/publish。实际生成/费用、角色方案执行与采纳、真实任务失败恢复、完整项目/稿/Timeline版本链、AI应用撤销保存重开、dirty多成片/目录记忆和媒体库真实故障恢复仍开放。下一轮先独立复核399原件，再沿版本链正常桌面路径推进。

## R473–R474 · 90秒项目版本链只读e2e

- 399真实生产从已有关联稿返回项目，项目名为“午夜记忆重播·90秒成熟度验收”。顶部“已应用第346版”与“打开创作稿·第358版”分开；需求页说明最新358尚未应用。打开当前稿358后未自动同步项目，再进剪辑看到“整条时间线·第2版”。项目根文件本身第7版，不混同稿件和时间线版本。
- 界面可见时长不一致提醒：项目/制作规格/脚本/分镜90秒，Timeline61.07秒；不自动改写既有素材或时间线。该历史差异不作为本次新UI问题，也不当作全流程通过。
- R474独立原件8/8，项目与稿共24根文件重hash未变；只读入口/版本展示/时间线载入通过，完整保存/应用/撤销/回退仍partial。初次等待“第2版”文本不完整导致驱动超时，改为真实“整条时间线·第2版”后通过；收侧栏使用UIA ExpandCollapse，保留键盘和Invoke失败日志。
- 已恢复himind-extensions/R29契约项目第3版、搜索清空/侧栏收起。原件r473-version-chain-e2e，独立review在r474-version-review。生产保持399/18181/production/PID24844；未使用computer-use、未业务写入，未启动/停止Agent。


## R479–R483 · 整个剪辑工作区全屏

- 生产已启用0.96.401：工具栏“全屏剪辑”，Esc/退出按钮返回；保留素材/监视器/时间轴/属性、选择/播放头/未提交输入。菜单与序列设置可用，画面全屏单独进入/返回；空态不再保留隐藏侧栏280px。
- typecheck/370UI/build/check:ui、生产Gateway Go tests103.530s/build、validate/package/包validate/candidate/test全过。最终SHA c94a3c01b570d85000fa4aec7c6281f3135ad41a024853eafbd4a3cf8b76ffc9；142资源三方同源。
- 普通刷新后空态DOM仍280px，未判通过；Ctrl+F5后归零，再完整6/6真实e2e（31.81s）。真实DOM全屏0,0/1536×960，菜单/modal/画面按钮为原生UIA矩形。系统拒绝/不支持及读取故障负分支未生产强制造错。
- 用户授权保存当前R27；实际最新为第30版17项，已保存并记录，验收后恢复R27第30版/播放头139/原片段2与面板。授权保存后54保护文件未变；不冒称只保存旧26版13项。
- 保持PID24844/18181/production/Agent0.3.93运行，无重启/18082/commit/push/publish。A17/A18开放，矩阵14/21/1不变；剪映成熟度已正式纳入同一任务，下一步P0a编辑命令可信。详见 `media-studio-editor-fullscreen-2026-11-14.md`。


## R485–R488 · 402播放头分割一致性

按钮、B和右键已统一应用层分割计划；片段局部中点B拦截已移除。播放头第23帧真实三入口均将80帧分成23/57帧，一次Undo恢复；片头/片尾/外部禁用，文本/弹窗不误剪，402全屏入口回归。pytest/pywinauto真实6/6（31.81s），没有保存测试修改，恢复R27第30版/139帧/片段2/原面板；54保护文件未变。

375UI/typecheck/build/check:ui、生产Gateway Go tests100.489s/build与候选门禁全过；最终402 SHA5539cd6511d5a1193c233992974744ae440482777c88245c08bb50a0f1d97d6c，142资源同源，Agent24844/18181/production持续运行。不commit/push/publish/重启宿主。分割路由子项通过不关闭CG01/CG03：变速源范围/效果连续性、多轨波纹与其余P0仍开放。详见 `media-studio-split-command-2026-11-15.md`，原件r487/r488。

## R491–R505 · 406播放头与普通文本基础

UI66统一标尺/轨道184px与32px基准，真实六组DOM接缝差≤0.5px。UI67新增“文本”→添加普通标题→内容/字号/颜色/字重/位置/时间→监视器→成片；复用唯一Timeline的role=text，与台词分开。修复文本侧栏占位和跨字段错误提示清除。

406类型/378UI/build/check:ui、Gateway Go构建及候选全门禁通过；真实e2e5/5（33.08s），字幕3条保留、空/错误/结束边界/删除UndoRedo覆盖；实际MP4在0.1/0.8/1.6秒像素0/213/0。142资源三方同源、54保护文件未变，测试未保存，R27r42原基线恢复。独立只读24/24。最终包SHA `ba1bb0f5786e014775b5636f6788f3dc039cc741f90348eeca5ef3e95b4ed40b`；生产PID24844/18181/production保持运行。

文本保存重开/预览导出像素等价、字幕实时合成/识别/批量样式、花字动画模板仍未完成；CG07与A17/A18保持开放，36场景14/21/1不变；R490源映射、锁轨和效果边界待办保留。详情 `media-studio-text-and-playhead-2026-11-15.md`，原件r491–r505；不commit/push/publish或重启Agent。


R514–R521补证：410普通文本画面点选/拖动/吸附/取消/单次Undo及紧凑图标已生产5/5，独立22/22；142资源54业务文件保全。原生全屏Esc遵从系统退出，取消不留下修改。文本保存重开/像素等价和其他CG范围仍开放。见`media-studio-text-direct-manipulation-2026-11-15.md`。


R522–R527新增UI68：仅聚焦1×再Tab会把29帧重算80帧。411已修有效变化才提交，空/越界与Enter/Esc保护；生产4/4含8字段导航，385UI与独立原件复核通过，142资源/54业务保全。其他Inspector各态及A17/A18仍开放。见`media-studio-inspector-number-safety-2026-11-15.md`。


R528–R533新增UI69：ShiftDelete实际留空与波纹按钮不一致。412统一三入口/多选规划与锁定保护；生产累计5/5、391UI、独立25/25，142资源/54业务保全。同轨作用域不升级为跨轨同步完成，A17/A18与14/21/1矩阵保持开放。见`media-studio-delete-command-safety-2026-11-15.md`。


## R607–R650 · 字幕预览与保存历史

428实现字幕按唯一Timeline实时合成、独立预览开关、共享默认排版、空值/取消/Undo及全屏适配；字幕完整10/10、文本9+音频1分次通过、保存52→57→62两次刷新、独立63/63。429修新UI88批量保存日志指向未来版本，同批命令关联实际快照；真实66→68→70保存重开分次验证，最终1/1与独立30/30、143资源同源。原始驱动失败均保留，不记整条单次套件全过。当前PID37440/18181/production/0.96.429持续运行，R27第70版clean8片段，52其他业务文件字节不变，日志仅追加本轮命令。累计88发现，矩阵14已验21部分1移出不变，A17/A18、字幕完整能力与完整版本恢复仍开放。详见2026-11-15字幕预览实施和时间线保存历史一致性两报告。


## R651–R683 · 433字幕导入与菜单边缘恢复

SRT文件/粘贴/项目字幕改为先预览再新增独立字幕轨道，实际时基取整、重叠分轨、整批撤销且保留原轨道。431输入框104px；432修连续删除后空轨clips变null导致崩溃；433修右键菜单下/右沿裁切，5项命令均可见并真实点击清理。

生产433单次完整1套9项（96.78s）通过，保存105→109→113、刷新多行字幕合成、最终8片段clean且原内容严格恢复；52其他业务文件与历史日志前缀不变。独立只读32/32、143资源同源；434UI/typecheck/build/host check:ui、Gateway Go106.269s与候选全门禁通过。最终SHA9a6869016e84c92525d4c597dd35ff15be45ae60f29784ce394e63c2a32b161a。旧431/432与433初次驱动失败原件保留，未用拼接证据冒称整条通过。

只关闭字幕导入、空轨连续删除和菜单边缘子项；CG07/A17/A18和14已验21部分1移出矩阵不升级。历史88编号外的本批新发现随专项跟踪，统一编号尚未补录。ASR、批量字幕样式、SRT导出、文本缩放旋转、字幕时间字段未改失焦、完整版本恢复等继续开放。生产PID37440/18181/production保持运行，不重启、不commit/push/publish；较早基线后的测试编辑完整保留。详见 `media-studio-subtitle-import-implementation-2026-11-15.md`；原件r680/r681。
