# ADR-0001：多模式视频生产与资产复利架构

- 状态：Accepted
- 日期：2026-10-25
- 决策级别：架构绑定
- 决策范围：`himind-media-studio` 的工作流家族、创意开发、生产契约、质量门禁、能力插件与资产沉淀
- 实现状态：部分实现；本文作为后续实现与评审门禁
- 替代：无
- 相关文档：
  - [generator-direction.md](../generator-direction.md)
  - [generator-implementation-architecture.md](../generator-implementation-architecture.md)
  - [creative-development.md](../creative-development.md)
  - [story-video-architecture.md](../story-video-architecture.md)
  - [ultimate-media-architecture-implementation.md](../ultimate-media-architecture-implementation.md)
  - [创意与脚本阶段审查（2026-10-25）](../creative-script-stage-review-2026-10-25.md)
  - [参考视频风格迁移架构](../reference-video-style-transfer-architecture.md)

## 1. 背景

产品目标已经明确为两条同时成立的要求：

1. 具备覆盖主流视频类型的广泛工作流生成能力；
2. 具备创意空间，并能让成功创作沉淀为下一次可调用的资产；
3. 能从已有视频中提取可迁移风格，并在原创内容上重建。

只做结构化数据视频，会限制创意上限和主流覆盖面；只为每个题材复制一套自由流程，则会形成不可维护的功能孤岛，也无法形成资产复利。

因此不能用“模板化程度”判断架构是否先进，也不能用“工作流或工具数量”判断竞争力。架构必须同时支持：

- 广覆盖；
- 高创意；
- 可复现；
- 可审计；
- 可沉淀；
- 可独立扩展。

## 2. 决策摘要

采用“统一生产外壳、多档创作自由度、分层质量契约、机械沉淀通道”的架构。

```text
多工作流家族
  × Deterministic / Hybrid / Atelier 三档生产模式
  × 参考视频拆解 / StyleProfile
  × 统一 ProductionRecord
  × 通用门禁 + 类型门禁
  → Candidate
  → 可复用资产
```

核心判断：

> 统一项目、素材、时间线、生成记录、质量与交付契约；不统一每个类型的创作方法和执行细节。

## 3. 绑定决策

### D1：广度按 Workflow Family 组织，不按模型或 Provider 组织

用户可见的广度由 Workflow Family 承载。每个家族可以包含多个预设，但同一家族的素材、音频、字幕、时间线、质量与渲染能力必须复用。

首批目标家族至少包括：

1. 数据解释、排行榜、地图与路线；
2. 品牌宣传与产品发布；
3. 动态图形、代码动画与实验视觉；
4. 故事视频、短剧与动画；
5. 纪录片、真实素材混剪与 B-roll；
6. 数字人、口播与讲解；
7. 长转短、高光切片与内容再利用；
8. 播客与长视频再利用；
9. 本地化、配音与多语言；
10. 屏幕演示、教程与产品操作。

每个 Workflow Family 必须声明：

- 输入类型与适用场景；
- 支持的创作模式；
- 阶段图与人工审批点；
- 所需能力与 Provider 质量等级；
- 通用门禁与类型门禁；
- 失败降级链；
- 成本与时延预估；
- 输出规格；
- 成功后允许沉淀的资产类型。

禁止：

- 按 Provider 复制工作流；
- 用单个题材模板冒充一个工作流家族；
- 在没有质量配置和降级链的情况下新增工作流。

### D2：所有工作流使用三档生产模式之一

#### Deterministic

适用于数据、地图、路线、排行、流程、比例、品牌版式等可结构化内容。

要求：

- Recipe / Shot / Contract / Golden Sample 强约束；
- 同输入可确定性重放；
- 内容级 QA 可阻断交付。

#### Hybrid

适用于故事、宣传片、科普、AI 镜头 + 程序化包装等内容。

要求：

- 叙事、分镜、时间线和资产可结构化；
- 镜头允许 AI 图片、AI 视频、库存素材与程序化镜头混合；
- 必须记录 Provider、模型、Prompt、Seed、参考资产、许可证、成本和 QA；
- 必须有失败回退链。

#### Atelier

适用于动态字体、GSAP/HTML、Three.js、实验视觉、电影感剪辑等自由创作。

要求：

- 允许 AI 编写代码、生成素材并组织时间线；
- 必须进入统一项目、审查、反馈、渲染和产物体系；
- 成功后可以反向提炼 Style、Technique、Shot 或 Workflow Preset；
- 自由创作不等于绕过生产记录与许可证检查。

### D3：三档模式共享同一个 Production Envelope

所有持久化创作都必须具备统一外壳。外壳字段可以在后续 schema 中细化，但语义不可缺失：

- `project_id` / `creative_id` / `revision`；
- `workflow_family` 与 `production_mode`；
- `CreativePackage` 或等价的创意决策记录；
- `ProductionRecord`；
- `Shot[]` / `Sequence[]` / `Timeline`；
- `AssetManifest`；
- `GenerationManifest`；
- `QAReport`；
- `Approval[]`；
- `Deliverable[]`；
- `CostSnapshot`；
- `Lineage`。

统一的外壳用于追踪、复用和治理；Differentiated 的内部契约用于保留各题材的创作自由。

### D4：创意开发是一等阶段，不是单次 Prompt

从开放主题开始的生产必须先完成创意决策，再进入可渲染计划。

标准创意开发链路：

```text
Brief
→ Insight / Evidence
→ 2-3 个差异化 Direction
→ Direction 选择与理由
→ Treatment
→ Hook 方案
→ Beat Sheet / Script
→ Creative Review / Table Read
→ Storyboard
→ Sample / Animatic
→ 用户批准
→ Materialize
```

创意阶段至少需要持久化：

- 受众洞察与单一定位主张；
- 多个方向及其差异、风险和取舍；
- 选定方向的理由；
- Script / Beat 的叙事功能、证据引用与情绪变化；
- Hook 变体；
- 创意审查结论；
- 用户与 AI 的创意反馈；
- 批准的是哪个 revision。

禁止把“生成了三个方向”的一次性对话当作已实现创意机制。方向和选择必须成为可追踪数据。

### D5：质量门禁分为通用门禁与类型门禁

通用门禁至少包括：

- 可渲染与交付规格；
- 素材存在、引用完整、路径边界合法；
- 音频、字幕、画幅、时长；
- 许可证、来源与商用标记；
- 生成记录与血缘完整；
- 渲染确定性或明确的非确定性类型声明；
- 项目、审批与产物可追溯。

类型门禁按 Workflow Family 配置，例如：

- 数据类：契约、口径、来源、标签碰撞、路线合法性；
- 品牌类：品牌资产、字体、安全区、CTA；
- 故事类：角色连续性、场景连续性、口型与音画同步；
- 纪录片类：素材出处、事实核验、引用与版权；
- Atelier：代码可执行、依赖锁定、资源缺失与视觉缺陷。

创意质量使用审查清单和 AI 评审作为决策辅助，但不得把审美评分伪装成客观硬门禁。事实、法律、品牌与交付红线可以硬阻断；原创性、情绪、吸引力和审美判断必须保留人工决策权。

### D6：资产沉淀从成功生产中机械产生

标准链路：

```text
ProductionRecord
→ Candidate
→ Contract / Golden / QA / License 完整
→ 真实复用或人工批准
→ 提升为正式资产
→ 带版本与评价
```

允许沉淀的资产类型：

- Workflow Preset；
- Shot；
- Technique；
- Style Pack；
- Contract；
- Golden Sample；
- QA Rule；
- Script Pattern / Story Pack；
- Character / Location / Voice / Music / SFX Asset Pack。

禁止：

- 把一次未验证的 AI 输出直接变成默认能力；
- 覆盖既有版本；
- 只保存成片、不保存生成依据与适用边界；
- 沉淀没有许可证或来源不明的资产。

### D7：Provider 做 Adapter，能力按领域拆插件

Provider、模型和质量路由属于执行适配层，不属于工作流层。

插件边界继续遵守：

- 一个 Capability ID 只有一个 Owner；
- 不按模型拆插件；
- 生成、理解、音频、视觉、发布和渲染器按稳定领域拆分；
- 跨插件调用经过显式白名单、权限和审批；
- 长任务必须 Job 化，支持取消、超时、重试与成本上限。

### D8：开放创作与锁定执行分离

规划阶段允许：

- 多方向发散；
- 参考视频拆解；
- 风格与技法组合；
- 自由代码与实验视觉；
- Provider 与成本方案比较。

进入正式生产后必须锁定：

- 选定 Direction；
- CreativePackage revision；
- Recipe / Timeline；
- Provider 路由或允许范围；
- 资产版本；
- 质量配置；
- 成本上限；
- 审批记录。

任何锁定后的静默替换都视为架构违规。

### D9：许可证和商业边界是架构约束

开源项目只作为架构、交互和能力研究参考；未经许可证审查不得复制其代码、资产或提示词资产。

所有生成资产需记录：

- 来源与 Provider；
- 模型与版本；
- 商用标记；
- 许可证与 URL；
- 参考资产；
- 是否涉及肖像、声音或第三方内容；
- QA 与人工批准。

### D10：已有视频的风格迁移必须拆成“分析—画像—重建—原创性审查”

系统必须支持从用户提供的已有视频中提取可迁移风格，并应用到新主题、新脚本和新素材，但“模仿风格”不等于复制原片。

参考视频能力必须完整落在以下链路：

```text
参考视频
→ 视频探测与切片
→ 画面 / 文字 / 语音 / 音乐 / 节奏分析
→ ReferenceVideoAnalysis
→ StyleProfile
→ 新内容 Brief / Script
→ StyleTransferPlan
→ 样帧 / Animatic
→ 风格保真 + 内容相似 + 身份相似审查
→ 正式生产
```

`StyleProfile` 至少覆盖：

- 色彩、对比、纹理与字体倾向；
- 构图、镜头语法、运动语言与转场；
- 剪辑频率、字幕节奏、信息密度与节拍；
- 旁白气质、音乐氛围、BPM、音效密度与响度；
- Hook、揭示顺序、张力曲线和 Payoff 类型。

每个风格维度必须带证据时间点、置信度、可迁移性、当前渲染实现方式和权利风险。

风格迁移必须分别计算：

- 风格保真度；
- 内容相似度；
- 品牌 / 人物 / 角色 / 声音等可识别身份相似度。

禁止把三者合并成一个“像不像”分数，也禁止把高内容相似度包装成风格迁移成功。

未经授权不得复用原视频的画面、音乐、字体文件、角色、品牌标识、人物肖像或逐段剪辑序列。原始参考视频不得自动进入资产库。

完整实现契约见 [参考视频风格迁移架构](../reference-video-style-transfer-architecture.md)。

## 4. 架构不变量

以下规则不可被单个 Skill、Workflow 或 Provider 绕过：

1. 所有持久化生产都有 ProductionRecord 与血缘。
2. AI 可以提出方案，但不能自动批准自己的创意或最终交付。
3. 没有质量配置的 Workflow Family 不得进入正式生产。
4. 没有许可证与来源的资产不得进入商业交付。
5. 同一输入在 Deterministic 模式下必须可复现。
6. Hybrid / Atelier 可以不保证像素级复现，但必须保证生成记录可追溯。
7. Candidate 不经过验证和批准不得成为默认能力。
8. Provider 变更不能改变 CreativePackage、Timeline 和交付契约。
9. 真实数据、事实声明和来源不得由渲染器隐式编造。
10. 修改本 ADR 的绑定决策必须新增 ADR，不得只改 Skill 文案。
11. 参考视频驱动的生产必须产出 ReferenceVideoAnalysis、StyleProfile 和 OriginalityReport。
12. 风格相似、内容相似和可识别身份相似必须分别评估。
13. 未经权利确认与人工批准的参考素材不得进入商业交付或资产库。

## 5. 非目标

本 ADR 不承诺：

- 在第一阶段做完整专业 NLE；
- 所有 AI 视频工作流都像素级确定；
- 为一个题材预先设计所有镜头；
- 自动发布、自动花钱或自动批准；
- 复制 OpenMontage 的代码、工具数量或目录结构；
- 用单一评分模型替代人的创意判断；
- 逐帧或逐镜头复制参考视频；
- 在未经授权时复刻品牌、人物、声音、音乐或独特角色；
- 把“风格保真”当成“内容可以照搬”。

## 6. 后果

### 正面

- 广度可以持续增加，但不会形成互不兼容的工作流孤岛；
- 创意类内容与确定性内容可以共享项目、素材、时间线和交付体系；
- 成功生产可以沉淀为可验证资产，而非只是保存成片；
- 插件和 Provider 可以独立替换；
- 商业、权限、成本和许可证可以统一审计；
- 参考视频可以转成可解释、可复用、可审查的风格资产。

### 成本

- 每个工作流家族必须维护 Manifest、质量配置和降级链；
- 创意阶段需要持久化多方向、取舍与审查记录；
- Hybrid / Atelier 的复现只能做到记录可追溯，不能承诺完全确定性；
- 结构更完整，早期开发速度会慢于纯 Prompt 工具；
- 需要真实 Benchmark 才能证明“同等广度下质量更好、复用更快”。

## 7. 实施顺序

### P0：统一契约

1. 新增 WorkflowManifest 与 ProductionRecord 契约；
2. 把 CreativePackage 升级为可持久化方向、脚本审查和选择理由的 v2；
3. 定义通用 QA Profile 与类型 QA Profile；
4. 建立 GenerationManifest / License / Cost / Lineage 的统一字段；
5. 建立覆盖矩阵与 10 个家族的 Benchmark Brief。

### P1：补齐主流覆盖

优先补当前短板：

1. 参考视频探测、切片和 StyleProfile v1；
2. 真实素材、纪录片与 B-roll；
3. 长转短与高光切片；
4. 数字人与口播；
5. 多语言配音；
6. 播客再利用；
7. 屏幕演示与教程。

### P2：创意机制

1. 多参考视频融合与自动 StyleTransferPlan；
2. 2-3 个方向与差异检查；
3. Hook Lab 与 Table Read；
4. 创意审查 Rubric；
5. 方向 / 脚本分支与选择理由；
6. 样帧、Animatic 和小样确认。

### P3：资产复利

1. Candidate 自动验证；
2. 资产提升与版本评价；
3. Script Pattern / Story Pack；
4. 系列化批量生产；
5. 复用率、失败率和成本遥测；
6. 市场、私有分发与治理。

## 8. 验收标准

架构只有在以下条件成立时才算落地：

- 至少 10 个主流 Workflow Family 有 Manifest 和基准 Brief；
- 同一 CreativePackage 可以选择并记录一个 Direction，未被选方向仍可追踪；
- 至少一个 Deterministic、一个 Hybrid、一个 Atelier 工作流共用 ProductionRecord 与交付链路；
- 每类工作流都有通用门禁和类型门禁；
- 至少两个不同工作流能复用同一 Shot / Style / Technique；
- Candidate 提升必须带 Contract、Golden、QA、许可证和批准；
- 同一 Deterministic Recipe 重复渲染通过确定性检查；
- Hybrid / Atelier 产物可追溯到 Provider、模型、Prompt、Seed、资产和成本；
- 对外比较使用统一 Benchmark，而不是只比较模板或工具数量；
- 至少一个工作流能完成“参考视频 → StyleProfile → 不同主题的原创样片”；
- 风格保真、内容相似和身份相似分别出具报告；
- 同一参考视频与同一分析器版本产生可重复的 StyleProfile；
- 至少一个 StyleProfile 能复用于第二个不同主题的视频。

## 9. 变更控制

本 ADR 中 D1-D10 与“架构不变量”属于绑定决策。

后续如需：

- 取消三档生产模式；
- 让 Provider 进入工作流主标识；
- 允许未经验证资产自动成为默认能力；
- 取消创意方向与选择记录；
- 放宽许可证、生成记录或人工审批要求；

必须新增 ADR 说明背景、替代范围、迁移方案和风险，不得通过实现细节静默改变。
