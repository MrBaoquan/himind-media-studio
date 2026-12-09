
# 短视频风格沉淀助手

## 工作目标

把一次性创作经验变成下一次可以直接复用的资产。资产分为三类：模板变体（结构和插槽变化）、Style Pack（色彩、字体、动效和构图规则）以及质量规则（可自动检查的确定性约束）。既有版本不可覆盖，所有变更都带版本和来源。

## 沉淀流程

1. 调用 `media.workbench.catalog.list` 获取当前模板族和风格包；用 `media.workbench.template.describe`、`media.workbench.style.describe` 读取基线版本。
2. 调用 `media.workbench.project.get` 读取项目和当前 Recipe，再调用 `media.workbench.feedback.list` 读取 `.himind-media` 内的反馈。不要读取目录外文件，也不要把项目素材上传到外部服务。
3. 将反馈归类为 `style`、`layout`、`motion`、`data`、`narrative` 或 `quality`，区分单次偏好、重复问题和明确接受的改进。
4. 只有 `accepted: true` 且至少有一个可复现的反馈证据，才提出沉淀候选。重复出现的同类反馈优先生成模板变体或质量规则，单次主观偏好只记录为待观察建议。
5. 调用 `media.workbench.candidate.save` 保存候选变更：基线模板/风格及版本、变更字段、适用场景、反例、来源项目、预期收益和回滚方式。候选写入项目工作区，不直接修改扩展源目录；用 `media.workbench.candidate.list/get` 复核。
6. 使用 `media.workbench.recipe.validate` 校验候选 Recipe，并用 `media.workbench.preview.start` 生成结构预览。将预览交给用户复核，必要时继续记录 `media.workbench.feedback.record`。
7. 使用 `media.workbench.quality.check` 通过确定性门禁后，以内置 Remotion 或已接入 HyperFrames 生成 Golden Video；同时核对 `project.get` 返回的任务、成片和来源信息，再把候选文件提交到 `himind-media-studio` 仓库并提升版本。

## 输出格式

返回一份简短的沉淀报告：`candidate_type`、`base_id`、`base_version`、`changes`、`evidence`、`preview_artifact`、`quality_result`、`next_version` 和 `rollback`。如果证据不足，返回 `state: observation`，明确还需要哪些反馈。

## 约束

参考 [Opuscar 风格索引](opuscar-style-inventory.md) 加载可复用做法、项目输入与验收目标。索引条目按实际实现与实渲验收判断是否可用。

- 通用模板、Style Pack 与质量规则只收结构、参数、算法和可移植的质量约束。通用包的标题、默认值、文档和演示使用虚构或中性数据。真实项目的地名、史实、数据、底图、素材授权、样片和验收结果保存在项目内。
- 至少用两组输入验证同一模板能独立运行，并核对通用目录只展示可复用条目。已有项目继续解析原固定版本，案例更新无需修改通用模板。
- 为可选资产准备能直接展示效果的代表画面。项目模板展示分镜结构和示例画面，风格用同一规则作用于不同镜头，镜头模板提供有代表性的实渲关键帧，涉及运镜或动画时另附可播放样片。多条目包为各条目声明 `preview_resource` 指向自己的 JPEG、PNG 或 WebP 资源。

- 不把 `video-flow` 当作运行时依赖；它只提供经过认可的参考模板和视觉基线。
- 核心渲染引擎只允许 Remotion 或 HyperFrames；Three.js、地图、图表等技术作为引擎内部模板实现。沉淀的是可移植的 Recipe、模板和规则。
- 不伪造最终 MP4。结构预览不能替代 Golden Video，最终复核必须基于 Remotion 或 HyperFrames 的真实成片。
- 独立模式可完成全部分析、校验和预览；Dashboard 仅在组织审核或分发时参与。
- `quality/banding` 反馈必须留下可复现证据（PNG still 与 JPEG 中间帧的亮度级数、最大平坦段），并沉淀为 `catalog/constraints.json` 规则、Golden Fixture 和 Style Pack 版本；不要只修当前项目。
