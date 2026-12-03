# ADR-0007：可复用资产接入镜头的资源链接与原子写入

- 状态：Proposed
- 日期：2026-11-02
- 关联决策：[ADR-0001](0001-multi-mode-production-and-asset-compounding.md)、[ADR-0004](0004-source-rights-scopes-and-release-gates.md)、[ADR-0006](0006-reusable-asset-and-asset-pack-boundary.md)

## 1. 背景

R287 后，镜头可以直接从资产库定位可复用媒体资产，但资产库只作为发现和权利核验层，还不能把某个已批准 `reusable-asset` 的资源真正写入镜头的生成链路。现有写入能力有两个明显缺口：

1. `shot.source.link` 是把 `SourceManifest` 中的原始素材和镜头关联的专用入口；它写入 `source_asset_ids` 与 `selected_source_asset_id`，但没有对应 CreativePackage `Asset` 的类型映射、图像用途约束和可恢复写契约。
2. `reusable-asset.materialize` 承担"项目级物化"，只保证项目目录下 `use.json` 和文件摘要安全；但它没有镜头级使用契约，也没有把文件接入 `shot.takes` 或 `asset_refs` 的原子写流程。

本 ADR 明确新增第三层能力：**镜头资源链接**。它不复制或改写 `source.link` 的事实语义，也不成为第二套事实源。

## 2. 决策

### D1：分层职责

- SourceManifest 保留原始素材/权利层级。来源型资产的准确性不被本次扩展破坏；
- reusable-asset 仍是审批/QA/血缘记录；
- 可复用资产的 `use.json` 与文件在项目内是"可用性事实"；
- 新增 `shot.resource.link` 是**镜头使用事实**，负责把一个已绑定、已项目物化的资源接入指定镜头。

### D2：独立能力，不扩展 source.link

`media.workbench.shot.resource.link` 不承担 SourceManifest 的两个用途：
- 它不写入一个虚构的 `source_manifest_ref`；
- 它不篡改 `source_asset_ids`/`selected_source_asset_id`；
- 它不因资产内容 license 合规就推导更广权限；skill 上 known 场景始终走 ADR-0004。

### D3：镜头写契约

`shot.resource.link` 为每一次成功接入生成固定的 take 或 asset_refs 记录，字段包括：

- `source: reusable_asset`
- `asset_id`
- `asset_version`
- `asset_digest_sha256`
- `pack_id`
- `pack_version`
- `package_path`
- `resource_id`
- `project_use_record_sha256`
- `use_record_sha256`
- `materialized_path`
- `file_path`
- `file_sha256`
- `file_size_bytes`
- `file_kind`: image | video
- `action`: attach | detach
- `created_at`
- `confirmed_by`，为 Agent 时必须 `user_pending_confirmation`

写入规则：
- 图片资源只能写 `takes[]` 里新增 `kind=image` 条目，并更新 `generation_manifest`；
- 视频资源只能写 `takes[]` 里新增 `kind=video` 条目，不自动设置 `asset_refs[]`；
- 每次接入都登记一个不覆盖的新 take；不会 replace 已有 Take，也不清除 `selected_source_asset_id`；
- 因此当前镜头状态可以保留所有来源：生成 Take、来源素材、可复用资产 Take 全部并列可比较。
- 不直接写 `asset_refs[]`，避免把"使用记录"误当“当前选择”；
- 不改写 `selected_source_asset_id`，该字段语义仍限定 SourceManifest。

### D4：版本与文件身份

- 每次接入必须重新校验：
  - 已批准的 `reusable-asset` 状态与 QA；
  - Asset Pack contract 身份与 `.hmpack` 包清单；
  - 资源 `resource_id` 的包内 path，size、sha256；
  - 当前 `project` 与 `use.json` 的 scope、use record digest；
  - 当前文件实际大小和 SHA-256；
- 摘要 mismatch、多余/缺失文件、src missing/blocked/unknown 等任一失败必须整体拒绝；
- 失败时不得写入 take，不得修改 `asset_refs[]`，不得变 `selected_source_asset_id`，不得写 revision；
- 不得清空 last use record 或覆盖已有 use.json；
- 不得在失败时产生"半生成 Take"。

### D5：原子写与恢复

- 每次成功接入前，调用 `ensureCreativeSnapshot`；
- 失败时不写 revision。
- 成功时步骤固定为：
  1. 参数验签；
  2. 重新校验 asset、pack、use.json、文件摘要；
  3. 写入新 take；
  4. 写 CreativePackage；
  5. 可选 `asset_refs["something"]`：只在后续显式“采用该 Take”阶段通过已存在的 select 端点，避免“资源接入”替代编辑意图。
- 所有错误路径都只产生拒绝，不产生半生成 Take。

### D6：UI 阶段

UI 只暴露一条动作：**使用到当前镜头**。
仅当本地 `assetReuseReadiness=ready` 且后端 resolve 成功时显示；否则显示 blocked/review 原因。
- blocked 状态只提示原因；review 状态引导用户先核验或另行处置。
- 内容包括：资产 ID/版本/类型、资源 ID、目标镜头 ID、主线不覆盖声明、候选 Take 记录、"将生成一个候选 Take 而不是直接采用"。

### D7：审计与权限边界

- 每次接入在 creative 审计中增加：
  - `action: shot_resource_link_attempt`
  - 状态：pending / attached / rejected
  - `asset_id`、`asset_version`、`resource_id`、`use_record_sha256`、`file_sha256`
  - `result`
  - `reason`
  - `confirmed_by`
- Agent 提案时，不得直接调用写入端点；必须走提案确认链。
- Agent 提案应用端点的校验是：
  - `creative_revision` 一致；
  - 快照/画布快照未变；
  - `confirmed_by=user`；
  不得绕过 ADR-0004；unknown 一律拒绝。
- Agent 无法通过自己确认。

### D8：测试边界

Go 单测必须覆盖：
- 正常态：接入成功，生成 take，`selected_source_asset_id` 不变；
- 权限/包装/文件摘要失败：拒绝，不改稿件；
- 幂等：同一幂等键（asset_id+version+resource_id+use_record_sha256）在同镜头重复接入时返回"已存在"而非生成重复 take；
- 图像/视频资源类型不混用；
- 越界、缺失、摘要漂移、手工路径都不通过；
- 项目 use.json 与文件不一致时阻断；
- pre-update creative revision mismatch 拒绝；
- Agent 提案固定走 confirmed_by=user；
- Agent 提案拒绝后无稿件更改；
- Agent 提案通过确认链后，正常写入。

## 3. 非目标

- 不把 `shot.resource.link` 变成"自动创建候选"或绕过人工确认；
- 不把 SourceManifest 原始来源语义并入镜头使用层；
- 不要求一次性复制所有 package resources；
- 不把资产包路径或 use record digest 当作镜头使用记录；它只是文件接入的验证依赖；
- 不设计自动 `selected_take_id`；
- 不设计镜头级撤销，除非后续增加专用端点；
- 不复制或复制所有 package resources；
- 不支持音频资源接入镜头画面；
- 不设计 Agent 自动消费端点。

## 4. 非目标回顾

- ADR-0004 四权限范围仍成立；
- ADR-0006 的 record/payload/use.json 分层继续成立；
- ADR-0002 的领域写入口不变。

## 5. 实施顺序

1. ADR Proposed 状态确定边界；
2. 实现 capability + schema；
3. Go 单测覆盖 D8；
4. UI 在资产库中直接展示"使用到当前镜头"；
5. 18082 development 真实验收；
6. 另一轮把 `shot.source.link` 与 `shot.resource.link` 在 UI 以“来源素材/可复用资源”分开显示。

## 6. 风险与对策

| 风险 | 对策 |
| --- | --- |
| 把已物化文件误写为生成结果 | 明确写入 `source=reusable_asset`，显示"Held candidate"状态，UI 显式区分"接入"与“生成” |
| 回滚没有能力 | 只做拒绝式原子写入；不改 `selected_take_id` |
| 双事实源 | 不复制 use record 到 CanvasDocument，只投影识别需要 |
| 权限推导 | 读包 manifest 的 readiness 不替代后端 resolve 的 SourceManifest 权限；所有 unknown/denied 必须阻断 |
| UI 状态混杂 | 只在 readiness=ready 时显示主动作；blocked 与 review 显示清晰 |

## 7. 后果

### 正面
- 已批准可复用资产可以直接进入镜头创作，闭环补齐；
- 新 take 记录明确，不污染 SourceManifest；
- 文件、包、使用记录三层摘要重验；
- 不自动采用，编辑意图保留在用户手中。

### 成本
- 新增 capability 与 schema；
- 需要测试、验收和 release 流程；
- UI 需要处理 ready/blocked/review 分支与原因提示。

## 8. 下一步

1. 用户确认 ADR-0007；
2. 进入 D8 单测与能力实现；
3. 真实 18082 验收。

