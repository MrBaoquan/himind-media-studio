# 创意与脚本阶段审查（2026-10-25）

> 状态：审查结论 + 机制提案，尚未实现
> 范围：`CreativePackage`、`video-director`、`video-creator`、创意台脚本/分镜表达
> 约束：[ADR-0001：多模式视频生产与资产复利架构](adr/0001-multi-mode-production-and-asset-compounding.md)
> 参考视频能力：[参考视频风格迁移架构](reference-video-style-transfer-architecture.md)

## 一、结论

当前创意/脚本阶段是**可承载生产的中等成熟度**，但还不是成熟的“创意开发系统”。

更准确地说：

- **生产编排**：成熟度较高。Brief、Research、Script、Storyboard、Production、revision、审批和 materialize 已经形成可执行链路。
- **创意表达**：偏早期。系统能“记录一份脚本”，但还不能稳定帮助创作者“发展一个有洞察、有张力、有取舍的创意”。
- **创意审查**：不足。当前校验主要检查结构、引用和时长，不判断方向是否同质、脚本是否成立、钩子是否有承诺、情绪是否有推进。
- **创意复用**：不足。成功方向、脚本结构、钩子模式和叙事判断还没有成为一级资产。

可以用一句话概括：

> **现在的 CreativePackage 更像一张制作单，而不是一个创意工作室。**

这不意味着应推翻现有架构。现有 `CreativePackage → Plan / Recipe → Timeline → QA` 方向是正确的；缺的是在 CreativePackage 内补齐“创意决策层”和“脚本发展层”。

## 二、审查证据

### 2.1 Brief 是合格的需求单，但不是创意策略

当前 `brief` 已包含目标、受众、平台、时长、语气、约束、成功标准和来源，适合生产管理。

但它缺少创意开发必须回答的问题：

- 这次内容要改变观众的什么认知或行为？
- 观众当前的误解、欲望、阻力是什么？
- 唯一的中心主张是什么？
- 为什么由这个产品、品牌或讲述者来说？
- 哪些表达必须避免？
- 什么才算“观众看懂了、被说服了、愿意行动”？

`success_criteria` 已经是一个入口，但目前没有对应的创意审查与结果验收机制。

### 2.2 Research 能证明事实，却缺少“从证据到洞察”的桥

当前 `research` 有 `claims`、`sources`、`evidence_refs`、`confidence` 和 `uncertainties`，在事实型内容上是扎实的。

不足在于：

- 没有从多条 claim 汇总出 `insight`；
- 没有标记“最反直觉、最有传播力、最值得被视觉化”的事实；
- 没有把事实映射到脚本 beat 和镜头；
- 没有区分“正确但不吸引人”和“正确且值得讲”；
- `uncertainties` 不会自动转成脚本风险或审查问题。

结果可能是：所有事实都对，但视频没有中心观点，只是在依次播报资料。

### 2.3 “出 3 个方向”目前只是一次对话提示，不是可用机制

创意台的快捷动作包含“出 3 个方向”，要求每个方向给出：

- 一句话钩子；
- 核心反直觉点；
- 视觉母题；
- 风险。

这是一个好的起点，但目前没有：

- 持久化方向数据；
- 强制三个方向在核心洞察上不同；
- 方向评分与取舍；
- 被选方向到脚本/分镜的血缘；
- 被拒绝方向的保留与原因；
- 方向与用户偏好的长期记忆。

如果三个方向只是同一观点换三种包装，系统无法识别；用户也看不到“为什么选这个而不是那个”。

### 2.4 Script 是 Beat List，不是完整脚本

当前 `script` 支持 `logline`、`structure` 和 `beats[]`。每个 beat 可写：

- `purpose`；
- `duration_seconds`；
- `narration`；
- `on_screen_text`；
- `visual_intent`；
- `data_refs`。

这足以驱动旁白、字幕和分镜，但不是成熟的脚本表达。主要缺少：

- premise、promise、中心主张；
- 观众视角与讲述者人格；
- 冲突、信息缺口、悬念与回收；
- 情绪起点、转折和终点；
- 每个 beat 的“新信息”和“变化”；
- 事实 claim 的显式引用；
- 画面 payoff；
- CTA 或最终行动的铺垫；
- Hook 备选与选择理由；
- 一页 Treatment。

Schema 只强制 beat 有 `id` 和 `duration_seconds`；校验只要求 `narration` 或 `on_screen_text` 至少有一个。因此一个无因果、无推进、无情绪的镜头清单，也可以通过结构校验。

### 2.5 Creative Review 还没有真正存在

`creative.validate` 当前主要做：

- 必填字段；
- ID 与引用完整性；
- 来源引用；
- 角色/场景/资产引用；
- beat 与 shot 的数量和总时长；
- Style Pack / Template 是否存在。

这些是必要的“可生产性检查”，但不是“创意审查”。

当前缺少：

- 方向和脚本的差异化检查；
- 目标受众是否看得懂；
- 开场是否在前 2-3 秒建立问题或承诺；
- 每个 beat 是否推进认知或情绪；
- 事实是否支撑主张；
- 视觉是否真的能表达脚本；
- 平台节奏和品牌调性是否匹配；
- 结尾是否兑现开场承诺。

### 2.6 审批存在，但批准的不是“创意决定”

现有 revision、审批和 materialize 约束很扎实：批准只对当前 revision 生效，修改会清除批准。

但目前用户主要批准的是“数据完整、结构合法的一份制作包”，还缺少以下不可替代的决定：

- 选哪一个创意方向；
- 认可哪一个 Hook；
- 认可哪一版 Treatment / 脚本；
- 为什么接受当前取舍；
- 哪些风险被明确承担。

### 2.7 UI 已经提供了入口，但表达层级还不够

创意台目前有 Brief、故事、角色、场景、研究、脚本、分镜、资产、制作等页签，也提供“出 3 个方向”“写 45 秒脚本”“拆分镜”等快捷动作。

这证明入口和操作面已经存在。成熟度缺口主要在：

- 方向卡片没有成为结构化对象；
- 脚本页仍是字段编辑，不是 Beat Sheet / Treatment / Table Read；
- 没有方向对比、Hook 对比、证据追踪和创意审查面板；
- 没有“某个方向/beat 为什么不成立”的结构化反馈。

### 2.8 测试只覆盖生命周期，不覆盖创意语义

现有测试主要覆盖 CreativePackage 生命周期、materialize 和旧包默认值。没有测试：

- 三个方向是否真的不同；
- beat 是否有因果推进；
- Hook 是否兑现；
- claim 是否被脚本引用；
- 选中方向是否进入下游；
- 被拒绝方向是否保留原因。

这也是为什么“创意机制”目前容易停留在 Skill 文案，而没有成为系统约束。

## 三、表达成熟度评级

| 维度 | 当前评级 | 判断 |
| --- | --- | --- |
| Brief 需求表达 | B | 字段完整，缺创意策略 |
| Research 事实表达 | B+ | 来源和 claim 扎实，缺洞察综合 |
| Direction 方向表达 | C- | 有提示词，无持久化与选择机制 |
| Script 脚本表达 | C | 是 beat list，不是完整脚本发展 |
| Storyboard 分镜表达 | B | 镜头字段丰富，依赖脚本质量 |
| Creative Review | D | 基本没有创意审查 |
| Revision / Approval | A- | 现有机制很强 |
| Creative Reuse | D | 尚未沉淀方向、脚本模式和判断 |

**综合判断：生产骨架 B，创意机制 C。**

## 四、推荐的创意开发机制

建议采用“双钻 + 多角色审查 + 可追踪决策”的机制。

```text
Discover         Define             Develop                 Deliver
Brief            洞察 / 主张         Treatment / Hook         Sample
Research         Direction Lock     Beat Sheet / Storyboard  Approval
Reference        Creative Brief     Table Read / Review      Materialize
```

### 机制 1：先洞察，后文案

在任何脚本之前，先形成一页 Creative Brief：

- Audience Insight：观众现在怎么想；
- Tension：为什么现有认知不够；
- Single-minded Proposition：只让观众记住什么；
- Promise：看完能得到什么；
- Proof：凭什么相信；
- Desired Response：希望观众做什么；
- Tone / Persona：谁在讲，用什么语气；
- Must include / Must avoid。

这一步不追求漂亮句子，而追求“只能这样讲”的中心判断。

### 机制 2：三 Territory 规则

开放式创意需求至少生成三个方向，但必须按“核心洞察和叙事策略”区分，而不是按配色、字体或镜头风格区分。

每个 Direction 至少包含：

```text
id
title
audience_insight
single_minded_proposition
narrative_strategy
hook
promise
tension
emotional_arc
visual_motif
evidence_refs
differentiator
risks
estimated_cost
status: proposed | selected | rejected
selection_reason
```

系统应做差异检查：

- 三个方向是否共享同一句中心主张；
- 是否只是同一结构换视觉；
- 是否有一个方向明显更依赖无法获得的素材或数据；
- 是否有一个方向违反品牌、事实或版权边界。

“三个方向”不是为了显得有创意，而是为了让取舍可见。

### 机制 3：Treatment 先于 Beat Sheet

进入脚本前先写一页 Treatment：

- 开场如何建立问题；
- 中段怎样增加信息与张力；
- 哪个事实或画面构成转折；
- 结尾如何兑现承诺；
- 观众看完会记住哪一句话；
- 哪些内容明确不讲。

Treatment 通过后再拆 6-12 个 beat。这样可以避免“每句都正确，但整体没有因果”。

### 机制 4：Hook Lab

每个方向至少提供 5 个 Hook 备选，并标注类型：

- 反直觉问题；
- 风险或损失；
- 视觉冲击；
- 强对比；
- 冷开场故事；
- 具体数字；
- 误解纠偏；
- 直接收益。

Hook 评审至少回答：

- 前 2 秒建立的是什么问题？
- 观众为什么继续看？
- 承诺是否在结尾兑现？
- 是否与平台和受众匹配？
- 是否涉嫌标题党或事实夸大？

用户选中的 Hook 必须进入脚本，而不是另写一份文案。

### 机制 5：Beat 必须有变化

建议扩展 beat 语义，每个 beat 至少表达：

```text
id
function: hook | context | tension | mechanism | proof | twist | payoff | cta
duration_seconds
narration
on_screen_text
visual_intent
claim_refs
new_information
emotion_before
emotion_after
information_gap
visual_payoff
transition_to_next
```

判断一个 beat 是否成立：

- 它是否带来新信息、新问题或情绪变化？
- 删除它后，故事是否仍然成立？
- 它是否兑现上一拍建立的期待？
- 它是否能被画面表达，而不只是旁白解释？
- 它引用的 claim 是否存在且已核验？

如果一个 beat 既不推进认知，也不推进情绪，它应被删除或合并。

### 机制 6：Table Read / Red Team

脚本完成后进行一次结构化“读稿会”，至少使用四个审查角色：

1. **目标观众**：是否能复述中心观点，哪里听不懂，哪里想划走；
2. **怀疑者**：哪些事实、数字、因果链或 CTA 不可信；
3. **制片人**：需要哪些素材、模型、预算和时间，最可能在哪一步失败；
4. **品牌守护者**：语气、审美、法律与品牌一致性是否成立。

这不是让一个模型给自己打分，而是让不同目标产生冲突，再由人做取舍。

### 机制 7：Creative Review Rubric

建议从以下维度审查，而不是只看“好不好”：

| 维度 | 问题 |
| --- | --- |
| Hook | 前 2 秒是否建立问题、承诺或张力 |
| Clarity | 观众能否用一句话复述中心观点 |
| Relevance | 是否回应目标受众的真实问题 |
| Novelty | 是否有新角度、反直觉点或独特表达 |
| Evidence | 关键主张是否有事实和来源支撑 |
| Emotion | 情绪是否有起点、推进和落点 |
| Visualizability | 脚本是否能被画面实现，而不是全程解释 |
| Pacing | 是否每 3-5 秒有新信息或视觉变化 |
| Brand / Platform Fit | 是否符合品牌语气和平台习惯 |
| Payoff / CTA | 是否兑现开头承诺并给出下一步 |

审查结果分为：

- `blocker`：事实错误、法律风险、品牌红线、无法实现；
- `risk`：可能影响理解、留存或成本；
- `opportunity`：可提升创意上限的建议；
- `accepted_risk`：用户明确接受的风险。

审美、原创性和情绪判断不能伪装成自动硬门禁；事实、版权、品牌红线与交付规格可以硬阻断。

### 机制 8：Evidence → Beat → Shot 追踪

每个关键 claim 必须能追踪到：

```text
research.claims[]
→ script.beats[].claim_refs[]
→ storyboard.shots[].claim_refs[]
→ 画面文字 / 旁白
```

这样可以问三个问题：

- 这句话的证据是什么？
- 这个证据为什么值得占据一个 beat？
- 这个 beat 在画面上如何被看见，而不是只被听见？

### 机制 9：参考拆解而不是参考复制

参考视频拆解应拆成两层：

- 可迁移的语法：Hook 类型、信息节奏、镜头功能、转场逻辑、视觉母题；
- 不可迁移的表面：原片文案、独特画面、品牌标识、音乐、角色设计。

拆解输出应包含：

```text
reference_analysis
├─ observed_structure
├─ hook_type
├─ pacing_curve
├─ visual_motifs
├─ transferable_patterns
├─ non_transferable_elements
├─ originality_risks
└─ source_evidence
```

这样能吸收优秀作品的创作方法，而不是复制作品。

完整实现契约见 [参考视频风格迁移架构](reference-video-style-transfer-architecture.md)。

### 机制 10：把创意成果也变成资产

成功的不只是成片，还包括：

- 被验证有效的 Direction；
- Hook Pattern；
- Script Pattern；
- Beat Structure；
- Creative Review Rule；
- Reference Analysis Pattern；
- Audience Insight。

这些应在多次使用或人工批准后沉淀为：

- `ScriptPatternAsset`；
- `StoryPackAsset`；
- `CreativePlaybookAsset`；
- `NarrativeRuleAsset`。

这比只沉淀 Style Pack 更接近“创意能力”。

## 五、CreativePackage v2 建议

建议在不推翻现有结构的前提下增加以下 section：

```text
creative_brief
├─ audience_insight
├─ tension
├─ single_minded_proposition
├─ promise
├─ proof
├─ desired_response
└─ must_include / must_avoid

directions[]
├─ strategy
├─ hook
├─ emotional_arc
├─ visual_motif
├─ evidence_refs
├─ risks
└─ status / selection_reason

selected_direction_id

treatment
├─ premise
├─ opening
├─ escalation
├─ turn
├─ payoff
├─ cta
└─ omitted

script
├─ hook_variants[]
├─ beats[]
├─ script_review
├─ table_read
└─ evidence_map

creative_feedback[]
├─ target_type: direction | script | beat | storyboard
├─ target_id
├─ author
├─ finding
├─ severity
└─ resolution

outcome
├─ approved_revision
├─ publish_status
├─ audience_feedback
└─ reusable_patterns
```

最低限度先做四件事：

1. `directions[]` 持久化；
2. `selected_direction_id` + 选择理由；
3. `script.treatment`；
4. `script_review` 与 `creative_feedback`。

## 六、分层门禁

### G0：Brief Ready

- 受众、目标、期望反应、约束明确；
- 事实型内容声明 research mode；
- 不明确时允许继续探索，但不能材料化。

### G1：Direction Locked

- 至少两个方向，建议三个；
- 方向之间核心洞察或叙事策略不同；
- 选择理由已被记录；
- 被拒方向保留原因。

### G2：Script Ready

- 有 Hook、Promise、Escalation、Payoff；
- 每个 beat 有 function 和 duration；
- 关键 claim 有 evidence_refs；
- 脚本总时长在 Brief 容差内；
- Table Read 和 Creative Review 已完成；
- blocker 为 0。

### G3：Storyboard Ready

- 每个 beat 至少有 shot 覆盖；
- 每个 shot 有 beat_id 和视觉意图；
- 画面可以实际生成或制作；
- 不存在无法兑现的视觉承诺。

### G4：Sample Approved

- 样帧、Animatic 或小样已看；
- 风格、音色、节奏和品牌调性确认；
- 选定的创意方向没有被静默替换。

## 七、落地优先级

### P0：先让创意决策可见

1. 在 CreativePackage schema 中加入 `directions`、`selected_direction_id`、`selection_reason`；
2. 脚本加入 `treatment`；
3. 加入 `script_review` 与 `creative_feedback` 的结构；
4. 更新 `video-director`：先洞察、再方向、再 Treatment、再 Beat；
5. 更新创意台：方向对比、Hook 对比、脚本审查摘要；
6. 为方向差异、证据追踪、时长和必填语义增加测试。

### P1：增加创作辅助机制

1. Hook Lab；
2. Table Read / Red Team；
3. 参考视频拆解；
4. Evidence → Beat → Shot 可视化；
5. 方向和脚本的 revision diff；
6. Storyboard 之前的 Animatic。

### P2：形成创意资产

1. Script Pattern / Story Pack；
2. 成功方向与 Hook 的复用；
3. 受众反馈与创意结果关联；
4. 系列内容的叙事一致性；
5. 跨项目 Creative Playbook。

## 八、最终判断

当前创意/脚本链路不是“没有机制”，而是机制集中在：

- 结构化记录；
- 事实校验；
- 时长对齐；
- 审批与 materialize。

真正缺的是：

- 创意洞察；
- 方向发散与取舍；
- Hook 承诺与兑现；
- 情绪和因果推进；
- 创意评审；
- 脚本资产化。

推荐的下一步不是继续增加模板，而是先把 **Direction、Treatment、Script Review 和 Creative Feedback** 四个对象落地。它们完成之后，再扩视频类型，广度才不会变成一批同质化模板。

> **广度决定能做什么，创意机制决定作品是否值得看；资产机制决定下一次是否更快。**
