# Asset Pack 架构

> 2026-11-26 迁移说明：Agent 0.3.94 的 `asset.pack.*` 统一持有目录、解析和安装事实；
> 视频封面 0.2.1 与创作台 0.96.483 通过宿主 broker 消费。本文下方 Phase 1
> 的私有目录与接口描述作为历史记录；新实现以
> [Agent 素材包服务](../../HiMind-Agent/docs/asset-pack-service.md) 为准。

> 状态：已落地 Phase 1  
> 日期：2026-10-18

## 一、定义

Asset Pack 是**插件优先、异构资源、可被宿主和多类消费者解析的版本化资产容器**。

它不是 Plugin、Skill、Workflow 或 Feature Pack：

```text
Plugin       提供 Capability
Skill        保存 AI 判断
Workflow     编排多步骤
Asset Pack   提供领域资产
Feature Pack 组合安装
```

一个 Asset Pack 可以同时包含：

- 模板
- 字体
- 图片
- 音频
- 视频
- 数据集
- 提示词
- 文档
- 可选执行入口

顶层不区分 `video/audio/image`。资源类型由 `resources[].type` 表达。

## 二、清单

```json
{
  "schema": "himind.asset-pack.v1",
  "id": "data-kinetic",
  "version": "1.0.0",
  "name": "数据动态字卡",
  "resources": [
    {"id":"template","type":"template","path":"template","role":"render-template","runtime":"browser-code","entry":"render.mjs"},
    {"id":"preview","type":"image","path":"preview/sheet.jpg","role":"preview","mime":"image/jpeg"}
  ],
  "entrypoints": [
    {"id":"render","resource":"template","runtime":"browser-code","entry":"render.mjs"}
  ],
  "permissions": {"filesystem":"workspace","process":["node","chrome","ffmpeg"],"network":{"mode":"none","allow":[]}},
  "tags": ["video","style","data"]
}
```

## 三、消费者

主要消费者：

- Plugin：按 `resource.type/role` 选择资源
- 自媒体创作台：消费 `type=template` + `runtime=browser-code`

插件外消费者：

- Skill：通过宿主 `asset.list/read` 引用资源，不直接读文件
- Workflow：物化资源作为步骤输入
- 人类资产库：浏览、预览、复制
- 跨插件品牌套件：多个插件共享
- 外部应用：通过宿主 API 消费

执行边界：

> Asset Pack 可以被多种消费者使用，但执行权只属于 Plugin / Runtime Adapter。

## 四、当前能力

```text
media.workbench.asset.list
media.workbench.asset.describe
media.workbench.asset.read
media.workbench.asset.validate
media.workbench.asset.materialize
media.workbench.asset.pack
media.workbench.asset.media-pack.create
media.workbench.asset.install
media.workbench.asset.uninstall
media.workbench.asset.market.list
media.workbench.asset.market.install
media.workbench.stylepack.scaffold
media.workbench.stylepack.validate
```

`asset.media-pack.create` 会从已通过成片检查的项目视频 Artifact 创建版本化媒体包：复制视频、提取预览、保留 Artifact/项目 revision/SHA-256/QA 血缘；不覆盖已有包，也不把创建资产包等同于公开或再分发授权。

创作台资产库按资源语义分流：存在 `template/render-template` 资源的包进入“风格”，其余含 video/audio/image 资源的包进入“媒体”。媒体资产展示主资源、格式、路径和稳定引用 `id@version`，可安装到本机供其他项目发现；它不会进入 `stylepack.scaffold`，避免把成片误当成模板创建项目。

`stylepack.scaffold` 会：

```text
读取 template 资源
→ 复制到 workspace
→ 确保 style-pack.json
→ project.import
```

## 五、安装与发现

当前扫描：

```text
<workspace>/asset-packs/
<workspace>/style-packs/
<repository>/asset-packs/
<repository>/style-packs/
%LOCALAPPDATA%/HiMindAgent/asset-packs/
```

优先级：workspace → repository → installed。

长期安装目录：

```text
%LOCALAPPDATA%\HiMindAgent\asset-packs\<id>\<version>\
```

## 六、市场边界

Market 是 Asset Pack 的分发层，不是执行层：

```text
GitHub Release
→ .hmpack / .hmstyle
→ SHA-256
→ 签名
→ catalog
→ Agent 安装
→ 插件消费
```

Market 不直接执行 Pack 中的代码。

## 七、非目标

- 不在 Asset Pack 顶层引入 `domain`
- 不把 Asset Pack 做成 Plugin
- 不把执行逻辑塞进 Market
- 不让 Skill 直接读取任意文件系统
- 不允许未声明 Runtime 的可执行入口


## 五之一、.hmpack 制品

`.hmpack` 是确定性 ZIP：

```text
package.json     文件清单、大小与 SHA-256
asset-pack.json  资产包 Manifest
...              资源文件
```

打包规则：

- 文件按路径排序后写入；
- ZIP 时间固定为 `1980-01-01`，同一输入得到稳定制品；
- 排除 `node_modules/`、`out/`、`.cache/`、`dist/`、`.git/`；
- 拒绝符号链接和非普通文件；
- 输出必须位于调用方 workspace 内。

## 八、与 reusable-asset 的关系

`reusable-asset` 是候选审批、QA、来源和权利血缘记录，不是文件包。R93 的 `reusable-asset.resolve` 只返回记录，`payload_state=metadata_only` 表示没有资源文件被复制或安装。文件载荷继续使用这里定义的 Asset Pack 和 `.hmpack`，候选晋升需显式登记或绑定资源，不能从 Evidence/Golden 路径自动猜测。

权限按操作分别检查：打包外部来源需要 `asset_redistribution=allowed`；把来源资源复制到工作区或新项目需要当前 SourceManifest `cross_project_reuse=allowed`。两个范围不互相授权。`asset.materialize` 没有目标项目标识，因此来源型资源按跨项目使用处理。

R95 新增 `reusable-asset.bind-payload`：调用方显式提供工作区相对 `.hmpack` 路径、预期 SHA-256 和资源 ID；系统验证压缩包清单、逐文件摘要、来源快照和资产来源后写入不可覆盖的绑定 sidecar。`reusable-asset.resolve` 会重新校验绑定并返回 `payload_state=package_available`。该状态仍表示只读可用性，不执行安装或项目复制。

R98 增加项目级物化：`reusable-asset.materialize` 显式指定目标项目、资产 ID 和版本，每次重新核验绑定与当前来源权利，只复制绑定资源到 `.himind-media/projects/<project_id>/reusable-assets/<asset_id>/<version>/resources/<resource_id>/`，并在同一原子提交目录中写入 `use.json`。目标已存在时，只有记录和文件完全一致才幂等返回；其他冲突不覆盖。`reusable-asset.uses` 只读列出并校验项目内使用记录。它不替代 `asset.install` 的 profile 级共享安装，也不串接可覆盖的旧 `asset.materialize`。

安装流程：

```text
读取 package.json
→ 逐文件校验 SHA-256 与大小
→ 拒绝未声明文件与路径穿越
→ 解包到临时目录
→ validateAssetPack
→ 移动到 asset-packs/<id>/<version>/
→ 写入 install.json
```

版本选择：

```text
asset.list               返回全部已安装版本
asset.describe(version)  选择指定版本
asset.uninstall          删除指定版本
```

当前还没有自动“激活版本”指针；回滚通过显式选择旧版本实现。

## 七之一、风格库发现层

风格库除了来源与安装状态，还提供：

- 搜索：名称、描述、ID 与标签；
- 分类：数据、地图路线、品牌编辑、插画手绘、复古、技术、字体歌词；
- 收藏：本机 localStorage 保存；
- 最近：选择或创建项目后记录最近 8 个风格；
- 动态预览：优先读取 `preview/loop.webp`，卡片显示 2 秒循环动画。

这层只负责发现，不改变 Asset Pack 契约。

## 八、资产目录与更新检查

```text
catalog/asset-packs.json
  → asset.market.list
  → 合并本机 installed_version
  → update_available
  → asset.market.install（仅 status=published）
```

条目状态：

- `prepared`：包和 SHA-256 已准备，尚未发布 Release；
- `published`：Release 与 download_url 已可下载；
- `deprecated`：保留历史版本，不推荐新项目使用。

`dev/prepare-asset-release.ps1` 会重新打包、回填大小/SHA-256、生成 Release 命令，但不会自动向 GitHub 发布。
