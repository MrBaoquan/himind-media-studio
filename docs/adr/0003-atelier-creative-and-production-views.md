# ADR-0003：Atelier 创意脉络、制作流程与时间线视图

- 状态：Accepted
- 日期：2026-10-27
- 决策级别：架构绑定
- 实现状态：创意脉络、工作流/运行和分镜/时间线只读投影已实现；跨类型验收分阶段推进
- 相关决策：[ADR-0001](0001-multi-mode-production-and-asset-compounding.md)、[ADR-0002](0002-atelier-canvas-and-asset-anchors.md)

## 1. 背景

Atelier 已有无限画布、对象投影、资产锚点、故事板宫格和 Agent 提案。当前画布的中心仍是对象关系图，无法清楚地区分“故事如何发展”“生产步骤如何运行”与“成片如何按时间组织”。同时，创意对象、可执行工作流和生产记录由不同模块管理；若将所有内容塞进同一张可编辑节点图，会产生第二套业务状态和难以审计的执行图。

本决策把画布定义为三个专业视图组成的创作空间。它们共享同一业务数据，但不共享同一套图语义。

## 2. 决策

### D1：三种视图各司其职

Atelier 提供三个可切换视图：

1. **创意脉络**表达内容和叙事关系，回答“作品讲什么、为什么这样讲”。可视化 CreativePackage 的创意方向、Treatment、Story、脚本节拍、角色、场景、镜头、资产锚点、参考分析、候选及审查反馈。
2. **制作流程**表达可执行 Workflow 的步骤依赖和一次运行状态，回答“如何把获批的内容做成交付物”。展示工作流定义、输入输出、Provider/能力、审批、任务、质量门禁和交付阶段。
3. **分镜/时间线**表达 Shot 的先后、时长、Take 选择及声音/剪辑编排，回答“作品如何随时间展开”。复用 Storyboard、9/25 宫格和 Timeline，不另建镜头顺序事实。

三者是同一项目上下文下的不同视图，不要求每类作品都使用自由节点图。线性、模板化或批处理工作流可以继续使用传统表单与流程视图。

分镜/时间线视图按 `Storyboard.shots` 的顺序展示镜头与当前选中 Take；剪辑位置、轨道、帧率、画面规格和总时长只从项目 `Timeline` 读取。通过稳定 Shot/Take 标识关联；无法确认关联的片段保持未关联状态，不按数组位置推断。视图本身不保存第二份镜头顺序或时间数据。生成或更新剪辑时间线必须由用户明确触发现有 `timeline.from-creative` 能力；片段精修进入既有 TimelineEditor。Take 发生变化时显示时间线过期状态，更新沿用原有质量检查和提交边界。

### D2：领域对象是唯一业务事实源

- 创意与叙事：CreativePackage 及其 revision；
- 角色、场景、素材与约束：Characters、Scenes、Assets、AssetAnchor、SourceManifest；
- 镜头与候选：Storyboard Shot、Take、Candidate；
- 时间组织：StoryboardGrid 与 Timeline；
- 可执行流程：版本化 WorkflowPackage；
- 任务运行：宿主持久化 WorkflowRun；
- 生产血缘、审批、QA、成本、交付：ProductionRecord；其 `workflow_run_id`、`lineage.task_ids` 和 `lineage.candidate_ids` 可固定关联宿主运行与相关对象。

画布文档保存节点位置/尺寸/折叠/选择、分组和纯展示关系；其中 `viewport` 仅作为下次打开时的初始视图。会话中的平移、缩放、适应和小地图导航是临时相机状态，不触发画布 dirty 或稿件 revision。节点位置、尺寸、分组和展示关系才属于需显式保存的布局。业务字段编辑继续调用对应领域能力。复制画布或删除其布局不得复制、删除或隐式修改以上业务对象。

### D3：明确关系语义，禁止混用边

创意脉络至少区分：

- `story_order`：脚本节拍或镜头的叙事顺序；
- `depicts`：镜头表现脚本节拍/场景；
- `uses_anchor`：镜头使用角色、地点、道具或风格锚点；
- `derived_from`：候选或生成资产从哪个 Shot、Take、来源或生成任务派生；
- `feedback_on`：审查意见对应的创作对象。

制作流程图中的 `depends_on`、`data_input` 和 `data_output` 只来自 WorkflowPackage 的步骤与数据契约。运行视图中的事件关联只来自 WorkflowRun。业务引用边与执行依赖边使用不同的图层、颜色/线型和筛选；不得用一条泛化 `related` 边同时表示故事顺序和执行依赖。

### D4：工作流图不成为第二套可执行定义

WorkflowPackage 是可安装、可校验、可版本化、可执行的定义；Workflow Manifest 描述 family、模式、质量配置、素材策略及资产晋升规则，并必须通过相同稳定 `workflow_id + version` 绑定到包。编辑器中显示的流程图是包步骤的视图，修改流程应生成新的包版本/候选并经过现有发布和启用治理，不允许画布直接改写运行中的定义。

CreativePackage 仅在 `production.workflow_binding` 保存 `{workflow_id, version, package_digest}` 固定引用。Atelier 从 Agent 工作流仓库只读读取已安装包的步骤、依赖和能力；绑定或解除绑定通过 CreativePackage 修订写入，因此会清除旧审批并要求重新验证/审批。该引用不复制步骤定义、运行状态或 Manifest，也不代表工作流已执行。

若 Manifest 尚未绑定或不匹配，流程视图须显示定义不完整并禁止以该定义启动正式生产；不得以界面里的临时连线代替有效工作流包。

### D5：Production Run 是关联投影，不新增竞争台账

一次生产运行由以下稳定引用组成：

- `workflow_id`、`workflow_version` 与 WorkflowPackage digest；
- `workflow_run_id` 与宿主 WorkflowRun；
- 输入的 `creative_id/revision`、项目/时间线 revision；
- 候选、镜头任务、素材来源及其标识；
- 相关 ProductionRecord ID/revision；
- 运行到的审批、质量门禁和交付状态。

`media.workbench.production.run.project` 接受 Agent 的 `workflow.run.get` 快照，只读输出上述关联视图；它不持久化运行副本。创作稿引用以运行输入中记录的 `creative_id/revision` 为准，ProductionRecord 可用 `workflow_run_id` 回链；任务以 WorkflowRun step ID 为准，候选与 QA/审批只保留各自领域 ID 与 revision。版本不匹配时返回 stale/blocked，不能把当前版本冒充为运行输入。

运行中状态以宿主 WorkflowRun 为准；业务对象状态以各自领域记录为准；生产完成后的成本、血缘、审批、QA 和交付快照以 ProductionRecord 为准。Production Run 仅为这些记录在 Atelier 中的关联投影与入口，不复制事件日志或步骤状态。若宿主运行时接口暂不可用，应展示不可用状态并保留传统工作流入口，不能偷偷创建不同语义的第二套 Runner。

### D6：创意版本和审查必须绑定

运行启动必须固定创意 revision、工作流版本和相关输入摘要。Agent 修改创意对象通过提案执行；提案的前置条件检查对象 revision，用户确认前不得应用有破坏性的变更。脚本审查、视觉审片和 QA 结论必须绑定其检查过的 revision 或内容 hash；源内容改变后结论转为 stale，须重新审查。Approve 与 Materialize 执行同一套门禁，不能只依赖前端调用顺序。

### D7：能力与人工确认边界

- Agent 可提出方向、故事节拍、分镜、工作流选择和局部修订；其提案包含差异、前置条件、来源、成本和风险。
- 画布提案固定创建时的画布快照与 CreativePackage revision；旧快照不得执行。审阅展示应区分系统识别的风险与 Agent 声明的上下文/风险说明，并显示费用金额的币种和估算依据；未声明时明确标为未申报。
- 无需费用、无覆盖的只读分析可按产品授权执行；付费生成、覆盖采用结果、批准交付、资产晋升和外部发布必须单独经过用户确认。
- 生成结果先成为 Take/Candidate；只有被采用并通过来源、质量和连续性门禁后才能进入时间线或沉淀为可复用资产。
- Provider 替换只能改变执行适配器与运行记录，不能改变创意包、镜头、时间线和交付契约。

## 3. 不变量

1. 删除或重排画布节点不会静默改变剧本、Shot 顺序、WorkflowPackage 或 Timeline。
2. 故事顺序、画面引用、资产派生和工作流依赖可被分别读取与校验。
3. 所有运行可回到固定的工作流版本与创意输入 revision。
4. 运行态由 WorkflowRun 提供；ProductionRecord 是生产血缘及交付快照；二者不能相互替代。
5. 所有持久化生产遵守 ADR-0001 的 ProductionRecord 与 lineage 不变量。
6. 审批与审查结论不得应用到它们未检查的创意或资产版本。
7. 外部 Provider 不可用时，既有本地/确定性流程仍可访问。

## 4. 非目标

- 不把 Atelier 改成专业 NLE 或所有用户的唯一入口；
- 不在本决策内实现多人实时协作、云端项目或社区发布；
- 不允许在制作流程画布上直接执行任意代码；
- 不因增加画布视图而新增并行的 CreativePackage、Shot、WorkflowRun 或 ProductionRecord 数据源；
- 不假设某一内容类型必须经过固定的线性创作步骤。

## 5. 实施顺序

1. 创意脉络视图：以现有 CreativePackage/Scene/Shot/Anchor 投影故事顺序和覆盖关系，提升关键帧与上下文可读性；
2. Workflow Manifest 与可执行包关联校验；
3. 读取宿主 WorkflowPackage 并将其 ID/版本/digest 固定引用到 CreativePackage；后续读取 WorkflowRun，建立只读运行投影与任务入口；
4. 分镜/时间线视图：读取 Storyboard、Take 和 Timeline；缺时间线或读取失败时保留分镜顺序与恢复入口，片段编辑交还既有 TimelineEditor；
5. 统一审批/审查 revision 门禁与 ProductionRecord 血缘；
6. 在同一输入下覆盖 MV、剧情短片、科普/数据、素材剪辑和参考风格迁移工作流，验证视图与执行定义的可复用性。

每阶段均保留六阶段主流程、既有时间线和插件 Provider 入口。
