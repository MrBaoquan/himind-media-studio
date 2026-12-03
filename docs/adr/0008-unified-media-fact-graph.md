# ADR-0008：统一媒体事实图只读适配层

- 状态：Accepted
- 日期：2026-11-10
- 决策级别：应用层架构绑定
- 相关决策：[ADR-0001](0001-multi-mode-production-and-asset-compounding.md)、[ADR-0003](0003-atelier-creative-and-production-views.md)

## 背景

创作台已经有项目、CreativePackage、Storyboard/Take、Timeline、Artifact 和 ProductionRecord，但 UI、画布、时间线、审片和交付入口各自读取其中一部分。继续增加工作区时，如果没有一个明确的只读汇合面，很容易把同一镜头、Take 或交付物复制到页面状态并形成第二套事实源。

## 决策

新增 `media.workbench.media.facts`，返回 `himind.media-fact-graph.v1`。它只投影现有 owner，不新增业务存储：

| 事实 | canonical owner |
|---|---|
| MediaProject | `.himind-media/projects/<id>/project.json` |
| Asset | `CreativePackage.assets` 定义 + 项目 artifact sidecar 文件身份 |
| Shot | `CreativePackage.storyboard.shots` |
| Take | `CreativePackage.storyboard.shots[].takes` + `selected_take_id` |
| Timeline | `.himind-media/projects/<id>/timeline.json` |
| QA | `take.qa` + `ProductionRecord.qa_reports` |
| Delivery | artifact sidecar + `ProductionRecord.deliverables`，按 SHA-256 汇合，不复制文件 |

事实图只返回稳定 ID、revision、路径、SHA-256、来源引用、问题清单和模式镜头（短剧/剪辑/代码动画）。画布、Inspector、任务中心和工作区只能读取该投影或以稳定 ID 回查 owner，不得把投影写回为第二套项目、镜头、Take、QA 或交付记录。

## 一致性与漂移检查

- 镜头与 Take ID 必须唯一；`selected_take_id` 必须存在。
- 当前采用 Take 必须保留检查状态；缺失只提示，不伪造通过。
- Timeline 片段保留 `source_creative_id/source_shot_id/source_take_id/source_artifact_id`，并检查引用缺失、非当前 Take 和跨创作稿来源。
- CreativePackage 的 `timeline_take_fingerprint` 与当前采用 Take 不一致时标记 `TIMELINE_TAKE_FINGERPRINT_STALE`。
- 项目固定的 creative revision 落后于当前 revision 时标记快照提醒，不静默升级。
- ProductionRecord 交付物与 artifact 按 SHA-256 汇合；没有 artifact 文件事实时只告警，不生成副本。
- 事实图是 `read_only=true`；读取不得改变任何 revision、mtime 或文件数量。

## 非目标

- 不在 Agent Core 增加 MediaProject/Asset/Shot/Take/Timeline/QA/Delivery 领域模型。
- 不合并媒体资源库 SQLite，不复制 Provider/SMB/标签/整理逻辑。
- 不把模式镜头当成独立项目或独立数据模型；短剧、剪辑、代码动画共享同一事实图。

## 交付发布记录

`media.workbench.delivery.publish` 对已登记的渲染 artifact 必须写回同一 sidecar 的 `publications[]`，记录发布路径、目标媒体库、发布 SHA-256、时间和失败原因。发布失败时保留已完成的本地文件，并将 publication 标为 `partial`，不得谎报完整交付。

事实图按 artifact 文件的 SHA-256 汇合 artifact、publication 与 `ProductionRecord.deliverables`。发布记录是 artifact 的追加元数据，不是第三份交付文件或第二套交付状态。
