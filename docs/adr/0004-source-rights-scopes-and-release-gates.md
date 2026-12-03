# ADR-0004：来源权利范围、资产复用与公开交付门禁

- 状态：Accepted
- 日期：2026-10-28
- 相关决策：[ADR-0001](0001-multi-mode-production-and-asset-compounding.md)、[ADR-0002](0002-atelier-canvas-and-asset-anchors.md)

## 背景

Atelier 已能把来源媒体挂接到稿件镜头并生成 Timeline 片段。现有 SourceManifest 记录许可、商用和署名，但没有表达许可究竟覆盖当前稿件、其他项目、公开成片还是可分发资产。锚点审批只判断来源记录存在；候选提升接受调用方填写的 license；资产包只检查包级许可；Timeline QA 对限制只给 warning。于是稿件内可用容易被误读成跨项目或公开发布也可用。

## 决策

### D1：来源权限分成四个独立范围

SourceManifest `rights.permissions` 按以下键分别声明 `allowed`、`denied` 或 `unknown`：

- `project_draft_use`：在当前稿件/项目中用于草稿和内部预览；
- `cross_project_reuse`：把来源或其派生资产用于其他项目；
- `public_output`：公开发布含该来源或其派生内容的成片；
- `asset_redistribution`：把来源文件或可复用资产作为包、模板或素材交付给他人。

缺少键、缺少 `permissions` 或旧版来源记录均按 `unknown`。四项之间不得互相推导。许可证名称、`commercial_use`、署名要求、下载来源或文件完整性都不能替代这些范围的明确声明。

### D2：本地草稿使用与公开权利分离

在 SourceManifest 未被 `blocked` / `archived` 且 `project_draft_use` 未明确 `denied` 时，创作者可以把来源关联到当前项目作为草稿或内部预览；系统必须显示来源权利状态。`unknown`、`restricted` 或未验证的来源不能因关联成功而变成已授权素材，不能直接用于跨项目资产或公开交付。

### D3：权利门禁采用保守且可解释的判断

跨项目复用、公开成片和资产再分发必须同时满足：对应权限显式为 `allowed`，SourceManifest `rights.status` 为 `verified`，来源记录有效且未阻断。公开商业发布还必须有 `commercial_use=true`。未满足时返回明确的 scope、来源引用和 blocker；不把 `unknown` 改写成 `denied`，也不把 license 字符串当作授权证据。

### D4：血缘跟随素材进入下游对象

- 候选在保存时记录 `source_manifest_refs`；提升时以这些引用为准，逐个检查 `cross_project_reuse`。提升请求中的 license 只声明新资产采用的许可，不能覆盖来源许可。
- AssetAnchor 的 `approved` / `locked` 只表示当前 CreativePackage 内的连续性决定，不隐含跨项目复用资格。锚点引用的来源台账必须有效；锚点是否可对外复用仍由来源权限检查决定。
- Asset Pack 的每个引用外部来源的资源记录 `source_manifest_refs`；打包前逐项检查 `asset_redistribution`。包级 license 不能覆盖资源级限制。
- Timeline 增加只读公开权利检查；检查实时加载的 SourceManifest，不信任 Timeline 里复制的 rights 字段。发布意图必须明确为 `public_noncommercial` 或 `public_commercial`，后者另外检查 `commercial_use`。
- Timeline 导出的派生 Take 在 `generation_manifest.source_manifest_refs` 中保留全部父来源；再次进入 Timeline 时写入媒体的 `source_manifest_refs`，导出结果也返回该列表供后续候选使用。兼容历史单引用 `source_manifest_ref`，但任何来源型派生对象的权利检查都逐条读取 SourceManifest。

### D5：输出与发布分开

本地渲染、样片和内部 QA 仍可服务于当前项目，不等于获得公开发布权。时间线导出 MP4 不自动代表已发布；公开权利检查是独立门禁，实际发布仍需创作者确认。任何接入平台发布的能力也必须调用该检查并保留结果。

## 不变量

1. 缺失权限始终为 `unknown`，不得根据其他字段推断。
2. 来源许可、文件完整性、商用、署名和用途范围是独立事实。
3. 稿件内草稿关联不改变 SourceManifest 权限，也不自动提升锚点或资产状态。
4. 派生资产保留全部来源引用；有任一来源不满足目标 scope 即阻断该目标操作。
5. 仅本地用户确认的创作主张不能伪装成已验证来源许可。
6. 对既有清单采用向后兼容读取；缺少新字段不会破坏本地草稿和既有文件，但会阻断依赖许可的下游操作。

## 后果

- 本地创作不因权限信息尚缺而中断，同时稿件内使用与对外利用有清楚边界。
- 资产沉淀需要保存来源血缘，候选提升和打包增加权利检查步骤。
- 既有 SourceManifest 可继续读取；若要跨项目、公开或再分发，必须补充并核实对应权限。
- 当前系统没有自动发布行为；本 ADR 定义的是发布前检查契约，不声称替代法律审查。
