---
name: yilu-huafan-chinese-dance-shortcut
description: 使用“艺路繁华课堂快剪 v1”账号风格和中国舞媒体精选集完成课堂短视频；用户以艺路繁华、中国舞课堂、课堂快剪或该风格版本发起视频创作时使用。
---

# 艺路繁华中国舞课堂快剪

本技能只保存账号风格的稳定标识、媒体绑定和创作台调用顺序。视觉规则、黄金样片、音频与 QA 由创作库中的版本化时间线风格资产提供。

## 固定标识

- 默认风格：`yilu-huafan-classroom-shortcut`
- 默认版本：`1.0.0`
- 创作库包：`media-workbench-yilu-huafan`
- 默认媒体精选集：`sel-6ed0bfa5b4f1f2bb0c85c24a0bda2bcb`
- 精选集名称：`艺路繁华中国舞`
- 精选库：`lib-03e94ad08942fe5b42bc456ddadb3e4c`

需要确认当前内容哈希时，先调用 `media.workbench.library.list` 查找上述 ID，不得手工伪造版本哈希。

## 计划

调用 `media.workbench.timeline.style.plan`：

- `style_id_or_alias` 使用 `艺路繁华课堂快剪 v1` 或技能中的固定 ID；
- 用户给出时长时传 `target_duration_seconds`，没有给时使用风格默认 20 秒；
- 用户没有指定精选集时省略 `selection_id`，由风格资产绑定默认精选集；
- 用户没有给标题时允许风格资产使用默认课堂标题；
- 不复制、移动或删除媒体库原片。
- 当前桌面会话通过 `himind-agent` MCP 暴露创作台能力；调用统一使用 `system.capability.invoke`，不要用 shell、HTTP 或源码检索代替能力调用。

计划返回后向用户展示：

- 实际选中的素材标题与入选来源；
- 镜头顺序、每镜源区间和预计时长；
- 卡点位置与柔和转场；
- 课堂原声、BGM 和字幕策略；
- 封面文案与 QA 阻断项。

只生成计划时不创建项目、不物化素材、不渲染。

## 确认与执行

用户明确确认计划后，才调用 `media.workbench.timeline.style.apply`，传入原计划与 `confirmed: true`，且不要传 `project_id`。第一次调用应返回 `needs_materialization`、独立工程根和 `materialization_requests`。
- 直接通过 `himind-agent` MCP 的 `system.capability.invoke` 调用该能力；不要运行 `rg`、`curl` 或脚本探测实现。

随后：

1. 对每个请求调用 `media-library.asset.materialize`，保留 `slot_id`、返回的 `path` 和 `sha256`。
2. 再次调用 `media.workbench.timeline.style.apply`，传入同一计划、原工程根、`project_id`、`confirmed: true` 和 `materialized_assets`。
3. 用 `media.workbench.timeline.qa` 检查时长、画幅、转场、音频和字幕。
4. 预览确认真实选片与衔接。
5. 用户确认正式成片时，调用 `media.workbench.render.start`；使用 job id 轮询 `media.workbench.render.status`。
6. 从终态成片生成 1080×1440 封面并验证视频、封面和哈希都存在于同一独立工程。

不得把排队、预览或文字计划称为成片。失败时保留 project、plan、job 和 artifact 身份与错误，不得自动新建重复工程。

## 修改反馈

- 时长调整：重新生成 plan，不覆盖旧计划。
- 镜头或卡点调整：重新生成 plan 并展示旧、新 shot 差异。
- 已应用工程修改：先读取当前 timeline revision，再走标准时间线计划和用户确认。
- 风格长期规则修改：交 `video-capability-author` 创建新资产版本，不改已应用工程的历史版本。
