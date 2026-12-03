# 封面品牌素材包

视频封面工具 0.2.0 负责选帧、满版裁切、排版、安全区检查和导出；品牌署名、字体、配色、印章、样式参数归独立 Asset Pack。自媒体创作台 0.96.482 与独立工具读取同一个动态目录。

新增宿主迁移候选：视频封面 0.2.1、创作台 0.96.483 要求 Agent 0.3.94，
统一通过 `asset.pack.*` broker 消费包目录；候选与实际激活状态见
`../../.himind/long-tasks/20261126-agent-asset-pack-service/` 的交付证据。
服务定位与管理入口见 [Agent 素材包服务](../../HiMind-Agent/docs/asset-pack-service.md)。

## 已提供的包

| 包 ID | 版本 | 品牌 | 样式 |
| --- | --- | --- | --- |
| `wanmei-shiguang-cover` | 1.0.0 | 皖美拾光 | 中英联署 `editorial-gold` |
| `yilu-art-cover` | 1.0.0 | 艺路繁华 | 墨金宋韵 `ink-gold`、玉白清韵 `jade-mist`、绛红丝幕 `burgundy-silk`、雾蓝留影 `slate-poetry` |

两包位于 `asset-packs/<pack-id>/<version>/`，可独立打包为 `.hmpack` 并安装到 Agent 共享素材目录。无品牌的 `neutral-title-v1` 是引擎保留的基础样式。

## 使用

1. 从生产 Agent「全部工具 → 视频封面」进入，选择无字幕的纯净视频并生成候选帧。
2. 输入本次实际主副标题，在「品牌与封面样式」中选择包内样式。安装新包后可点击「刷新封面素材包」。
3. 生成 1080×1440 与 1728×2304 的 3:4 封面。切换样式、选帧或改文案后，旧预览立即失效。
4. 创作台在资产库「封面」分类管理品牌包，在项目交付的封面区域选择同一目录中的样式；确认后封面登记到项目。

建议主标题 8–16 字、副标题 10–20 字。引擎支持主标题最多30字、副标题最多40字；按实际字形宽度均衡断行、避让标点、缩小字号，各最多两行。超出安全区或最小字号会明确报错，不截断内容。品牌采用小署名，底图来自实际视频帧。包内预览只用于样式示意。

## 包契约

`asset-pack.json` 使用现有 `himind.asset-pack.v1`，通过以下资源声明封面配置：

```json
{"id":"cover-template","type":"template","path":"cover-template.json","role":"cover-template","runtime":"himind-cover-v1","format":"json"}
```

`cover-template.json` 的 `schema` 为 `himind.cover-template.v1`，`renderer` 为 `fullbleed-v1`，`engine_version` 为 `1.0.0`。配置包含 `brand`（id/cn/可选en/seal）、`fonts`（serif/sans相对路径）与 `styles`。样式配置主副标题和署名的位置、宽度、字号、最小字号、行高、颜色，以及遮罩、调色、细框和印章等声明式参数。坐标与尺寸使用画布归一化比例；字体、印章必须位于包目录内。

包中不执行脚本。加载时检查文件大小、ID、版本、颜色、布局参数和路径；实际路径也必须位于包内，拒绝越界软链接。封面包不进入视频风格建项目流程。

## 版本与复现

新候选目录由 Agent 统一发现：已安装包优先展示，再合并已登记工作区；
`HIMIND_ASSET_PACK_HOME` 可覆盖安装根。同 ID/版本不同内容显示冲突，必须指定内容摘要，
不以工作区优先级静默覆盖。多个版本按语义版本降序展示。明确引用的版本缺失时拒绝渲染。

调用 `media.cover.template.list` 获取引用，再把返回的 `template_id`、`pack_id`、`pack_version`、`style_id`、`brand_id`、`template_sha256`、`engine_version` 原样传给 `media.cover.layout.render`。新候选同时保存并传递 `pack_content_sha256`，表示宿主包完整内容；原模板摘要算法保留。内容变化时拒绝旧摘要。素材包内容有变更应发布新版本，已交付版本保留。

草案和封面元数据都保存上述引用；文案单独保存时保留原选择。旧 `wanmei-d-v1` 是皖美包内别名，移除该包后不会由引擎提供品牌样式。

## 验证

封面 Go 测试覆盖包发现、缺版本拒绝、摘要变化、旧别名、五款样式30/40字完整性与安全区。`dev/verify-cover-packs.py` 使用 `.himind/cover-brand-packs-20261125/source.png` 生成本次10张对比证据，只写验收目录，不修改版本包；需要 Pillow。字体许可证随包保留。

完整交付门禁、生产窗口截图、制品摘要与限制见 `.himind/cover-brand-packs-20261125/delivery.md`。旧 `video-cover-delivery` 的内置 DSH 执行器在当前宿主已退役，本次已同步多品牌源码并打包，但未激活该工作流。`cover-title-assistant` 0.2.0 已打包并通过候选验证，受宿主激活入口限制尚未激活；不代表自动标题流程已切换版本。独立工具和创作台手动生成、确认入口可直接使用。
