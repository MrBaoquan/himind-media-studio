# Canvas Execution Plane 架构契约

- 状态：A1 冻结
- 范围：Canvas V2、Media Workbench、HiMind Agent、应用插件贡献
- 目标：让画布从“创作编排视图”升级为“可执行生产画布”，同时保持 HiMind Agent 的通用边界。

## 1. 核心决策

1. Canvas V2 仍是唯一画布写模型。
2. Media Workbench 拥有画布执行编排、媒体节点解释、任务投影和工作流实例。
3. HiMind Agent 只拥有通用 Capability、Run、Approval、Artifact 与凭据代理。
4. 插件可以贡献应用层画布节点与工具，但不能向 Agent Core 注入媒体节点语义。
5. 运行态只保存稳定引用与投影，不复制任务请求正文、模型凭据或业务对象正文。

## 2. 所有权矩阵

| 事实 | 所有者 | 说明 |
|---|---|---|
| 业务字段与业务关系 | Creative Domain | 剧本、镜头、场景、素材锚点等 |
| 画布布局与拓扑 | Canvas V2 | x/y/size、节点、边、view |
| 节点 RunBinding | Canvas V2 | run_id / step_id / effect_key / artifact_port |
| Agent Run 与步骤状态 | Agent Runtime | 不包含媒体节点定义 |
| Artifact 注册与校验 | Artifact Registry | artifact_id、路径、哈希、MIME |
| 执行去重与投影映射 | Canvas Execution Plane | plan/effect_key、节点状态、重试入口 |
| 模板与实例业务语义 | Media Workbench | 工作流输入槽位、输出、固定版本 |
| 插件画布贡献清单 | Plugin Registry | 应用层 nodeDefinitions / tools / renderer |
| 交付规则 | Delivery Domain | 质量、来源、许可与发布门禁 |

## 3. 执行闭环

```text
Canvas selection
→ Action Plan
→ 影响与费用预览
→ 用户确认
→ Canvas Execution Plane 冻结参数
→ Agent Run / Capability
→ Run events
→ OutputBinding
→ Artifact registration
→ Canvas node projection
→ 预览 / 比较 / 采用 / 撤销
```

### 3.1 输入冻结

执行前必须冻结：

- plan_id
- base_canvas_revision
- effect_key
- capability_id
- 规范化输入
- 费用估算与币种
- 引用对象的稳定 ID 与 revision

执行开始后，输入不得被 UI 当前值隐式替换。

### 3.2 幂等

- `plan_id + effect_key` 是执行幂等键。
- 已提交或状态未知时不得自动重复发起付费任务。
- 相同幂等键再次请求只返回已有 Run/任务引用。
- 失败重试必须生成新的显式 retry effect_key，或在任务支持时使用受控 retry 入口。

### 3.3 失败关闭

- 正费用调用必须 Approval。
- 缺少 Capability、输入、引用、端口或 Artifact 目标时拒绝执行。
- 不允许“先写 UI 成功态，再异步补结果”。
- Run 失败必须保留错误分类、阶段和可恢复动作。

### 3.4 恢复

- Agent Run 是运行状态事实源。
- Canvas 节点只保存 run binding 与最近投影。
- 应用重启后通过 Run 查询恢复 queued/running/failed/succeeded。
- Artifact 回填前必须校验路径、哈希和 workspace 边界。

## 4. 撤销边界

可撤销：

- Canvas 节点创建/更新/删除
- 画布边
- Artifact OutputBinding
- 本地节点状态投影

不可伪装撤销：

- 已提交的上游模型任务
- 第三方计费
- 已生成但未删除的媒体文件

撤销只恢复画布与绑定，不声称回滚外部供应商。

## 5. 工作流模板与实例

### 5.1 模板

模板是应用层资产，包含：

- 输入槽位
- 固定内容
- 操作/生成步骤
- 输出节点
- 版本
- 端口与数据类型
- 运行前置条件

保存时必须拒绝：

- 环
- 缺失输入
- 类型不匹配
- 多个歧义输出
- 未成功且不可复现的生成步骤

### 5.2 实例

- 实例固定模板 ID 与版本。
- 运行参数只通过槽位绑定。
- 更新实例先显示 diff。
- 兼容输入保留；旧运行回执与结果在确认更新后清理。
- run_id 和 Artifact 引用写回实例节点。

## 6. 应用层画布扩展契约

画布贡献只属于 Media Workbench 应用层。插件清单可以声明 `contributes.canvas`，但 Agent Core、Agent Capability 契约和插件视图能力白名单都不读取这些节点类型。

允许的键固定为：

```text
contributes.canvas.nodeDefinitions
contributes.canvas.tools
contributes.canvas.renderer
contributes.canvas.assistantTools
```

不接受平铺的 `canvas.*` 键。机器契约见 `schemas/canvas-contribution.schema.json`。

### 6.1 注册与读取

Media Workbench 提供只读能力：

```text
media.workbench.canvas-contribution.list
```

它扫描扩展工作区的 `extensions.json` 与各插件 `plugin.json`，返回：

- 已通过校验的节点定义、工具、内置节点摘要和 `partial/ready/empty` 状态；
- 校验问题清单；
- 固定边界声明 `agent_core_media_semantics=false`、`execution=capability_broker`。

注册表失败关闭。ID 冲突、命名空间不匹配、未知节点类型、未声明的 Capability、越界或不存在的 Renderer 都不会发布给 UI。

### 6.2 最小真实贡献

首期只接入真正可复用的 `media-source` 搜索能力，不复制 BeefTV 节点目录：

```json
{
  "capability_namespace": "media.source",
  "contributes": {
    "canvas": {
      "nodeDefinitions": [
        {
          "id": "media.source.search-node",
          "label": "搜索素材",
          "kind": "generator",
          "capability_id": "media.source.search",
          "input_kinds": ["text"],
          "output_kinds": ["artifact"],
          "renderer": {"kind": "builtin"}
        }
      ],
      "tools": [
        {
          "id": "media.source.search-tool",
          "label": "搜索素材",
          "node_definition_id": "media.source.search-node",
          "capability_id": "media.source.search"
        }
      ]
    }
  }
}
```

创建节点时只写 `metadata.node_definition_id`、插件身份和 `metadata.capability_id`；节点仍使用六种 Canvas V2 kind 之一。节点可由扩展菜单或画布右键创建，保存、连线、复制、锁定、布局与工作流编译均复用现有 Canvas V2 写路径。

### 6.3 执行与 Renderer 边界

- 节点和工具 ID 必须使用插件 `capability_namespace` 前缀。
- 执行节点只能引用该插件已声明的 Capability；副作用统一经 Capability Broker。
- Renderer 条目必须相对插件包且不能路径穿越。当前只建立索引校验，UI 回退到受控内置 Canvas 渲染器，不执行任意远端或插件内 JavaScript。
- 插件停用或贡献失效后，节点数据只读保留，不删除用户画布。
- Agent Core 不得出现 `image`、`video`、`shot`、`timeline`、`media.source.*` 等应用或媒体节点语义。
## 7. 数据流禁止项

- Canvas 节点不得复制完整 CreativePackage。
- 节点不得保存 API Key。
- Agent Core 不得保存画布布局、端口或媒体 Renderer。
- Timeline 不得拥有画布布局。
- Plugin Registry 不得成为业务事实源。
- 任务失败不得通过删除节点掩盖。

## 8. A1 静态契约

以下必须由测试或脚本持续检查：

- 数据所有者唯一。
- RunBinding 归 Canvas V2，Run 状态归 Agent Runtime。
- Agent 只拥有通用能力边界。
- 插件画布贡献只存在于应用层契约。
- 所有 Canvas 写操作继续经 Canvas V2 Action Plan。


