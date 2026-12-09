# 自媒体创作台常驻创作副驾：架构与实施基线

日期：2026-12-09
状态：B1–B5 已实施并通过生产候选验收（限制见任务记录）
适用范围：`himind-short-video/ui`、`plugins/com.himind.media-workbench` 与现有 HiMind Agent `HiMindConversation` 通道

## 1. 结论

创作副驾应是**创作稿级常驻会话**，不是一个“改写创作目标”的模态框。一个创作稿对应一条连续受管会话；需求、创意、分镜、剪辑、审片、导出只是同一会话的不同工作阶段。阶段、项目、时间线和当前选区构成**逐轮冻结的上下文快照**，不是新会话的边界。

模型不直接写工程、不直接确认付费、不直接执行任意能力。模型只返回普通说明、澄清问题或结构化 Proposal。插件负责版本与 Schema 校验、生成领域计划、请求用户确认，再调用现有插件能力或 Agent 后台任务执行，并保留审阅、失败恢复和撤销入口。

本设计不新增第二套项目、素材、镜头、时间线、任务或会话内核：

- `HiMindConversation`：受管会话、模型路由、持久队列、事件恢复、提问与停止；
- 创作稿能力：`creative.ai-draft.plan/apply/undo` 与 `conversation.proposal.stage`；
- 画布能力：`canvas.action-plan.apply/execute/recover/retry/cancel/undo`；
- 镜头/渲染任务：`shot.video-job`、`render.start/status/cancel`；
- 时间线：现有 Timeline 命令、历史、保存与导出能力。

## 2. 当前代码审查

### 2.1 现有对话

`ui/src/features/creative-conversation.tsx` 当前是 `<dialog>` 模态框，存在以下限制：

1. 由 `CreativeWorkspace` 独占，只在创作稿内部打开；进入剪辑、审片、导出后没有同一副驾入口。
2. React 组件以 `workspace + detail.id` 作为 key，关闭或切换创作稿后消息只存在于内存，刷新即丢失。
3. `sdk.create({workspace})` 没有传入 `conversationId`，也未实现 `restore/reconcile/resume/questions`，因此没有创作稿级会话恢复。
4. 消息模型仅覆盖普通请求、回复和单个目标提案；没有 Action Plan、Job、失败恢复、撤销或卡片生命周期。
5. `conversation.context` 的 target 仅支持 `creative-goal`，上下文仅包含标题、目标、受众、平台和时长，不能表达阶段、项目、时间线或选区。
6. Proposal 只表示“改写创作目标”，再由 `conversation.proposal.stage` 生成 AI 草稿 plan；这条版本校验、预览、应用、撤销链路可复用，但还没有泛化为多阶段计划。
7. `creative-conversation.css` 是右侧模态布局；没有停靠、抽屉、底部面板或画布避让规则。

### 2.2 可复用能力

- `HiMindConversation` v3 已提供持久会话、队列、恢复、结果游标和业务追问；宿主负责模型、事件与提案结构校验。
- `media.workbench.conversation.context` 与 `conversation.proposal.stage` 已证明“逐轮冻结目标、版本不匹配拒绝、用户确认后才应用”的基本模式。
- `media.workbench.creative.ai-draft.*` 已有 plan → preview → apply → undo 和 revision 冲突检查。
- 画布 Action Plan 已有拓扑变更、Invocation、费用/审批、幂等 effect key、输出回投、恢复、重试、取消和撤销。
- 时间线已有命令计划、历史、保存基线和渲染/导出任务；镜头与最终渲染已有持久 Job 查询和取消入口。

### 2.3 架构缺口

1. 缺少 App 级副驾容器和跨阶段入口。
2. 缺少复合上下文 target 与权威版本投影。
3. 缺少结构化消息/卡片协议和持久化计划 ID。
4. 缺少“上下文已变化但仍固定旧目标”的交互状态。
5. 缺少统一的 Job 卡对现有异步任务状态的投影。
6. 缺少真实界面的停靠/抽屉/底部面板响应式验收。

## 3. 目标架构

### 3.1 分层

```text
┌────────────────────────────────────────────────────────────┐
│ 创作台 App Shell                                           │
│ 阶段 / 创作稿 / 项目 / 选区 / 副驾布局状态                 │
└──────────────────────┬─────────────────────────────────────┘
                       │
┌──────────────────────▼─────────────────────────────────────┐
│ Creative Copilot UI                                        │
│ 连续消息、上下文条、Proposal/Plan/Job 卡、审阅与恢复       │
└──────────────────────┬─────────────────────────────────────┘
                       │
┌──────────────────────▼─────────────────────────────────────┐
│ Plugin Conversation Adapter                                │
│ target 复合版本、上下文投影、Schema 解析、计划落盘、确认    │
└──────────────────────┬─────────────────────────────────────┘
                       │
┌──────────────────────▼─────────────────────────────────────┐
│ 领域能力                                                   │
│ AI 草稿 / Canvas Action Plan / Shot Job / Render / Timeline│
└──────────────────────┬─────────────────────────────────────┘
                       │
┌──────────────────────▼─────────────────────────────────────┐
│ HiMind Agent                                               │
│ 受管会话、模型路由、持久队列、事件恢复、停止、业务追问     │
└────────────────────────────────────────────────────────────┘
```

### 3.2 责任边界

- **UI**：呈现状态、收集用户意图、展示版本与选区、执行显式确认；不推断提案合法性。
- **Conversation Adapter**：把 UI target 投影为不超过 8 KiB 的上下文；校验 Schema、版本、选区、费用和确认令牌；创建领域 plan。
- **领域能力**：事实上的写入、任务提交、输出回投和撤销；必须有幂等键、revision 基线和失败关闭。
- **Agent**：唯一受管会话、模型路由、持久队列、事件游标、停止与恢复。

## 4. 会话与上下文模型

### 4.1 会话归属

```ts
type CopilotSessionKey = {
  workspace: string;
  creativeId: string;
};

type CopilotSession = {
  conversationId: string;
  key: CopilotSessionKey;
  createdAt: string;
  lastActiveAt: string;
};
```

规则：

1. `workspace + creativeId` 对应一个稳定 `conversationId`；切换阶段不创建新会话。
2. 切换创作稿必须切换到该创作稿自己的会话；不得把 A 稿消息或请求 ID 注入 B 稿。
3. `conversationId` 先由插件本地持久化，后续可迁移到插件数据目录；HOST 的 `restore` 是消息与请求状态的最终来源。
4. 本地只保存会话映射、布局偏好和固定目标，不复制完整对话作为第二事实源。

### 4.2 逐轮冻结 target

`HiMindConversation` 的 target 仍保持 `{kind, id, version}` 三字段。复合上下文通过 `kind`、创作稿 `id` 和稳定版本串表达，不能依赖宿主透传任意字段。

建议 target：

```ts
type CopilotTarget = {
  kind: 'media-workbench.copilot';
  id: string;          // creativeId~base64url(selector)
  version: string;     // r<creative>:p<project>:t<timeline>:s<context-digest>
};
```

`id` 前缀是创作稿 ID；后缀是 v1 选择器，只包含阶段、项目 ID、选区类型/ID/局部 revision 和必要范围。`version` 是可比较的上下文身份，不是业务 revision 的替代品；它由创作稿、项目、时间线 revision 与冻结选区共同计算。Context resolver 必须：

- 重新读取创作稿、项目、时间线及选区；
- 拒绝创作稿 revision 不匹配；
- 明确返回阶段、标题、revision、项目/时间线摘要和当前选区；
- 对缺失项目、空时间线、已删除镜头/素材等返回可读空态或显式错误；
- 保留旧 `creative-goal` target 兼容。

### 4.3 上下文快照

```ts
type CopilotStage = 'brief' | 'plan' | 'board' | 'cut' | 'review' | 'deliver';

type CopilotSelection =
  | {kind: 'none'}
  | {kind: 'shot'; id: string; label: string; revision?: number}
  | {kind: 'scene'; id: string; label: string}
  | {kind: 'asset'; id: string; label: string; revision?: string}
  | {kind: 'artifact'; id: string; label: string; revision?: string}
  | {kind: 'timeline_clip'; id: string; label: string; revision?: number}
  | {kind: 'timeline_range'; id: string; label: string; start: number; end: number; revision?: number};

type CopilotContext = {
  schema: 'himind.media-workbench.copilot-context.v1';
  creative: {id: string; revision: number; title: string; goal?: string};
  project?: {id: string; revision: number; name: string};
  timeline?: {revision: number; savedHash?: string; hasClips: boolean};
  stage: CopilotStage;
  selection: CopilotSelection;
  capabilities: {proposalSchema: string; available: string[]};
};
```

同一创作稿、同一 revision、同一阶段和同一选区产生同一 target version；任一组成变化都产生新版本。

### 4.4 上下文切换

状态机必须区分：

- `same`：只更新临时展示，不打断当前轮次。
- `changed`：显示“当前上下文已变化”提示，提供“使用新上下文 / 固定旧目标”。
- `pinned`：用户明确固定旧 target；后续发送继续使用旧 target，但界面持续显示“固定目标”及差异。
- `blocked`：旧目标已删除、项目/时间线不可读或 revision 不再可恢复；禁止静默降级，要求用户重新选择。

切换阶段、切换镜头/场景/素材/时间线片段、项目刷新或创作稿 revision 变化都会进入 `changed` 或 `blocked`，不得自动把旧提案应用到新对象。

## 5. 消息与卡片模型

统一消息信封：

```ts
type CopilotMessage =
  | {kind: 'text'; requestId: string; role: 'user' | 'assistant'; text: string; target: CopilotTarget}
  | {kind: 'clarification'; requestId: string; questionId: string; text: string; options?: string[]; answered?: string}
  | {kind: 'proposal'; requestId: string; proposal: CopilotProposalCard}
  | {kind: 'action_plan'; requestId: string; plan: CopilotActionPlanCard}
  | {kind: 'job'; requestId: string; job: CopilotJobCard};
```

### 5.1 Proposal 卡

```ts
type CopilotProposalCard = {
  proposalId: string;
  schema: string;
  target: CopilotTarget;
  title: string;
  summary: string;
  status: 'ready' | 'reviewing' | 'stale' | 'accepted' | 'dismissed' | 'failed';
  domainPlanId?: string;
  changedSections?: string[];
  warnings?: string[];
};
```

Proposal 是**待审阅建议**，不是可执行计划的同义词。用户点“审阅”后，插件把模型返回的 `{schema,text}` 解析为领域 plan；解析失败显示原文和错误，不写工程。

### 5.2 Action Plan 卡

```ts
type CopilotActionPlanCard = {
  planId: string;
  target: CopilotTarget;
  intent: string;
  status: 'draft' | 'pending_confirmation' | 'applied' | 'running' | 'succeeded' | 'failed' | 'canceled' | 'undone' | 'stale';
  mutations: number;
  invocations: Array<{
    effectKey: string;
    capabilityId: string;
    approvalRequired: boolean;
    cost?: {amount: number; currency: string; basis?: string};
    status: 'pending' | 'running' | 'succeeded' | 'failed' | 'canceled';
  }>;
  blockers: string[];
  canApply: boolean;
  canUndo: boolean;
  canRetry: boolean;
  canCancel: boolean;
};
```

卡片必须来自插件持久化的 plan 记录，不能由模型文本直接渲染成“可确认执行”。任何费用、审批或确认令牌必须由领域能力生成并经用户显式确认。

### 5.3 Job 卡

Job 卡只投影现有任务：

- 镜头：`shot.video-job` / `media.job.*` 的现有任务身份和状态；
- 渲染：`render.start/status/cancel`；
- 导出：现有 Timeline 导出任务或交付进度；
- 统一显示 `queued/running/succeeded/failed/canceled/unknown`、进度、错误、费用/规格和恢复入口。

Job 卡不是新的任务数据库；它保存 `jobId`、输入身份、`requestId`、`planId`、最后一次核对时间和可恢复能力 ID。

## 6. 持久化与恢复

### 6.1 事实层级

1. **HOST 受管会话**：消息、请求、轮次、队列、事件和状态。
2. **插件计划存储**：AI 草稿、Action Plan 记录、确认令牌和 application/undo 状态。
3. **领域事实**：创作稿 revision、项目 revision、Timeline revision、Artifact、Job。
4. **UI 本地状态**：conversationId 映射、面板布局、固定目标、草稿输入。

UI 不复制前三层作为权威副本。刷新后的顺序：

```text
读取本地 conversationId
  → session.restore({after})
  → 按 requestId 去重并恢复消息
  → 对未终态请求调用 observe/status
  → 对卡片重新读取领域 plan/job 状态
  → 发现 tombstone/版本变更时显示 stale/blocked
```

### 6.2 去重和恢复规则

- 以 `requestId` 为主去重键；相同 requestId 只允许一条用户消息和一条终态结果。
- `delivery_unknown`、`outcome_unknown`、`observation_timeout` 保留原始状态，必须用 `reconcile` 或原请求核对；不得自动重发。
- 用户主动停止后，已排队项保留，用 `resume` 继续；停止不等于删除历史。
- Proposal 的“已采纳/已放弃”只作为卡片 disposition，不覆盖 HOST 原始回复。
- 关闭面板只停止本地观察，不停止会话请求。

## 7. UI 信息架构

### 7.1 常驻入口

在全局项目工具栏提供“副驾”按钮，显示当前创作稿、阶段和会话状态角标。入口不依赖创作稿编辑弹层；在剪辑、审片、导出都可直接打开同一会话。

### 7.2 面板头部

固定展示：

- 当前阶段（需求/创意/分镜/剪辑/审片/导出）；
- 创作稿标题和 revision；
- 项目/时间线 revision（存在时）；
- 当前选区及标签；
- “固定目标”状态；
- 关闭/重开和布局切换。

上下文变化时在消息流上方显示非模态提示，不抢焦点：

> 当前已从「镜头 3 · 第 4 版」切换到「时间线片段 · 第 7 版」。继续发送会使用新上下文。
>
> [使用新上下文] [固定旧目标]

### 7.3 响应式布局

| 宽度 | 默认 | 打开时 | 约束 |
| --- | --- | --- | --- |
| `>= 1440px` | 可停靠右栏 | 画布收缩但不低于最小编辑宽度；可收起 | 不永久占用剪辑/时间线 |
| `1100–1439px` | 右侧抽屉 | 覆盖式，带背景遮罩 | 不压缩时间线 |
| `< 1100px` | 底部面板 | 最高约 60% 视高 | 保留监视器或画布可见 |

剪辑、审片、导出阶段不默认展开副驾；只有用户明确打开或存在可审阅卡片时才显示入口强调。宽屏停靠是用户偏好，不是永久挤压画布的默认值。

### 7.4 空态和错误态

- 未选创作稿：“先选择或新建创作稿，副驾会绑定到该创作稿。”
- 旧宿主无 SDK：“当前 Agent 版本不支持受管创作对话。”
- 无模型路由：显示可操作检查项，不显示伪造的发送成功。
- 无选区：明确“整条创作稿”范围，不默认暗指某个镜头。
- 版本 stale：保留原卡片，显示“旧目标不可应用”，提供重新读取或固定旧目标。
- 失败/unknown：保留 requestId、planId/jobId 与原始状态，提供核对、恢复、停止/重试条件。

## 8. 执行流程

### 8.1 需求/创意

1. 用户输入意图。
2. `session.resolve` 投影复合上下文。
3. 模型返回 Proposal。
4. 插件解析 Proposal 并调用 `creative.ai-draft.plan` 或 `conversation.proposal.stage` 生成领域 plan。
5. 用户审阅 preview 后，以 `confirmed: true` 调用 `creative.ai-draft.apply`。
6. 应用后的卡片保留 plan_id、revision 和 `creative.ai-draft.undo` 入口。

### 8.2 分镜/画布

1. 模型只能提出结构化变更意图。
2. 插件校验 target、画布 revision 和节点/边引用。
3. 通过现有 `canvas.action-plan.apply` 生成/持久化确认令牌；如包含费用或外部任务，必须由用户确认。
4. 确认后调用 `canvas.action-plan.execute`；失败使用 `recover/retry`，用户可 `cancel` 或 `undo`。
5. 输出绑定回投后刷新创作稿/画布 revision，卡片变为 `succeeded`。

### 8.3 剪辑/审片/导出

1. 剪辑意图映射现有 Timeline 命令与保存基线；不得由模型直接写文件。
2. 审片意图生成问题清单/修改建议，不自动应用。
3. 导出意图生成交付计划；费用、规格、路径和发布动作必须显式确认。
4. Job 卡轮询现有 `render.status` 或任务状态，断线后用 jobId 恢复。

## 9. 分批实施与验收

### B1 架构与状态基础（当前批）

交付：本文件、纯 target/context/session/restore/layout 状态模块和定向测试。
不触发页面 e2e：不改变可见界面、插件 Schema 或生产安装。

验收：类型检查通过；Node 测试覆盖 target 版本稳定性、阶段/选区变化提示、固定目标、会话切换、恢复去重和响应式布局决策。

### B2 复合上下文契约（已实现，待组合 UI）

交付：保留 `creative-goal` 兼容，新增创作稿级复合 target 上下文投影和 Go 测试。
验证：旧目标提案不回退；创作稿 revision、项目 revision、时间线 revision 和选区变化能稳定产生新 target；上下文不超过 8 KiB。已用固定跨语言样例对齐 UI/Go 指纹，并通过插件 Go 回归。

### B3 常驻副驾外壳

交付：App 级入口、面板头部、宽屏停靠/中窄抽屉/底部面板、上下文变化提示。
验证：构建、静态门禁、真实生产界面在 1440/1100/900/375 宽度打开/关闭/切换阶段/切换选区，DOM 几何和截图留证。

### B4 持久卡片

交付：Proposal、Action Plan、Job 卡的恢复、审阅、确认、失败、取消、重试和撤销。
验证：刷新、切页、切阶段、未知投递、旧 revision 和真实任务回投；不得用 mock 替代真实交互路径。

### B5 全链路交付（已实施）

交付：阶段能力映射、生产候选、真实创作稿闭环、权限/费用边界、产物与清理记录。
验证：按仓库规则集中构建同一候选，执行必要全量门禁、生产真实 e2e、任务恢复和撤销，记录实例身份与产物哈希。

## 10. 非目标与风险

- 不新建通用聊天引擎、任务队列、项目/素材/时间线模型。
- 不让模型直接写工程文件、直接调用任意能力或直接付款。
- 不把截图、单测或 mock 当作真实生产交互。
- 不在 B1 触碰当前脏 UI 文件；B3 以后若需修改，先记录文件哈希和最小差异。
- 当前生产创作台为 0.97.65，当前工作树存在大量既有改动；任何安装/验收必须使用实际构建产物与生产入口，不能声称当前工作树已生效。
