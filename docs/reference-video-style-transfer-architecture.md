# 参考视频风格迁移架构

> 状态：已确定能力方向，尚未实现
> 上游决策：[ADR-0001 多模式视频生产与资产复利架构](adr/0001-multi-mode-production-and-asset-compounding.md)
> 日期：2026-10-25

## 一、能力定义

系统需要支持用户输入一条已有视频，从中提取可迁移的创作风格，并用在新主题、新脚本和新素材上。

这里的“模仿同样风格”不是复制原视频，而是：

> **拆解参考视频的可迁移语法，在新内容和原创资产上重建相似的生产风格。**

必须区分三层相似性：

| 层级 | 可迁移内容 | 示例 |
| --- | --- | --- |
| L1 表层风格 | 色彩、字体倾向、纹理、字幕样式、转场质感 | 暖白纸感、粗黑标题、手写字幕、胶片颗粒 |
| L2 结构风格 | 镜头节奏、剪辑频率、构图、运动、声音设计 | 每 2.5 秒切一次、中心构图、线路生长、低频鼓点 |
| L3 创作语法 | Hook 类型、信息揭示顺序、情绪曲线、Payoff 方式 | 反直觉问题开场、误解纠正、证据递进、反转收束 |

不可迁移的内容包括：

- 原始视频画面、音频和具体剪辑序列；
- 第三方音乐、音效、字体文件和素材；
- 品牌 Logo、角色、吉祥物、独特视觉标识；
- 真实人物肖像、声音和可识别身份；
- 原片逐句文案、独特台词和受保护表达；
- 会造成品牌混淆、冒充或侵权的相似性。

## 二、目标链路

```text
参考视频
  → 探测与切片
  → 画面 / 文字 / 语音 / 音乐 / 节奏分析
  → ReferenceVideoAnalysis
  → StyleProfile（带证据与置信度）
  → 新 Brief / Script / 目标内容
  → StyleTransferPlan
  → 样帧 / Animatic / 小样
  → 风格保真 + 原创性审查
  → 正式生产
  → Style Pack / Technique / Editing Grammar 资产
```

### 1. 参考视频接收

支持：

- 本地视频文件；
- 用户提供的合法视频地址；
- 用户自己的历史项目产物；
- 用户明确有权使用的参考素材。

首次接收必须记录：

- 来源；
- 文件哈希；
- 时长、分辨率、帧率、编码；
- 用户声明的使用权；
- 是否包含第三方品牌、人物、音乐或影视片段；
- 是否允许用于分析和商业创作。

不默认下载、保存或再分发第三方视频。

### 2. 结构拆解

必须把视频拆成可分析、可执行的片段：

- 场景切点；
- 镜头边界；
- 关键帧；
- OCR 文字；
- 字幕与转写；
- 旁白与音乐；
- 节拍和响度；
- 运动与构图；
- 转场；
- 信息卡片和视觉重点。

现有可复用能力包括：

- `visual.video.scenes`：场景切点；
- `visual.video.qa`：抽帧质量；
- `audio.align`：逐词时间戳；
- `audio.qa.sync`：音画同步；
- `timeline.*`：时间线结构与差异；
- `visual.image.qa`：关键帧质量。

新增能力将补上跨模态聚合和风格画像。

### 3. 风格维度

`StyleProfile` 至少描述以下维度：

```text
visual
├─ palette
├─ contrast
├─ texture
├─ typography
├─ layout_grid
├─ composition
├─ camera_grammar
├─ motion_language
└─ transition_language

editing
├─ shot_count
├─ median_shot_length
├─ cut_rhythm
├─ caption_cadence
├─ information_density
└─ beat_structure

audio
├─ voice_character
├─ music_mood
├─ bpm
├─ sfx_density
├─ loudness_curve
└─ silence_usage

narrative
├─ hook_type
├─ promise
├─ reveal_order
├─ tension_curve
├─ proof_style
└─ payoff_type
```

每个维度必须包含：

- 值或规则；
- 证据时间点；
- 置信度；
- 可迁移性判断；
- 在当前渲染器中的实现方式；
- 许可或原创性风险。

### 4. 风格画像不是滤镜配置

系统不能只返回“主色 #F1F1EF、字体像某某、切点很多”。

必须输出可执行规则：

```json
{
  "dimension": "editing.cut_rhythm",
  "observed": "中位镜头长度 2.2s，开场 8 秒内切换 5 次",
  "rule": "前 8 秒使用 4-6 个信息推进镜头，后续每 3-5 秒引入新信息",
  "evidence": [0.8, 1.6, 2.7, 4.4, 6.1],
  "confidence": 0.86,
  "transferable": true,
  "implementation": "timeline.plan + cut_rhythm"
}
```

### 5. 应用到新内容

不允许直接把参考视频的镜头结构套到任意内容上。必须先生成 `StyleTransferPlan`：

- 哪些风格维度保留；
- 哪些维度必须因平台、品牌或内容改变；
- 目标内容需要什么新镜头；
- 哪些参考镜头只是证据，不能被复用；
- 当前能力是否足以实现；
- 预期成本、时延和失败回退链。

然后进入正常创意和生产链路：

```text
StyleProfile
→ CreativePackage
→ Direction
→ Treatment / Script
→ Storyboard
→ Timeline
→ Preview
→ QA
```

## 三、建议能力族

以下是建议的能力 ID，最终以 Capability 注册和 Owner 评审为准：

```text
media.reference.probe
  读取视频元数据、音轨、帧率和可用性

media.reference.segment
  场景、镜头、字幕、语音和节拍切片

media.reference.analyze
  生成跨模态 ReferenceVideoAnalysis

media.reference.style.profile
  聚合为带证据的 StyleProfile

media.reference.style.compare
  比较参考视频与产出视频的风格保真度

media.reference.originality.check
  比较内容、镜头、品牌、人物和素材的过度相似风险

media.reference.style.materialize
  将 StyleProfile 映射为 Style Pack / Technique / Timeline 规则
```

归属原则：

- 参考分析是跨模态能力，不按模型或 Provider 拆插件；
- 第一版优先组合 `media-visual`、`audio-*`、字幕和时间线能力；
- 当契约稳定后，再评估是否抽出独立 `media-intelligence` 插件；
- 任何 Provider 只能作为分析或生成 Adapter。

## 四、三种生产模式

### Deterministic

适用于：

- 数据视频；
- 排行榜；
- 地图与路线；
- 品牌信息图；
- 风格结构明确的系列内容。

目标：

- StyleProfile 映射为 Style Pack 和可重放 Recipe；
- 同参考、同新数据可稳定复现；
- 风格保真和内容正确性分别验收。

### Hybrid

适用于：

- 科普、宣传片、故事片；
- AI 镜头 + 程序化包装；
- 真实素材与生成素材混合。

目标：

- 锁定可迁移风格规则；
- AI 镜头允许非确定性；
- 必须记录模型、Prompt、Seed、参考资产与回退链；
- 用样帧和联系表进行风格审查。

### Atelier

适用于：

- 动态字体；
- GSAP / HTML；
- 3D / 实验动画；
- 自由剪辑。

目标：

- 允许 AI 生成新的代码和表演；
- 仍必须通过风格画像、原创性检查和许可证门禁；
- 成功后把新创作的语法抽回 Style / Technique 资产。

## 五、原创性与版权边界

参考风格迁移必须同时计算三个不同指标：

### 1. 风格保真度

参考视频和新视频在颜色、字体、构图、节奏、运动、声音等维度的相近程度。

### 2. 内容相似度

主题、文案、镜头顺序、角色、场景和具体事件是否过度相似。

内容相似度高不等于风格迁移成功，反而可能是复制风险。

### 3. 可识别身份相似度

是否出现相同 Logo、角色、人物、声音、品牌包装或可造成混淆的元素。

建议门禁：

- `style_fidelity`：用于目标达成与人工审查；
- `content_similarity`：过高时阻断；
- `identity_similarity`：涉及品牌、人物、角色和声音时硬阻断；
- `source_rights_missing`：商业交付前硬阻断；
- `exact_sequence_copy`：未经授权时硬阻断。

这些指标不能混成一个“像不像”分数。像风格不等于像内容，更不等于可以使用别人的身份和资产。

## 六、质量验收

一份合格的参考风格迁移必须包含：

1. 参考视频分析证据；
2. 风格维度和置信度；
3. 哪些风格被保留、哪些被主动改变；
4. 新内容与原内容的内容相似度报告；
5. 品牌、人物、音乐、字体和素材的许可证报告；
6. 关键时间点并排对比图；
7. 样片或 Animatic 人工确认；
8. 成片风格 QA 与确定性/追溯信息。

最低可验收结果：

```text
参考：30-60 秒 MP4
→ 场景切点、关键帧、OCR、转写和音轨分析
→ 至少 8 个风格维度带证据
→ 一条不同主题的 15-30 秒样片
→ 风格保真报告 + 内容相似度报告 + 原创性风险报告
```

## 七、资产沉淀

参考视频分析成功后，可沉淀：

- `StyleProfileAsset`：风格画像；
- `EditingGrammarAsset`：剪辑和节奏语法；
- `MotionLanguageAsset`：运动与转场语言；
- `TypographyStyleAsset`：字体与字幕规则；
- `SoundDesignAsset`：声音设计规则；
- `NarrativePatternAsset`：Hook、揭示顺序和 Payoff 模式；
- `ReferenceAnalysisRecord`：带来源、证据和权利状态的拆解记录。

原始参考视频不应自动进入资产库。只有用户有权使用的素材、经批准的关键帧或合法登记的风格规则才可以被复用。

## 八、失败与降级

| 失败 | 处理 |
| --- | --- |
| 无法解码视频 | 返回可诊断的探测错误，不猜测内容 |
| 无人声或字幕 | 降级为画面与节奏分析 |
| 无第三方模型 | 使用本地确定性视觉和音频特征 |
| 参考风格无法在当前 Renderer 实现 | 返回能力缺口，不假装还原 |
| 风格过于依赖受保护素材 | 只提取语法并推荐原创替代 |
| AI 生成镜头不稳定 | 回退到图片、程序化镜头或样帧方案 |
| 参考视频只有一条样本 | 降低置信度，要求多参考或人工确认 |
| 风格迁移后内容过度相似 | 重新生成脚本/镜头，禁止直接交付 |

## 九、实施顺序

### P0：可分析、可解释、可应用

- 本地视频探测与场景切片；
- 关键帧、OCR、转写和基础音频特征；
- StyleProfile v1：颜色、字体、构图、剪辑节奏；
- 将 StyleProfile 应用到至少一个数据视频和一个宣传片；
- 并排关键帧、风格保真度和原创性报告；
- 用户确认参考视频权利。

### P1：跨模态与多工作流

- 镜头运动、转场、音效和音乐节奏；
- 自动生成 StyleTransferPlan；
- Deterministic / Hybrid / Atelier 三模式共用；
- 多参考视频融合，避免单一作品过拟合；
- 参考语法沉淀为 Style / Technique。

### P2：规模化与资产化

- 参考风格对比 Benchmark；
- 多语言和高低分辨率参考；
- 风格保真、内容相似和商业风险的长期统计；
- 企业品牌 Style Pack 私有分发；
- 从视频参考反推可复用 Creative Playbook。

## 十、验收标准

- 用户能选择一条合法参考视频并得到可解释的 StyleProfile；
- StyleProfile 的每个维度都有证据或明确标为低置信度；
- 新视频主题和文案与参考不同，但风格维度达到可审查的相近程度；
- 系统同时展示风格保真、内容相似和身份相似风险；
- 未经授权的原始画面、音乐、字体、角色或声音不会被复用；
- 至少一个工作流可以把 StyleProfile 落成真实 MP4；
- 至少一个 StyleProfile 可复用于第二个不同主题的视频；
- 同一参考视频和同一分析器版本产生可重复的 StyleProfile；
- 用户能在 UI 中看到参考关键帧、分析证据、样片和目标成片的并排对比。

## 十一、最终判断

从已有视频模仿风格是广度与创意能力的重要组成部分，但它必须被定义为：

> **参考语法提取 + 原创内容重建 + 风格保真审查 + 身份与版权边界控制。**

如果只做“像不像”的生成器，会得到短期惊艳、长期不可控的复制工具；如果把它做成可解释的 StyleProfile 与 StyleTransferPlan，就会成为可复用、可治理、可商业化的创作能力。
