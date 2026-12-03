# 画布创作对齐 BeefTV 的能力成熟度

> 状态：基线评估、架构路线与 2026-11-06 生产复审  
> 日期：2026-11-05（基线）/ 2026-11-06（生产复审）  
> 对标：BeefTV `v2.1.5` / commit `18a672fb09c62bd21c325370eb3e1255669f1004`  
> 评估对象：HiMind 自媒体创作台画布、HiMind Agent 通用能力底座、可选扩展边界

## 1. 结论先行

2026-11-05 基线评估时，HiMind 与 BeefTV 都处于 **L3**：

- BeefTV 是 **宽覆盖 L3**：节点生产、媒体加工、工作流封装和大画布工程化覆盖面更完整。
- HiMind 是 **窄覆盖 L3 + 更强治理**：画布基础交互、来源/许可/血缘、Agent 提案安全更强，但生产节点与就地加工不足。

完成 Canvas V2 生产执行闭环 A1-A7 后，本次复审更新为：

- **综合成熟度 4.0/5，核心门槛最低 4.0/5（L4）**；
- 提升来自执行、任务恢复、Artifact 回投、多节点 DAG、固定版本实例和应用层贡献注册，而不是节点数量；
- C3 仍为 3.4，专业节点库与重媒体工具明显窄于 BeefTV，因此不宣称功能逐项对齐。

真正的差距不是 HiMind Agent 不够强，而是：

1. 创作台需要继续扩大真实可复用的生产节点，而不是复制 BeefTV 目录；
2. Agent 与应用之间的执行/治理边界必须保持；
3. 扩展治理必须比 BeefTV 更窄，而不是复制其宽挂点模型。

推荐目标不是复制 BeefTV 的 22 种节点，而是：

> 用 **Agent 通用执行与治理** 支撑 **应用层可生产画布**，只把真正独立复用的能力放入 Extension。

## 2. 不可动摇的边界

| 内容 | 归属 | 说明 |
|---|---|---|
| Capability Gateway、Run、Approval、Artifact、RuntimeEvent、Workflow、Skill、MCP、Capability Broker | **Agent Core** | 领域中立的通用 AI 执行与治理底座 |
| 单次模型/媒体 Provider 调用，如 `media.image.generate` | **Agent Core / Provider Plane** | 只表示一次 Provider 调用，不代表镜头、分镜或时间线 |
| 画布文档、节点、端口、连线、视口、投影、工具栏、检查器 | **Application** | 创作台领域与交互 |
| 故事、场景、镜头、分镜、时间线、来源、许可、连续性、质量控制 | **Application** | 媒体创作业务语义 |
| 可独立安装/停用/替换的 Provider、Renderer、Skill、Workflow、Asset Pack | **Extension** | 必须有独立生命周期和真实复用价值 |
| 单个节点、按钮、提示词、布局算法 | **Application 内置** | 不得拆扩展 |

判断标准：

```text
领域无关的执行/治理/编排 → Agent Core
画布与媒体创作语义/交互   → Application
独立可替换的外部能力       → Extension
```

Agent Core 不得导入 `media.workbench.*` 的业务 schema，也不得出现 canvas/shot/storyboard/timeline 等领域类型。

### 当前边界审计（2026-11-05 / 2026-11-06 复审）

- contracts/agent-core 未发现 canvas/storyboard/timeline/shot 等领域契约或 media.workbench.*。
- media.* Provider 只是单次模型/媒体调用平面，不是镜头、分镜或时间线语义。
- media.workbench.* 在 Agent 源码中仅出现在测试夹具/测试调用，生产 Core 尚未内嵌创作台业务。
- 2026-11-06 复审：Agent Core 边界检查通过；画布贡献由 Media Workbench 应用层 Registry 读取并校验，执行仍经 Capability Broker。
- 仍不把 `media.source.*`、画布节点或工作流实例契约写入 Agent Core。

## 3. 成熟度模型

### 3.1 等级定义

| 等级 | 名称 | 判据 |
|---|---|---|
| L0 | 缺失 | 没有实现或只有概念 |
| L1 | 原型 | 有代码/文档原型，不能完成真实任务 |
| L2 | 结构可用 | 有 schema、接口或 UI 路径，可在受控样例完成一步 |
| L3 | 单链可用 | 至少一条真实用户路径端到端成功，错误可见，有基础持久化 |
| L4 | 生产可靠 | 错误、恢复、版本冲突、审批、成本、回归和性能有证据 |
| L5 | Agent-native / 生态化 | Agent 可组合，工作流可封装复用，治理与边界可审计且不污染 Core |

等级累积：L4 必须已满足 L3；文档或广告不能替代运行证据。

### 3.2 九个维度

| ID | 维度 | 主要归属 |
|---|---|---|
| C1 | 画布交互与导航 | Application |
| C2 | 节点、端口与关系模型 | Application |
| C3 | 画布内内容与媒体加工 | Application 编排 + Capability |
| C4 | 生成与任务生命周期 | Application + Agent Run/Artifact |
| C5 | Agent 协作与安全写操作 | Agent 通用机制 + Application 领域语义 |
| C6 | 工作流封装与复用 | Agent Workflow + Application Recipe |
| C7 | 持久化、版本、恢复与性能 | Application + Agent 通用恢复事实 |
| C8 | 扩展治理与底座边界 | Agent 策略 + Application 注册 |
| C9 | 可追溯与创作治理 | Application 领域 + Agent Artifact/审批 |

### 3.3 综合判定

不计算平均总分。`C2 / C4 / C5 / C7` 是核心门槛：

```text
整体画布等级 = min(C2, C4, C5, C7)
```

其余维度用于优势与短板画像。未真实运行的能力最高评 L2；源码/文档评估必须标注置信度。

## 4. 双基线评估

| ID | 维度 | HiMind | BeefTV | 差距判断 |
|---|---|---:|---:|---|
| C1 | 画布交互与导航 | L3，中等覆盖 | L3，很宽 | HiMind 基础可用，工具连续性和自动布局仍有覆盖差 |
| C2 | 节点、端口与关系模型 | L3，窄覆盖 | L3，很宽 | HiMind 是业务投影图；BeefTV 是可编辑生产图 |
| C3 | 画布内内容与媒体加工 | L2 | L3，很宽 | 最大功能差距 |
| C4 | 生成与任务生命周期 | L3，中等覆盖 | L3，很宽 | HiMind 有入口和安全状态，缺节点级完整运行绑定 |
| C5 | Agent 协作与安全写操作 | L3，窄而安全 | L3，宽而直接 | HiMind 提案安全强，操作面窄 |
| C6 | 工作流封装与复用 | L2 | L3，很宽 | HiMind 能看/绑定，不能从画布封装 |
| C7 | 持久化、版本、恢复与性能 | L3，中等覆盖 | L4 候选，很宽 | HiMind 缺画布级版本树、恢复和性能基线 |
| C8 | 扩展治理与底座边界 | L2 | L3，很宽 | BeefTV 扩展面成熟但过宽；HiMind 需要更严格门禁 |
| C9 | 可追溯与创作治理 | L3，较宽 | L2，较窄 | HiMind 明显领先 |

### 4.1 核心门槛

```text
HiMind: C2=L3, C4=L3, C5=L3, C7=L3 → L3
BeefTV: C2=L3, C4=L3, C5=L3, C7=L4 → L3
```

### 4.2 置信度

- HiMind：C1/C2/C9 置信度高；C4/C5 中高；C6/C7/C8 中。
- BeefTV：C2/C6 置信度高；C1/C3/C4/C7/C8 中高；C5 中；C9 中。
- BeefTV 未启动桌面端实测，C7 的 L4 只是源码/文档候选证据。

### 4.3 2026-11-06 生产复审

| ID | 维度 | 基线 | 复审 | 依据 |
|---|---|---:|---:|---|
| C1 | 画布交互与导航 | 3.0 | 4.0 | 拖拽、连线、框选、缩放、小地图、自动布局、右键命令 |
| C2 | 节点、端口与关系模型 | 3.0 | 4.1 | 六类 V2 节点、类型校验、DAG、版本化实例、命名空间贡献 |
| C3 | 画布内内容与媒体加工 | 2.0 | 3.4 | 生成/处理/素材搜索已入图，但节点广度仍窄 |
| C4 | 生成与任务生命周期 | 3.0 | 4.1 | 任务状态、进度、失败/取消、重试、真实 Artifact 回投 |
| C5 | Agent 协作与安全写操作 | 3.0 | 4.2 | Action Plan、审批、幂等、revision 冲突、失败关闭、撤销 |
| C6 | 工作流封装与复用 | 2.0 | 4.0 | 子图编译、Candidate、固定版本、diff 升级、run_id 回写 |
| C7 | 持久化、版本、恢复与性能 | 3.0 | 4.0 | 版本守卫、恢复、实例固定、240 节点性能包络 |
| C8 | 扩展治理与底座边界 | 2.0 | 4.6 | 应用层 Registry、失败关闭、零新增生态节点包 |
| C9 | 可追溯与创作治理 | 3.0 | 4.6 | 来源、许可、质量、Artifact 血缘与审批 |

```text
综合 = 36.0 / 9 = 4.0
核心门槛 = min(C2, C4, C5, C7) = 4.0
```

本轮证据：

- `.himind/long-tasks/20261106-canvas-execution-plane/evidence/r2-summary.json`
- `.himind/long-tasks/20261106-canvas-execution-plane/evidence/r4-summary.json`
- `.himind/long-tasks/20261106-canvas-execution-plane/evidence/r5-summary.json`
- `.himind/long-tasks/20261106-canvas-execution-plane/evidence/r6-summary.json`
- `.himind/long-tasks/20261106-canvas-execution-plane/evidence/r7-summary.json`
- `.himind/long-tasks/20261106-canvas-execution-plane/evidence/r8-beef-parity-review.md`
- `.himind/long-tasks/20261106-canvas-execution-plane/evidence/r8-canvas-performance.log`

## 5. HiMind 当前强项

1. 故事段落、场景、镜头和资产锚点的结构化投影；
2. 来源、许可范围、完整性、事实主张与产物血缘；
3. Agent 画布提案的 revision/摘要/确认令牌/单次应用/撤销；
4. 通用 Run、Approval、Artifact、RuntimeEvent、Workflow 契约；
5. Provider 凭据和模型路由留在 Agent，不进入创作台；
6. 插件通过声明依赖使用 Agent Capability Broker，不获得完整 Gateway 权限；
7. 时间线已有剪辑、字幕、音频、预览、渲染和 AI 编辑基础。

## 6. BeefTV 强项与不可照搬项

### 可借鉴

- 节点是内容与生产的一等对象；
- 节点端口、类型和连接约束；
- 生成、加工、结果回填在同一条画布路径；
- 画布选择可封装工作流并重新实例化；
- 保存保护、版本记录和大画布工程化；
- 工具注册表而不是散落的工具栏按钮。

### 不照搬

- 22 种节点全量复制；
- 每个节点、工具、右键菜单都成为扩展挂点；
- 把创作台 Agent 语义塞入通用 Agent Core；
- 用 BeefTV 源码可用许可下的代码进入 HiMind 商业产品；
- 用功能数量替代恢复、性能和质量证据。

## 7. 差距矩阵与归属

| ID | 差距 | 优先级 | 归属 | 依赖 |
|---|---|---|---|---|
| G1 | 生产节点图 | P0 | Application | CanvasDocument v2 |
| G2 | 端口、类型和非法连接校验 | P0 | Application | 节点注册表 |
| G3 | 就地媒体加工 | P1 | Application + Capability | Agent Provider/Capability |
| G4 | 节点级 Run/Artifact 绑定 | P0 | Application + Agent Run | LocalRun、Artifact、RuntimeEvent |
| G5 | 更宽的 Agent 画布操作面 | P1 | Application 语义 + Agent 审批 | CanvasActionPlan |
| G6 | 从画布封装工作流 | P1 | Application Recipe + Agent Workflow | workflow_package.v1 |
| G7 | 画布版本/恢复/性能 | P1 | Application | 版本模型、基准环境 |
| G8 | 应用自有 Capability 注册 | P0 | Agent 通用注册 + Application provider | CapabilitySource |
| G9 | 扩展数量与准入治理 | P0 | Agent 策略 + Application 注册 | 扩展清单、消费方清单 |
| G10 | 来源/血缘与 Artifact 统一 | P1 | Application + Agent Artifact | 现有来源/血缘模型 |
| G11 | 自动布局/对齐/工具连续性 | P2 | Application | P1 节点模型稳定 |
| G12 | 批量表/导演台/3D/全景等 | P3 | Application 或 Extension | 真实样本 + 复用门槛 |

## 8. P0-P3 路线

### P0：边界、注册与画布 V2 契约

目标：让应用能力被 Agent 调用，但画布语义仍属于应用。

工作项：

1. 定义 `CapabilitySource = core | app | extension | mcp`；
2. 应用自有 Capability 注册，不要求拆扩展包；
3. 定义 CanvasDocument v2：节点、端口、连线、视图、运行绑定；
4. 定义应用层 CanvasActionPlan，Agent 只执行其中的 Capability；
5. 节点/工具注册表全部内置；
6. 固化扩展门槛和禁止清单。

退出条件：

- Agent Core 不出现 canvas/shot/storyboard/timeline 领域类型；
- 应用能力注册后不新增扩展包；
- 画布能表达业务引用、Artifact、处理、生成、工作流和注释节点；
- Agent 能确认、应用和撤销一个应用定义的 Action Plan；
- 扩展门禁有 ADR 和自动检查。

### P1：单条画布生产闭环

目标：从“看到镜头”推进到“在画布完成一次生成/处理并继续使用结果”。

工作项：

- 五类内置节点与端口校验；
- 生成节点绑定 Agent Provider 调用；
- RuntimeEvent 投影节点状态；
- Artifact 自动回填节点；
- 图片裁切/蒙版与视频截帧/裁切；
- 幂等、费用确认、重启恢复、失败重试。

退出条件：

- 至少一条真实路径完成：镜头引用 → 生成 → Artifact → 加工 → 结果节点 → 连线；
- 重启后恢复原任务，不重复扣费；
- 失败、取消、重试、待确认均有真实 UI 证据；
- 无新画布节点扩展包；
- Agent Core 仍无画布语义。

### P2：工作流、版本和可靠性

目标：让一次成功流程可封装、复用、回滚和审计。

工作项：

- CanvasRecipe 从选择编译为 `workflow_package.v1` Candidate；
- 候选预检、试运行、安装和实例回填；
- `pause_for_feedback` 多轮反馈；
- 画布版本树、草稿、恢复前备份；
- 大画布性能基准与回归门禁；
- 来源/许可/质量/镜头血缘与 Agent Artifact 统一。

退出条件：

- 可从选中节点生成工作流候选并放回画布运行；
- 工作流产出可回填，失败可恢复、可回滚；
- 版本恢复与跨重启有真实证据；
- 性能有环境、数据、阈值和回归证据；
- 缺失权利的产物被阻断交付。

### P3：按真实需求扩展覆盖

候选：自动布局、批量表、对比节点、导演台、多角度、3D/全景、更多媒体处理、外部 Provider/Renderer/Asset Pack。

每项必须同时具备：

1. 真实创作样本；
2. 明确用户路径、空态和错误态；
3. 复用证据或独立分发证据；
4. 三层归属判断；
5. P0-P2 边界已稳定。

## 9. 扩展准入门槛

扩展必须同时满足：

1. 至少 2 个独立消费者；
2. 稳定输入/输出契约；
3. 可独立安装、升级、停用和回滚；
4. 缺失时应用仍可打开和恢复；
5. 有独立信任、授权或分发边界；
6. 有明确 Owner、测试、版本和下线策略。

直接拒绝：

- 单节点、单按钮、单提示词、单布局算法；
- 无独立消费方的“未来可能复用”；
- 需要 Agent Core 内部实现的扩展；
- 无替换性的重复 Provider；
- 绕过 Capability Gateway 的扩展；
- 会污染 Agent Core 领域边界的扩展。

首期只保留四类扩展：

- Provider Adapter；
- Renderer；
- Skill；
- Workflow / Asset Pack。

不新增“画布节点扩展类型”或节点市场。现有应用自有 Capability Provider 可以在 `contributes.canvas` 声明贡献，由 Media Workbench Registry 做命名空间、Capability、Renderer 和冲突校验；它不进入 Agent 扩展白名单，也不能绕过 Capability Broker。

### 现有扩展组合审计

当前 extensions.json 有 17 个可安装条目：5 个 plugin、7 个 skill、5 个 workflow。按逻辑归属暂分为：

- 应用主体：1 个（com.himind.media-workbench）；
- 应用自有能力提供方：4 个（audio-production、audio-intelligence、media-visual、media-source）；
- 应用内容包：9 个 Skill/Workflow；
- 真正生态扩展候选：3 个（capability-author Skill、author-remotion-capability Workflow、media-qa Workflow），仍需消费者和独立生命周期证据。

因此不得把 17 个安装物都宣传成扩展生态。P0 需为 extensions.json 增加 ownership、consumer_ids、reuse_scope、lifecycle、disable_safe、owner 等机械可审计字段。

消费者矩阵进一步确认：4 个能力提供方均有应用内至少两个消费者，仍按应用能力提供方管理；3 个生态扩展候选均缺少独立消费者证据。因此 P0 的新增生态扩展数应为 0，先补齐消费者和生命周期元数据。

## 10. Agent 边界适应度函数

建议进入后续 CI/评审：

1. Agent Core 不出现 canvas/shot/storyboard/timeline 领域类型；
2. 应用能力必须带 `source=app:<app-id>`；
3. 扩展不能注册 `media.*` 等 Agent 保留能力 ID；
4. 画布节点/工具只能由应用内置清单产生；
5. 扩展卸载后画布仍能打开和恢复；
6. 每个新增扩展必须有消费者清单和 Owner；
7. 新扩展不能增加 Core 的领域依赖。

## 11. 本次评估边界

- 2026-11-05 的初始报告只做评估；2026-11-06 复审引用了 A1-A7 的真实实现、packaged e2e 与性能证据。
- HiMind 评级基于源码、契约、测试和既有真实验收记录。
- BeefTV 评级基于 `v2.1.5` 源码、文档和测试，未启动其桌面端，因此不宣称其生产表现已独立验收。
- 已有 240 节点毫秒级性能包络；尚未覆盖 1000+ 节点、低端机、多人并发和跨机器基准。
- 已完成 packaged Agent 的画布贡献真实 e2e；BeefTV 仍未做桌面端独立实测。
- 不构成许可证法律意见；BeefTV 商业复用需单独确认授权。

## 12. 事实来源

### HiMind

- `plugins/com.himind.media-workbench/media-workbench/schemas/atelier-canvas.schema.json`
- `plugins/com.himind.media-workbench/media-workbench/schemas/agent-canvas-proposal.schema.json`
- `plugins/com.himind.media-workbench/media-workbench/atelier_canvas.go`
- `plugins/com.himind.media-workbench/media-workbench/atelier_proposals.go`
- `plugins/com.himind.media-workbench/media-workbench/atelier_proposals_test.go`
- `ui/src/features/atelier-canvas.tsx`
- `HiMind-Agent/contracts/agent-core/v1/local-run.schema.json`
- `HiMind-Agent/contracts/agent-core/v1/runtime-event.schema.json`
- `HiMind-Agent/contracts/agent-core/v1/workflow-package.schema.json`
- `HiMind-Agent/docs/adr/0012-media-provider-plane.md`
- `HiMind-Agent/docs/adr/0016-ai-capability-execution-contract.md`
- `HiMind-Agent/docs/adr/0024-plugin-capability-dependencies.md`
- `himind-short-video/.himind/long-tasks/20261026-atelier-canvas-asset-first/progress.md`
- `.himind/long-tasks/20261106-canvas-execution-plane/evidence/r7-summary.json`
- `.himind/long-tasks/20261106-canvas-execution-plane/evidence/r8-beef-parity-review.md`
- `.himind/long-tasks/20261106-canvas-execution-plane/evidence/r8-canvas-performance.log`

### BeefTV

- `web/src/types/canvas.ts`
- `web/src/lib/canvas/node-registry/`
- `web/src/lib/canvas/tool-registry/`
- `web/src/pages/canvas/use-canvas-node-operations.ts`
- `web/src/lib/canvas/reusable-workflow.ts`
- `docs/content/docs/overview/features.mdx`
- `docs/content/docs/plugins/plugin-system.mdx`
- `docs/content/docs/backend/storyboard-operations.mdx`
- `LICENSE`

### 本任务证据

- `.himind/long-tasks/20261105-canvas-beef-parity-maturity/evidence/r1-maturity-model-draft.md`
- `.himind/long-tasks/20261105-canvas-beef-parity-maturity/evidence/r2-himind-baseline.md`
- `.himind/long-tasks/20261105-canvas-beef-parity-maturity/evidence/r3-beeftv-baseline.md`
- `.himind/long-tasks/20261105-canvas-beef-parity-maturity/evidence/r4-gap-allocation.md`
- `.himind/long-tasks/20261105-canvas-beef-parity-maturity/evidence/r5-roadmap.md`

## 13. 可承载的短视频类型

生产可用：

- 口播、资讯、知识解释；
- 数据故事、路线动画、产品宣传；
- 音乐短片、歌词视频与节拍剪辑；
- AI 短剧、系列化内容与多镜头生产；
- 品牌/风格资产复用与模板化交付。

仍不宜宣称：

- BeefTV 级专业特效台、3D/全景导演台和超大工程协作；
- 无治理约束的任意节点插件市场；
- 未经真实样本验证的高成本批量生成。





