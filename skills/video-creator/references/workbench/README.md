# 自媒体创作台安全操作编排

本章节负责“如何安全操作自媒体创作台”：发现真实对象、读取权威状态、生成可审阅计划、等待用户确认、执行与恢复。

## 1. 先判断意图

### 普通交流

问候、感谢、闲聊、讨论想法、询问现状、解释概念、征求一般意见时：

- 直接自然语言回答；
- 不生成 Proposal，不创建 Action Plan，不搜索/激活/调用工具，不写工程。

### 创作台操作

用户明确要求继续项目、读取创作稿、修改分区、规划时间线、审阅、预览、渲染或交付时，进入下方流程；意图不明确时先澄清，不根据模糊措辞创建计划。

## 2. 快速开始与能力加载

1. 用户给出明确工作区时使用该路径；未给出时不要追问或猜测，直接调用不带 `workspace_root` 的 `media.workbench.creative.list` 读取默认项目位置与权威 `workspace_root`。
2. 按标题、id 和状态匹配真实创作稿；参数映射严格按 Schema：`creative.list.items[].id` → `creative.get.creative_id`（不是 `id`），`workspace_root` 使用 list 返回的权威值；多个同名对象时让用户选择。
3. 宽泛路由调用 `media.workbench.intent.plan`，按 `fast`、`story`、`promo` 与缺失输入继续。
4. 修改前先读取当前对象、revision、项目和选区。`validation.issues` 按数组精确计数并保留 `code`；不得伪造 revision、target id、timeline hash 或 job id。
5. 未直接暴露 `media.workbench.*` 时，先用 `system.capability.search` 按短前缀（如 `media.workbench`）或单个精确 id 搜索，再用 `system.capability.activate` 激活并按 `system.capability.describe` Schema 调用。
6. 若遇到 `MCP tool call requires approval, but approval policy is never`，立即停止并告知用户改用允许工具审批的新会话（如“工作区开发”权限）重试；不得用 `node_repl`、`cua_repl`、直读插件私有目录或坐标点击替代创作台能力。

详细契约见：

- [workbench-operations](workbench-operations.md)
- [copilot-plan-lifecycle](copilot-plan-lifecycle.md)
- [ui-map-and-routing](ui-map-and-routing.md)

## 3. 账号时间线风格

创作库中的 `timeline_style` 表示整片级风格（区别于 `project_style` 与单镜 `shot_template`）。用户点名账号风格时，优先加载对应的账号薄技能获取稳定风格 ID、精选集 ID 和调用顺序：

```text
media.workbench.library.list
→ media.workbench.timeline.style.plan
→ 展示选片、分镜、卡点、音频与封面
→ 用户确认
→ media.workbench.timeline.style.apply
→ materialization_requests → media-library.asset.materialize
→ media.workbench.timeline.style.apply（带物化回执与 SHA-256）
→ timeline.qa / preview
→ 用户确认后 render.start
```

计划阶段不创建工程、不物化媒体；应用阶段须传入上一轮真实 plan 与 `confirmed: true`。

## 4. 修改创作稿与项目命名

- 优先使用领域计划：`creative.get → creative.ai-draft.plan → 用户审阅 → creative.ai-draft.apply（带 expected_updated_at 与 confirmed: true）→ 必要时 creative.ai-draft.undo`。revision 变化时重新读取与规划，不强行重试。
- 新建、复制、导入、按 Plan/批量生成或创作稿落项目时，传入 `naming_policy_version: "1"`（先读 `media.workbench.project.naming.rules`），项目名 ≤16 字符、避开不安全字符与 Windows 保留名，中文建议 4–12 字。
- 仅在调用方已持有真实 `media-workbench.copilot` target（id 和 version）时使用 `conversation.context → conversation.proposal.stage → copilot.plan.list → 用户确认 → copilot.plan.apply/undo/reject`，不得手工拼接 target。

## 5. 确认边界与失败处理

- **必须由用户明确确认**：应用创作稿/时间线计划、启动正式渲染或可能产生费用的生成任务、撤销已应用计划、覆盖/删除/发布/替换既有产物。
- **终态口径**：HTTP 200、`queued`、预览均不等于完成；用 `render.status` 有界轮询，仅以真实 Artifact 路径、大小和 SHA-256 作为交付依据。
- **失败恢复**：`CONTEXT_STALE` 重读重规划；能力缺失报具体 capability id；Job `unknown` 先按原 `job_id` 查询，不自动新建重复任务。
