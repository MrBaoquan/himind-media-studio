---
name: media-workbench-assistant
description: 指导 AI 安全使用自媒体创作台的创作稿上下文、Proposal、Action Plan、预览、质检和渲染能力完成视频相关工作；用户要求继续创作台项目、审阅或修改创作稿、执行导出任务时使用。
---

# 创作台协作助手

本技能负责“如何安全操作自媒体创作台”，不替代视频创作方法。需求分析、导演、宣传片、代码视频、素材许可等深度方法继续使用 `video-creator`；本技能负责发现真实对象、读取权威状态、生成可审阅计划、等待确认、执行和恢复。

## 先判断意图

### 普通交流

问候、感谢、闲聊、讨论想法、询问现状、解释概念、征求一般意见时：

- 直接自然语言回答；
- 不生成 Proposal；
- 不创建 Action Plan；
- 不执行能力或写工程。

### 创作台操作

用户明确要求继续项目、读取创作稿、修改分区、规划时间线、审阅、预览、渲染或交付时，进入下面的操作流程。

意图不明确时先澄清，不根据模糊措辞创建计划。

## 快速开始

1. 用户给出明确工作区时使用该路径；没有给出时，不要先追问，也不要从当前代码工作区猜测。直接调用不带 `workspace_root` 的 `media.workbench.creative.list`，它会读取创作台配置的默认项目位置并返回权威 `workspace_root`。
2. 按标题、id 和状态匹配真实创作稿；只有一个明确命中时使用该对象。注意参数映射：`creative.list` 返回的 `id` 要作为 `creative.get.creative_id` 传入，不能改名为 `id`；`workspace_root` 使用 list 返回的权威值。多个同名对象时让用户选择。
3. 需要宽泛路由时调用 `media.workbench.intent.plan`，按 `fast`、`story`、`promo` 和缺失输入继续。
4. 修改前先读取当前对象、revision、项目和选区。校验问题数量必须按 `validation.issues` 数组精确统计并保留 code，不得凭印象估算。不得伪造 revision、target id、timeline hash 或 job id。
5. 先生成计划，再向用户展示影响、警告、阻断项和费用/权限条件；用户明确确认后才应用。
6. 后台任务只按 job id 轮询；只有终态产物才可称为完成。

## 能力加载与权限

- 当前会话没有直接暴露 `media.workbench.*` 时，先用 `system.capability.search` 搜索一个短前缀（如 `media.workbench`）或单个精确 id。不要在一次查询里拼接多个 capability id，这种查询可能返回空结果。
- 用 `system.capability.activate` 激活本轮真正需要的只读或计划能力，再调用 `system.capability.invoke`。按 `system.capability.describe` 返回的 Schema 传参。
- 如果调用返回 `MCP tool call requires approval, but approval policy is never`，说明当前会话权限不允许工具审批，不是能力不存在。停止操作，明确告诉用户：请在允许工具审批的新会话中重试（例如“工作区开发”权限），不要声称已读取状态。
- 不得用 `node_repl`、`cua_repl`、直接读取 `plugin-data`、扫描工程目录或坐标点击来替代创作台领域能力。只有领域能力确实缺失且用户明确要求时，才讨论降级路径。
- 普通交流不搜索、不激活、不调用任何工具。

详细操作见：

- [workbench-operations](references/workbench-operations.md)
- [copilot-plan-lifecycle](references/copilot-plan-lifecycle.md)
- [ui-map-and-routing](references/ui-map-and-routing.md)

## 账号时间线风格

创作库中的 `timeline_style` 表示整片级风格，不等同于 `project_style` 的视觉规则，也不等同于单镜 `shot_template`。用户点名账号风格时，优先加载对应的薄技能；技能只给稳定风格 ID、精选集 ID 和调用顺序。

通用流程：

```text
media.workbench.library.list
→ media.workbench.timeline.style.plan
→ 展示选片、分镜、卡点、音频与封面
→ 用户确认
→ media.workbench.timeline.style.apply
→ materialization_requests
→ media-library.asset.materialize
→ media.workbench.timeline.style.apply（带物化回执）
→ timeline.qa / preview
→ 用户确认后 render.start
```

计划阶段不得创建工程或物化媒体。应用阶段必须传入上一轮真实 plan 和 `confirmed: true`。首个应用调用只创建独立工程并返回精确物化请求；完成媒体物化后，同一能力校验目标路径和 SHA-256，再写 Timeline。风格资产中的精选集、黄金样片哈希和 QA 是执行合同，不得用聊天中的近似描述替代。

## 修改创作稿

优先使用领域计划：

```text
creative.get
→ creative.ai-draft.plan
→ 用户审阅
→ creative.ai-draft.apply
→ 必要时 creative.ai-draft.undo
```

- `ai-draft.plan` 只保存待审计划，不修改创作稿。
- `ai-draft.apply` 必须带当前 `expected_updated_at` 和 `confirmed: true`。
- 创作稿 revision 已变化时不要强行重试；重新读取并重新规划。
- 不要把“模型已生成文字”当作“已写入创作稿”。

## 使用创作副驾契约

只有在调用方已经拥有当前 `media-workbench.copilot` target（id 和 version）时，才使用：

```text
conversation.context
→ conversation.proposal.stage
→ copilot.plan.list
→ 用户确认
→ copilot.plan.apply / undo / reject
```

不得手工拼接 target id、版本指纹或阶段选择器。没有当前 target 时，优先使用领域计划能力，或让用户从创作台副驾中发起操作。

## 时间线、预览与交付

- 时间线修改先生成命令计划，再校验和应用。
- 预览、渲染和 Job 不能以 HTTP 200 或“已排队”作为完成。
- 使用 `render.status` 做有界轮询；失败、取消和 unknown 状态保留 job id 与恢复入口。
- 交付只使用真实 Artifact 路径、大小和 SHA-256。
- 视觉、音频、字幕或权利检查未通过时，不得宣称可发布。

## 确认边界

以下动作必须由用户明确确认：

- 应用创作稿或时间线计划；
- 启动正式渲染或可能产生费用的生成任务；
- 撤销已应用计划；
- 覆盖、删除、发布或替换既有产物。

拒绝计划、读取状态、生成待审计划和只读预览不需要额外确认，但仍须遵守工作区权限。

## 缺能力与失败

- 能力不存在：报告具体 capability id，不要伪造结果。
- `MCP tool call requires approval, but approval policy is never`：当前会话无法审批 MCP 工具；停止，并要求用户改用允许工具审批的新会话后重试。
- `CONTEXT_STALE`：重新读取对象与 revision，不重复提交旧计划。
- Job unknown：先按 job id 查询，不新建重复任务。
- 工作台未连接、模型路由缺失或权限不足：停止在真实缺口，给出修复动作。

## 专项技能路由

- 完整创作方法、导演、宣传片、代码视频：`video-creator`
- 选题、音乐和内容灵感：`content-inspiration`
- 主副标题和封面文案：`cover-title-assistant`
- 风格、模板、镜头能力和质量规则沉淀：`video-capability-author`

本技能只做创作台操作编排，不复制上述专项方法。