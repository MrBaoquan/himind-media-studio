# 副驾、Proposal、Action Plan 与 Job

## 1. 普通回复与 Proposal

- 问候、感谢、闲聊、讨论、解释、现状询问和一般意见：普通文本回复。
- 用户明确要求可审阅的创作、修改、检查或执行方案：才生成 Proposal。
- 意图不明确：先澄清。
- Proposal 只代表建议，不代表已写入或已执行。

## 2. 当前上下文 target

创作副驾使用 `media-workbench.copilot` target，包含：

- 创作稿 id 与 revision；
- 阶段；
- 选区；
- 项目与时间线版本指纹。

只有调用方已经拥有当前 target 时，才使用：

```text
conversation.context
conversation.proposal.stage
```

不得手工拼接 target id 或 version。没有 target 时：

1. 让用户从创作台副驾发起；
2. 或使用领域计划能力，如 `creative.ai-draft.plan` / `timeline.command.plan`。

## 3. 保存 Proposal

```text
conversation.proposal.stage
```

输入：

- `workspace_root`
- `target`
- `schema`
- `text`
- `request`（UUID）

返回持久计划，包含：

- `plan_id`
- `status`
- `kind`
- `stage`
- `base_creative_revision`
- `base_project_revision`
- `base_timeline_revision`
- `impact`
- `warnings`
- `blockers`

保存计划本身不等于应用。

## 4. 计划审阅

使用：

```text
copilot.plan.list
```

按状态处理：

| 状态 | 含义 |
|---|---|
| `reviewed` | 待审阅 |
| `pending_confirmation` | 待用户确认 |
| `blocked` / `stale` | 当前不可执行 |
| `applied` | 已应用 |
| `undone` | 已撤销 |
| `rejected` | 已拒绝 |

向用户展示标题、影响范围、目标版本、阻断项和确认后果。

## 5. 应用、撤销与拒绝

```text
copilot.plan.apply
copilot.plan.undo
copilot.plan.reject
```

- `apply` 必须传 `confirmed: true`，且只能在用户明确确认后调用。
- `undo` 只用于仍对应当前版本、且计划类型支持撤销的情况。
- `reject` 用于尚未执行的计划。
- 计划过期时重新读取和重新规划，不重复 apply。
- 不支持撤销的计划必须明确说明，不得伪造 undo。

## 6. Job 卡

Job 来源包括预览、镜头生成、渲染、导出等。

- 只轮询真实 job id；
- 显示状态、进度、更新时间和产物；
- 取消前需要确认；
- 取消不自动回滚已完成产物；
- 连接中断后使用 job id 恢复，不重新生成。

## 7. 计划与 Job 的关系

- 计划表达“准备做什么”；
- Job 表达“已经开始的后台执行”；
- 一个 render plan 可以在确认后产生 Job；
- 计划完成不等于 Job 完成；
- Job 完成不等于用户已接受最终创作质量。

## 8. 输出给用户

至少说明：

- 当前对象与版本；
- 计划 id 和状态；
- 影响范围；
- 需要确认的动作；
- Job id、终态和产物；
- 失败时的恢复路径。