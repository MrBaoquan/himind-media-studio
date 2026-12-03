# ADR-0006：可复用资产记录与 Asset Pack 载荷边界

- 状态：Accepted
- 日期：2026-10-29
- 相关决策：[ADR-0001](0001-multi-mode-production-and-asset-compounding.md)、[ADR-0004](0004-source-rights-scopes-and-release-gates.md)

## 背景

候选晋升产出的 `reusable-asset` 保存候选变更、审批、QA、来源和权利血缘；R93 增加了按 ID/版本发现和解析。该记录不包含候选引用文件的内容，也不将 Evidence 或 Golden 路径自动变成可安装资源。与此同时，Asset Pack 已有异构资源清单、确定性 `.hmpack`、逐文件大小/SHA-256、安装和物化能力。两种对象若都被称为“资产包”，会让解析元数据被误认为文件已可复用。

## 决策

### D1：区分审批记录与文件载荷

- `reusable-asset` 是审批和血缘记录，唯一标识为 `asset_id + version`；它保存候选 ID/类型、QA、批准状态、rights basis、来源引用和摘要。
- Asset Pack (`himind.asset-pack.v1`) 是资源载荷容器；`.hmpack` 是确定性分发制品，`package.json` 对包内每个文件记录相对路径、大小和 SHA-256。
- `reusable-asset.resolve` 只解析元数据。没有关联且验证通过的 Asset Pack 时，结果必须标为 `payload_state=metadata_only`，不得声称文件已复制、安装或进入目标项目。
- 只有显式登记在 `resources[]` 中的文件属于 Asset Pack。系统不得从候选的 Evidence、Golden 或任意变更字段猜测并复制文件。

### D2：保留既有 Asset Pack 资源协议

复用、打包和安装沿用 ADR-0004 与 Asset Pack 现有契约，不新增平行 payload 格式：

1. Asset Pack `resources[].path` 相对包根目录，并拒绝越界路径。
2. `.hmpack` 打包生成有序文件清单、文件大小和 SHA-256；外部来源权利快照随包保存。
3. 来源文件进入 `.hmpack` 前，每条来源都必须对 `asset_redistribution` 明确 `allowed`。
4. 文件被复制到工作区或新项目时，目标使用范围另行检查；再分发许可不自动授予跨项目复用权。

### D3：各权限范围独立检查

- `reusable-asset.resolve` 同项目读取不要求 `cross_project_reuse`，但仍检查当前 SourceManifest 是否明确拒绝稿件使用。
- `reusable-asset.resolve` 跨项目解析同时要求资产记录及当前 SourceManifest 的 `cross_project_reuse=allowed`。
- `asset.materialize` 目前没有目标项目参数，无法证明是同项目使用；引用外部来源的资源一律按跨项目操作处理，要求当前 `cross_project_reuse=allowed`。
- `stylepack.scaffold` 创建新项目；模板引用外部来源时，必须在复制或创建项目之前检查 `cross_project_reuse=allowed`。
- `asset.pack` 的 `asset_redistribution`、跨项目使用的 `cross_project_reuse`、当前稿件的 `project_draft_use` 和公开输出的 `public_output` 互不推导。license、commercial_use 和文件完整性也不能替代这些权限。

来源台账缺失、无效、未核验、已阻断或权限为 `unknown`/`denied` 时，复制入口返回明确 blocker，且不得写入目标文件或项目记录。

### D4：摘要的信任边界

同一记录内的 SHA-256 是一致性校验，不是签名。它能发现内容变化但摘要未更新的情况，不能证明攻击者修改内容并重算摘要后的记录仍可信。需要跨组织验证来源时，必须使用带签名的 `.hmpack`/可信注册表等外部信任锚；本 ADR 不把自校验摘要描述为防伪机制。

### D5：资产载荷绑定保持显式且只读解析

- `reusable-asset.bind-payload` 必须由调用方提供工作区相对 `.hmpack` 路径、预期包 SHA-256 和所选资源 ID；不得从 Evidence、Golden 或目录内容猜测关联。
- 绑定记录作为资产版本目录下的独立 sidecar 保存，包含资产 ID/版本/摘要、Asset Pack ID/版本、包摘要、所选资源文件清单和来源台账摘要。绑定不可覆盖；替换载荷必须创建新资产版本。
- 候选晋升若声明 `contract.schema=himind.asset-pack.v1`，必须先提供符合 Asset Pack ID/version 格式的 `pack_id` 与 `version`，并在后端按该精确身份重新查询当前 Asset Pack 注册表；格式无效、资源包不存在或版本不匹配时不得写入 reusable-asset，也不得将候选标记为已晋升。其他 contract schema 与未声明 contract 的既有路径保持兼容。
- 绑定前验证 `.hmpack` 的内部清单、每个已声明文件的大小与 SHA-256、Asset Pack 身份、资源路径、资源来源及来源权利快照；所选资源来源必须与已批准资产的 SourceManifest 血缘一致。
- `reusable-asset.resolve` 每次读取绑定时重新校验 sidecar、资产摘要、包摘要、包内清单和当前 `cross_project_reuse` 权限。成功状态 `package_available` 只表示包与所选资源当前可读、摘要一致；它不表示文件已经复制、安装或进入目标项目。
- 当 `reusable-asset` 的 `contract.schema` 声明为 `himind.asset-pack.v1` 时，绑定和解析必须同时核对 `contract.pack_id`/`contract.version` 与 `.hmpack` 的 `package.json` 身份；contract 缺少身份或与包清单不一致时阻断。未声明该 contract 的既有资产继续按旧协议兼容解析。
- `package.json` 和 sidecar 的 SHA-256 都是自校验摘要，不是签名或外部信任锚；来源权限仍在每次解析时以当前 SourceManifest 为准。

### D6：已绑定资产按项目原子物化并保留使用血缘

- `reusable-asset.materialize` 必须显式指定 `project_id`、`asset_id` 和版本；执行时重新调用解析规则，校验资产批准状态、QA、绑定摘要、包内文件、来源快照及当前跨项目权利。
- 文件只写入目标项目的 `.himind-media/projects/<project_id>/reusable-assets/<asset_id>/<version>/`。只复制绑定记录所选的资源，放在 `resources/<resource_id>/` 下；不调用 profile 级 `asset.install`，也不调用可覆盖的旧 `asset.materialize`。
- 在目标目录同级 staging directory 中复制并校验全部文件、写入 `use.json`，再通过同卷目录 rename 一次提交。记录保存目标/来源项目、资产与绑定摘要、Asset Pack 身份、来源快照、权限 scope、包内文件与项目内路径及摘要。
- 已存在的目标只有在记录语义相同，且记录摘要、文件集合、大小和摘要都复核通过时才返回 `already_materialized`；内容不同、记录缺失或文件被改动均阻断且不覆盖。失败清理 staging directory，不保留半份记录。
- `reusable-asset.uses` 只读列出项目使用记录并复核落盘文件完整性。它展示历史物化事实，不构成当前权利授权；每次新的物化仍须重新校验权利。
- `use.json` 的自校验摘要用于发现意外不一致，不是签名。来源权利后来撤回会阻止新的物化，不会静默删除已有项目文件。

## 当前实现状态

- 已实现：R93 reusable-asset 元数据列表/解析、SHA-256 和 QA 检查、跨项目权限校验，并明确返回 `metadata_only`。
- 已实现：Asset Pack `.hmpack` 文件清单、确定性打包及打包时 `asset_redistribution` 检查。
- 已实现：R94 对 `asset.materialize` 和 `stylepack.scaffold` 增加当前 `cross_project_reuse` 检查，并在 blocker 时不复制/建项。
- 已实现：R95 显式绑定 reusable-asset 与工作区 `.hmpack`，并在绑定/解析时验证摘要、包内文件、所选资源、来源快照和当前跨项目权利；解析仍不复制或安装。
- 已实现：R103 对显式 `himind.asset-pack.v1` contract 在绑定和解析时校验 Pack ID/version 与 `.hmpack` 清单身份；R105 在候选晋升时预校验必需字段和格式；R109 在候选晋升写入前按精确 ID/version 重新查询 Asset Pack 注册表。缺失或不一致时阻断，未声明 contract 的旧资产保持兼容。
- 已实现：R98 新增项目级物化和使用记录查询；通过 staging + rename 提交，只复制显式绑定资源，目标冲突不覆盖，并在物化前后重验资产与来源权利。
- 未实现：候选产物的用户选取、来源路径映射和 Asset Pack 自动生成；将已验证的包物化到指定项目的创作台界面；R95 绑定能力的真实 Agent/WebView 验收。

## 后果

- 资产记录和资源包分别承担审核/追溯与文件存储/分发，调用方可根据 `payload_state` 显示准确状态。
- 现有 Asset Pack 和 `.hmpack` 可以作为文件复用的唯一底层协议；后续候选晋升必须显式生成或绑定 Asset Pack。
- 项目复制既需要目标用途授权，打包交付又需要再分发授权；任何一个范围都不能替代另一个。
- 真实来源台账必须在执行时可读；仅有包内历史权限快照而无法核对当前来源状态时，不会自动获准跨项目使用。
