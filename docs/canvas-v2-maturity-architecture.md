# 创作画布 Canvas V2 成熟化架构契约

- 状态：Accepted
- 日期：2026-11-06
- 范围：自媒体创作台 / Media Workbench 应用层
- 目标：结束 V1/V2 双写与表单/画布事实漂移，为节点创建、右键、拖放、端口连线、跨视图联动和 Agent Action Plan 建立稳定基础。

## 1. 核心结论

创作画布不再被视为“业务表单的附属布局层”，也不取代所有表单。它和表单都是同一创作对象的不同工作视图：

- 定义与叙事：表单、文档、结构表为主；
- 视觉与生产：Canvas V2 为主；
- 镜头时序：分镜表与 Timeline 为主；
- 交付：检查表与审片为主；
- Agent：读取选择上下文并提议 Action Plan，不直接拥有画布语义。

原则：

> 一个创作稿，多种视图；每一类数据只有一个所有者，所有写操作进入统一命令层。

Canvas V2 是唯一画布写模型；V1 只承担兼容读取、迁移和投影。

## 2. 数据所有权

| 数据类别 | 唯一所有者 | V1 职责 | V2 职责 | UI 职责 |
|---|---|---|---|---|
| 需求、受众、目标、约束 | Creative Domain | 不持有 | 不复制 | 表单读写领域命令 |
| 故事、角色、场景、脚本、镜头字段 | Creative Domain | 只投影 | 通过 DomainRef 引用 | 表单/画布检查器读写领域命令 |
| 画布节点位置、尺寸、视图 | Canvas V2 | 兼容读取 | 唯一写入 | 画布交互生成 action plan |
| 画布自由连线与拓扑 | Canvas V2 | 兼容读取 | 唯一写入 | 端口/菜单生成 action plan |
| 业务派生关系 | Creative Domain | 可投影 | 只物化派生边 | 不由用户直接改写 |
| 备注、画框等画布局部对象 | Canvas V2 | 兼容读取 | 唯一写入 | 画布创建/编辑/删除 |
| 生成器、处理器、工作流节点 | Canvas V2 | 不支持新增 | 唯一写入 | 节点菜单/Agent 提议 |
| 媒体文件与 Artifact | Artifact Registry | 可引用 | ArtifactRef / RunBinding | 预览与绑定 |
| 时间线 clip 与编辑决策 | Timeline | 不持有 | 不复制 | 时间线命令 |
| Run / Effect / Artifact 血缘 | Agent Runtime（通用） | 不持有 | 通过 RunBinding 引用 | 只展示和发起能力调用 |
| 交付检查与版权规则 | Delivery Domain | 不持有 | 不复制 | 检查表命令 |

不允许：

- 在 Canvas 节点中复制可编辑的镜头正文、脚本正文或审核结论；
- 表单直接改 V1/V2 布局；
- 画布直接改时间线；
- Agent 直接改多份业务状态；
- V1 与 V2 同时成为写模型。

## 3. 写路径与并发

统一写链路：

```text
用户操作 / 右键 / 拖放 / 快捷键 / Agent 提议
                  ↓
          App Command Layer
                  ↓
   Domain Command 或 Canvas V2 Action Plan
                  ↓
 revision / expected_updated_at / 审批与成本检查
                  ↓
         单一持久化结果 + 事件
                  ↓
表单 / 画布 / 分镜 / 时间线重新投影
```

约束：

1. 领域字段写 `media.workbench.creative.update` 等领域能力；
2. 画布拓扑和布局写 `media.workbench.canvas.action-plan.apply`；
3. 撤销分别使用领域 revision 或 `canvas.v2.action-plan.undo`；
4. 发生并发冲突时停止应用并刷新，不做 last-write-wins；
5. 跨域操作由应用层编排多个能力，成功后发布统一 revision，不允许中途部分提交后静默成功。

## 4. V1 → V2 迁移契约

V1 `himind.video.atelier-canvas.v1` 进入兼容期：

- 允许读取；
- 允许一次性迁移；
- 允许作为旧客户端投影；
- 禁止新增写能力；
- 新 UI 不得继续调用 `media.workbench.atelier.canvas.save`。

迁移规则：

| V1 | V2 |
|---|---|
| `script_beat` | `kind=domain_ref`, `domain_ref.type=script_beat` |
| `scene` | `kind=domain_ref`, `domain_ref.type=scene` |
| `shot` | `kind=domain_ref`, `domain_ref.type=shot` |
| `asset_anchor` | `kind=domain_ref`, `domain_ref.type=asset_anchor` |
| `research_source/claim` | `kind=domain_ref` |
| `source_manifest/style_profile/style_audit/candidate` | `kind=domain_ref`，有产物时附 ArtifactRef |
| `note` | `kind=annotation`, `metadata.node_definition_id=note` |
| `frame` | `kind=annotation`, `metadata.node_definition_id=frame` |
| V1 viewport | V2 `free` 或 `story` view viewport |
| V1 free edges | V2 typed edge；迁移时补 source/target port 与 `data_type` |
| 业务派生的只读边 | 由领域投影重建，不写死为可编辑自由边 |

迁移完成后：

- `atelier_canvas_v2` 是主画布读取来源；
- V1 数据保留用于回滚和旧版本兼容，但不再由新 UI 更新；
- 迁移可重复执行且幂等；
- 迁移失败不覆盖现有 V2。

## 5. V2 节点与边

V2 保留六类节点 `kind`：

- `domain_ref`
- `artifact`
- `operation`
- `generator`
- `workflow`
- `annotation`

具体产品类型放在应用层 `metadata.node_definition_id`，例如：

- `note`
- `frame`
- `image-generator`
- `video-generator`
- `crop`
- `storyboard-image-batch`

节点通过 `ports` 表达输入/输出与数据类型。边必须带：

- `source_node_id/source_port_id`
- `target_node_id/target_port_id`
- `data_type`
- `relation`

业务派生边标记为 derived，不允许通过画布右键修改其业务含义。用户自由连线由 Canvas V2 拥有并可撤销。

## 6. Agent 边界

HiMind Agent 继续只承担通用能力：

- Capability 调用；
- Workflow / Run；
- Artifact 引用与血缘；
- Approval；
- 凭据与审计。

Agent 不拥有：

- 媒体节点类型与渲染；
- 画布菜单、端口和布局；
- 镜头/场景/素材业务字段；
- 交付规则。

Agent 的画布能力以“提议 Action Plan”进入应用层，必须经过：

```text
读取选择上下文 → 生成计划 → 影响预览 → 成本/审批 → 用户确认 → 应用 → 可撤销
```

## 7. 视图契约

| 视图 | 默认用途 | 写入口 |
|---|---|---|
| 引导式表单 | 定义、叙事、精确输入 | Domain Command |
| Canvas 主线 | 理解故事节拍与镜头关系 | 选择定位；专业模式可编辑布局 |
| Canvas 全局 | 自由布局、素材与生产图 | Canvas V2 Action Plan |
| 分镜表 | 批量编辑镜头字段与顺序 | Domain Command |
| 时间线 | 排序、裁剪与时序编辑 | Timeline Command |
| 交付检查 | 版权、事实、质量与导出 | Delivery Command |

跨视图使用稳定 ID：

- `creative_id`
- `domain_ref.type + domain_ref.id`
- `artifact.artifact_id`
- `run.run_id`
- `canvas.node.id`

任何视图都不得靠标题或数组下标识别对象。

## 8. 实施门槛

按以下顺序实施：

1. 契约与所有权测试；
2. V2 单一写模型；
3. 空间创建、右键、拖放；
4. 端口连线与节点操作；
5. 跨视图联动；
6. Agent Action Plan；
7. 全量门禁与 production Agent e2e。

在 A1-A2 完成前，不扩展插件节点生态；在 A5-A6 完成前，不宣称达到 BeefTV 级别节点编辑器成熟度。



## 9. 渐进式画布交互

创作画布采用两档信息密度，不创建第二套数据模型：

| 模式 | 默认内容 | 高级内容 |
|---|---|---|
| 标准 | 故事主线/全局切换、缩放、视图切换、Agent 计划、工具、保存 | 通过工具菜单进入创作起点；标准模式不显示端口与画布检查器 |
| 专业 | 在标准基础上开放快速添加、素材拖放、排列、吸附、连线、端口和画布检查器 | 节点图布局、拓扑与批量编排 |

约束：

- 默认使用标准模式；模式偏好只保存在本机 UI 存储，不写入 CreativePackage。
- 模式切换不改变节点、连线、选择或业务对象；退出专业模式会结束连线中状态。
- “创作起点”只切换故事主线、全局编排和制作流程等应用层视图，不伪造内容或写业务字段。
- 标准模式仍允许右键创建场景、镜头、资产锚点等常用对象；generator / operation / workflow、对齐与下游连线等节点图能力只在专业模式披露。
- Canvas 上下文菜单支持 `Shift+F10`/ContextMenu 打开、方向键导航、Escape 关闭并把焦点还给原节点。
- 能力 ID 固定为 `media.workbench.canvas.action-plan.apply` / `.undo`，满足 ADR 0119 最多五段；Canvas 版本属于 schema，不进入能力 ID。
