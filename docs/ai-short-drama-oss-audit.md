# AI 动态漫短剧一期：开源参考许可证审计

日期：2026-10-22

## 结论

本期没有将任何 GPL、AGPL 或许可证不明项目的代码复制进 HiMind 分发链。开源项目仅作为产品 IA、生产管线和交互经验参考；实际接入的是 HiMind 自有 CreativePackage、Shot 契约、音频管线、Timeline 和 Renderer Adapter。

## 审计矩阵

| 项目 | 许可证 | 使用方式 | 决策 |
| --- | --- | --- | --- |
| Toonflow (`HBAI-Ltd/Toonflow-app`) | MIT | 参考故事/角色/场景资产、无限画布、Agent 读写画布 | 可参考代码；本期未 vendor |
| OpenMontage (`calesthio/OpenMontage`) | AGPL-3.0 | 参考 12 条 production pipeline 与 skill/tool 分类 | 只做架构参考，不复用代码 |
| ComfyUI (`Comfy-Org/ComfyUI`) | GPL-3.0 | 未来作为独立进程/HTTP 生成后端 | 不嵌入源码；仅外部适配器 |
| OpenTimelineIO | Apache-2.0 | 时间线交换 | 可作为后续正式依赖 |
| StoryDiffusion (`HVision-NKU/StoryDiffusion`) | Apache-2.0 | 多帧一致性与自注意力思路 | 研究参考，不走产品主链 |
| IP-Adapter (`tencent-ailab/IP-Adapter`) | Apache-2.0 | 参考图约束角色/风格 | 可选模型适配器 |
| InstantID (`instantX-research/InstantID`) | Apache-2.0 | 单图身份保持 | 可选模型适配器 |
| LatentSync (`bytedance/LatentSync`) | Apache-2.0 | 口型同步 | 后续 External Pack 候选 |
| MuseTalk (`TMElyralab/MuseTalk`) | 未明确 | 实时口型能力 | 许可证审计前不使用 |
| OpenCut (`OpenCut-app/OpenCut`) | MIT | Timeline/媒体池交互参考 | 不整体替换现有编辑器 |
| Clypra (`AIEraDev/Clypra`) | MIT | Rust/Tauri/GPU 时间线经验 | 交互与性能参考 |

## 当前实现边界

- 图片生成：通过 `media.image.generate` / `media.image.edit` 调用本机已配置的 `ark-agent-plan`，不复制生成模型代码。
- 音频：Piper 与 Windows SAPI；Piper `zh_CN-huayan-medium` 的数据集许可证未明确，已标记为开发/演示用途，正式商用前必须替换或取得授权。
- 外观一致性：参考包 + `visual.reference.character.consistency` + 人工联系表复核。自动相似度为结构/颜色指标，不等同人脸识别。
- 时间线：HiMind `himind.timeline.v1` 为唯一真值；OpenTimelineIO 尚未成为运行时依赖。
- 渲染：FFmpeg / Remotion 现有主链。

## 发布前待办

1. 替换或确认 Piper 女声的数据集商用许可。
2. 若接入 ComfyUI，必须保持独立进程或 HTTP 服务边界。
3. 若接入 OpenMontage 代码，需先走 AGPL 法务审查。
4. 模型权重、参考图和声音仍需逐个记录许可证、商用标记和授权来源。
