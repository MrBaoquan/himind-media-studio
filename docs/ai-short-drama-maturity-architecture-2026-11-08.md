# AI 短剧创作台成熟化架构（2026-11-08）

## 结论

短剧创作能力不进入 HiMind Agent Core。`Series / Episode / Story Bible / Character Bible / 制作板 / 审片` 都是自媒体创作台的应用层对象；Agent 继续只提供通用运行时、Capability、Workflow、Artifact、Approval 和 Job。

应用层继续复用既有 `CreativePackage / Shot / Take / Timeline / ProductionRecord / AssetAnchor`，不复制一套视频生产内核。

## 分层

```text
HiMind Agent（通用底座）
  Capability / Workflow / Artifact / Approval / Job / Provider Adapter
          ↑ 通过统一能力通道
自媒体创作台（应用层）
  Series → Episode → CreativePackage
  Story Bible / Character Bible / 创意审查 / 制作板 / 分集导航
          ↓
  CreativePackage → Storyboard → Shot → Take → Timeline → QA
```

## 数据对象

### Series

应用层文档，保存跨集共用的：

- 系列标题、类型、一句话故事；
- Story Bible：主题、语气、世界规则、视觉规则、连续性规则；
- Character Bible：角色 ID、外观、服装、固定提示词、negative prompt、voice profile、参考资产、连续性键；
- Episode 索引：集号、标题、CreativePackage ID、目标时长、状态。

Series 不包含渲染执行逻辑，也不把每集正文塞进一个巨大 CreativePackage。

### Episode

Episode 指向一个独立 CreativePackage。分集沿用既有的 story、characters、scenes、script、storyboard、production、approval、links。`links.series_id / links.episode_id / links.episode_number` 提供跨集血缘。

### 制作板

制作板只做聚合，不复制状态：

- 脚本、场景、分镜、镜头、Take；
- 已采用 Take、QA 状态；
- 镜头连续性复核和重拍任务；
- 时间线/项目是否存在；
- 每集就绪度、下一阶段和阻断原因。

## 能力边界

新增能力全部位于 `com.himind.media-workbench` 应用层插件：

| 能力 | 作用 |
| --- | --- |
| `media.workbench.creative.review.run` | 规则型创意审查，检查 Hook、目标/阻力/代价、场景推进、情绪变化、方向取舍和 Treatment |
| `media.workbench.drama.series.save` | 创建/更新 Series、Story Bible、Character Bible |
| `media.workbench.drama.series.list` | 系列列表 |
| `media.workbench.drama.series.get` | Series + 制作板 |
| `media.workbench.drama.episode.create` | 创建分集 CreativePackage，可选复制角色圣经 |
| `media.workbench.drama.character.sync` | 把角色圣经同步到分集，保留声纹、参考资产和连续性键 |
| `media.workbench.drama.production.board` | 汇总分集制作状态和可恢复工作流阶段 |

这些能力不进入 Agent Core 的通用对象模型，也不成为其他媒体应用必须依赖的领域契约。

## 可恢复流程

```text
Story Bible / Character Bible
  → 创建 Episode
  → 角色圣经同步
  → 创意审查
  → 脚本/场景
  → 分镜
  → 生成并采用 Take
  → 连续性/QA
  → 时间线与成片
  → 人工审片
```

阶段由 Series/Episode 和 CreativePackage 的持久化字段推导，刷新页面或重启创作台后可从制作板恢复；不依赖一个临时前端会话。

## 成熟度口径

- 单集 60–90 秒：可承载完整创意、角色、场景、对白、分镜、Take、音频、时间线和 QA；商业发布仍依赖真实 Provider、人工审片和权利确认。
- 2–5 分钟单集：具备相同的单集对象和分场导航，但真实长片节奏、批量生成和跨镜头一致性仍需项目验证。
- 多集连续短剧：具备 Series/Episode、角色圣经、跨集连续性审计和整集制作板；是应用层能力，不宣称为 Agent 通用能力。

## 非目标

- 不在 Agent Core 中加入 `drama / episode / character_arc`；
- 不新增只服务短剧的低复用 MCP 扩展；
- 不把自动创意评分当作最终审美裁决；
- 不把开发音色、参考素材或模拟 Provider 默认为可商用发布。
