# 创作台操作契约

## 1. 工作区与对象

- 用户明确给出 `workspace_root` 时使用该路径。
- 用户没有给出时，先调用不带 `workspace_root` 的 `media.workbench.creative.list`。该调用使用创作台配置的默认项目位置，并在响应中返回权威 `workspace_root`。
- 不得从当前代码工作区、插件安装目录或 `plugin-data` 目录猜测创作项目位置。

先只读定位对象：

```text
media.workbench.creative.list
media.workbench.creative.get
media.workbench.project.get
media.workbench.timeline.get
```

按标题匹配；只有一个明确命中时使用该对象。多个同名对象时让用户选择。不要根据标题猜测 id，不要把项目 id 当创作稿 id，不要用旧的 revision 覆盖新状态。

参数映射必须严格按 Schema：

| 来源 | 目标参数 |
|---|---|
| `creative.list.items[].id` | `creative.get.creative_id` |
| `creative.list.workspace_root` | `creative.get.workspace_root` |
| `project.list.items[].id` | `project.get.project_id` |

`creative.get` 没有 `id` 参数。不要因为 list 返回 `id` 就把 get 参数写成 `id`。读取后如存在 `validation.issues`，用数组长度精确计数并逐项保留 code，不凭印象估算。

## 1.1 能力发现与审批

当前会话未直接暴露能力时：

```text
system.capability.search(query="media.workbench")
system.capability.activate(ids=[...])
system.capability.describe(id=...)
system.capability.invoke(id=..., arguments={...})
```

- 搜索使用短前缀或单个精确 id，不拼接多个 id。
- 只激活本轮需要的能力，参数以 Schema 为准。
- 遇到 `MCP tool call requires approval, but approval policy is never`：停止并说明当前会话无法审批 MCP 工具；请用户改用允许工具审批的新会话（如工作区开发）后重试。
- 不用 `node_repl`、`cua_repl`、直接读取插件数据或 UI 坐标点击绕过领域能力。

## 2. 意图路由

宽泛创作请求先调用：

```text
media.workbench.intent.plan
```

关注返回：

- `route=fast`：数据/模板型视频；
- `route=story`：创作稿、角色、脚本、分镜路径；
- `route=promo`：产品宣传片；
- `missing`：真正阻塞制作的信息；
- 能力序列：只执行当前需要的阶段。

非阻塞信息可以声明假设继续；事实、数据、品牌声明和素材许可不能编造。

## 3. 创作稿修改

### 局部 AI 草稿

```text
creative.get
→ creative.ai-draft.plan
→ 用户审阅
→ creative.ai-draft.apply
→ 需要时 creative.ai-draft.undo
```

- `section` 使用 `brief/story/characters/scenes/script/storyboard/full`。
- `target_ref` 明确镜头、场景或对象；整稿操作使用空值或明确整稿引用。
- `ai-draft.plan` 返回 `plan_id`、`base_revision`、`impact`、`warnings` 和 `preview`。
- `apply` 需要当前 `expected_updated_at`、`plan_id` 和 `confirmed: true`。
- `undo` 使用计划的恢复策略，不手工覆盖 revision 文件。

### 直接写创作稿

低层 `creative.update` 只用于用户明确要求、且现有计划能力不能覆盖的结构化操作。不得用它绕过计划审阅。

## 4. 时间线

推荐流程：

```text
timeline.get
→ timeline.command.plan
→ timeline.validate
→ 用户确认
→ timeline.apply
→ timeline.save
```

- 计划必须绑定当前 timeline revision 或 hash。
- 不得用过期计划直接执行。
- 删除、覆盖、波纹移动等操作必须明确展示影响范围。
- 预览和保存是两个不同结果。

## 5. 预览、质检、渲染与交付

### 预览

```text
preview.start
→ preview.status
```

预览用于审看，不等于正式交付。

### 质检

```text
quality.check
quality.visual
quality.banding
timeline.qa
```

视觉、音频、字幕、权利和连续性检查按任务需要选择；失败时保留具体检查项。

### 正式渲染

```text
render.start
→ render.status（有界轮询）
→ artifact.export
```

- 启动前确认规格、输出位置、预计费用或耗时。
- `queued`、`running`、HTTP 200 都不是完成。
- 只有 `completed` 且有真实产物才可交付。
- 失败或取消保留 `job_id`，不要自动重复创建任务。

## 6. 失败处理

| 状态 | 动作 |
|---|---|
| `CONTEXT_STALE` / revision changed | 重新读取对象并重新规划 |
| capability unavailable | 报告具体 capability id |
| Job `failed` | 返回错误、job_id 和可恢复动作 |
| Job unknown | 按原 job_id 查询，不新建重复任务 |
| 权限/费用未确认 | 停止并要求用户明确确认 |
| `approval policy is never` | 当前会话不能审批 MCP 工具；改用允许工具审批的新会话后重试 |
| 工作台未连接 | 报告连接状态，不伪造成功 |

## 7. 反模式

- 只凭用户标题猜 creative_id；
- 把预览说成成片；
- 把 queued Job 说成完成；
- 自动重试未知状态；
- 用低层写接口绕过 Proposal/Plan；
- 在普通聊天中生成执行计划；
- 声称已完成未读取到的质检或权利检查。