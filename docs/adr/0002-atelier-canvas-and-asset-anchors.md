# ADR-0002：Atelier 画布、资产锚点与 Agent 提案

- 状态：Accepted
- 日期：2026-10-26
- 决策级别：架构绑定
- 实现状态：Canvas 2.1 已实现（0.96.3）；剩余人工确认与后续外部 Provider 评估
- 相关文档：
  - [ADR-0001](0001-multi-mode-production-and-asset-compounding.md)
  - [BeefTV 参考审计](../beef-tv-reference-audit.md)
  - [创意开发](../creative-development.md)
  - [长剧本与短剧剧本工作台](../long-form-script-ui.md)

## 1. 背景

现有创作台以“需求→创意→脚本→分镜→剪辑→审片→导出”的线性流程为主。该流程适合交付和治理，但创作探索空间不足，容易把 MV、短片和广告做成“动态故事板”。

BeefTV 与 LibTV 证明了另一种有效形式：无限画布、节点式生成、资产优先、Agent 直接操作项目。但直接复制这种形态会带来三个风险：

1. 画布形成第二套项目数据，破坏 ProductionRecord 和审批链；
2. 无限画布成为所有用户的默认入口，增加学习成本；
3. 节点数量膨胀后，叙事、镜头和时间线反而更难治理。

因此需要新增一个受控的 Atelier 探索层，而不是替换现有主流水线。

## 2. 决策

### D1：Atelier 是可选探索层

Atelier 作为“创意”“分镜”阶段的可选视图，不替代六阶段主流程，也不成为默认首页。用户完成探索后，确定结果仍回到 CreativePackage、Shot 和 Timeline。

### D2：唯一事实源不变

以下对象继续是权威业务状态：

- CreativePackage / Brief / Treatment / Story / Script
- Characters / Scenes / Assets
- Storyboard shots / takes
- Project / Timeline / ProductionRecord
- Artifact / Candidate / SourceManifest

画布只持久化空间布局和操作轨迹，不保存另一份业务内容。

### D3：CanvasDocument 只保存视图状态

新增 `himind.video.atelier-canvas.v1`：

- `project_id`、`creative_id`、`revision`
- `nodes[]`：节点 id、`ref_type`、`ref_id`、位置、尺寸、折叠状态
- `edges[]`：来源、目标、关系类型
- `viewport`
- `created_at`、`updated_at`

首版节点类型限定为：

- `asset_anchor`
- `scene`
- `shot`
- `candidate`
- `note`
- `frame`（画布本地画框，不作为业务对象）

节点不得复制 Prompt、剧本、时长、许可等权威字段；编辑必须调用对应领域能力。

Canvas 2.0 的空间规则：

- 世界坐标不设固定边界，仅持久化 viewport 的 `x`、`y`、`zoom`；
- 平移、缩放、框选、小地图和撤销栈属于编辑体验，不产生第二套业务状态；
- `frame` 是画布本地画框，只能收纳和整体移动节点，不等同于 Scene；
- 撤销/重做历史只保留当前画布会话，跨刷新以持久化的 CanvasDocument 为准；
- 画布内快速创建仍调用 CreativePackage 领域更新能力，不能直接写业务字段。

### D4：AssetAnchor 是素材之上的语义层

`Asset` 表示文件或媒体引用；`AssetAnchor` 表示跨镜头必须保持的内容约束。首版四类：

- `character`：外观、服装、发型、年龄、声音、禁止漂移项；
- `location`：地点、时代、季节、光线、建筑与地形；
- `prop`：贯穿道具、外观、磨损状态与所有权；
- `style`：色板、材质、镜头语言、运动与后期规则。

AssetAnchor 必须关联 SourceManifest 和至少一个 canonical asset；未关联或来源受限时不得作为商业生产锚点。

### D5：9/25 宫格是 Shot 的视图

宫格不新增业务对象。`himind.video.storyboard-grid-view.v1` 只保存：

- `layout`: `9` / `25`
- `shot_order[]`
- `cell_map[]`
- `selected_shot_id`
- `compare_take_ids[]`

Scene/Shot 的叙事、时长、对白和生成状态仍由 CreativePackage / Storyboard 管理。

### D6：Agent 只能提交提案

Agent 对画布写操作必须先返回 `himind.video.agent-canvas-proposal.v1`：

- `proposal_id`
- `intent`
- `operations[]`
- `preconditions[]`
- `diff_preview`
- 创建时的画布内容 SHA-256 快照；应用前必须一致
- 提案来源上下文、稿件版本、费用单位/依据、风险说明
- `cost_estimate`
- `risk_flags[]`
- `confirmation_required`

画布操作差异必须能用创作者可读的文本逐项审阅；缺少快照的旧提案或快照已变化的提案不能应用。涉及创建付费任务、覆盖资产、删除节点、改变唯一事实源的操作必须人工确认，并保留可撤销记录。Agent 提供的模型/运行上下文作为声明记录展示，不视为已验证的签名来源。

### D7：外部 Provider 不进入核心模型

LibTV 或其他外部平台只能作为可选 Provider/Adapter。导入结果必须本地化并登记 SourceManifest；不得让外部项目结构成为创作台主数据，也不得把账号授权、计费或云存储设为运行前提。

### D8：BeefTV 仅作产品参考

不复制、fork、vendoring 或嵌入 BeefTV 源码。其 Source Available License 对对外托管、商业分发和安装部署有额外限制；只允许独立实现产品机制与交互模式。任何需要引入其代码的提案必须先完成书面授权与许可证兼容性审查。

## 3. 架构不变量

1. 删除 CanvasDocument 不得删除业务对象或其产物。
2. 删除业务对象后，画布节点必须显示为失效引用，而不是静默重建内容。
3. 画布编辑必须经过领域能力；不得直接写 `creative.json` 或 `project.json`。
4. 所有 Agent 提案必须可审计、可拒绝、可撤销。
5. 付费生成不得由 Agent 自动确认。
6. 所有外部素材必须进入 SourceManifest。
7. Atelier 成功结果只有通过 Candidate 和人工批准后才能沉淀为可复用资产。
8. 外部 Provider 不可用时，主创作链路必须继续工作。

## 4. 非目标

- 不在本轮实现完整自由绘图、白板协作或多人实时编辑；
- 不把节点图作为所有视频类型的唯一编辑方式；
- 不复制 BeefTV 的 UI、节点协议或源码；
- 不在本轮深度接入 LibTV；
- 不自动调用付费模型或自动发布；
- 不新增云存储、账号、计费或订阅依赖。

## 5. 后果

### 正面

- 获得空间化探索能力，同时保留可治理生产链；
- 资产锚点直接改善角色、场景和道具一致性；
- 9/25 宫格能在较低复杂度下显著提升分镜比较效率；
- 画布布局与业务事实分离，可独立升级；
- 外部 Provider 可插拔，避免平台锁定。

### 成本

- 需要新增领域能力、schema、UI 和 Agent 确认协议；
- 画布失效引用、撤销和冲突处理需要额外测试；
- 资产锚点需要更严格的来源、许可和版本治理；
- 首版不能追求完整节点平台，需要克制范围。

## 6. 实施顺序

1. ADR 与 BeefTV 许可审计；
2. AssetAnchor v1、校验和连续性测试；
3. 9/25 宫格视图与 Shot 关联；
4. Atelier 画布 v1（节点、连线、平移缩放）；
5. Agent 提案、确认和撤销；
6. 真实 e2e、回归与交付报告；
7. 完成后再单独评估 LibTV 外部 Provider。
