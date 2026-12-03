# ADR-0005：Browser-Code Renderer 输入契约

- 状态：Accepted
- 日期：2026-10-29
- 实现状态：partial；运行时契约校验、身份/歌词 cue 投影和来源摘要已实现并有隔离测试；现有 Style Pack 尚未批量迁移。
- 相关决策：[ADR-0001](0001-multi-mode-production-and-asset-compounding.md)、[ADR-0003](0003-atelier-creative-and-production-views.md)

## 背景

`project.data.write` 曾接受任意 JSON，并可同时记录 CreativePackage revision/hash。该来源声明只能证明稿件版本和项目文件字节，无法证明 renderer 消费的数据确实来自该稿件，也无法验证数据满足具体 Style Pack 的要求。不同视频类型的输入字段各异，不能用一个通用 JSON 形状代替各 renderer 的数据契约。

## 决策

### D1：输入契约归属 Style Pack

Browser-Code 模板的 `style-pack.json` 可声明 `data_contract`：

```json
{
  "id": "example.renderer-input",
  "version": "1.0.0",
  "projection": "creative.production.data.identity.v1",
  "schema_file": "input/data.schema.json"
}
```

`schema_file` 相对于 Style Pack 模板目录，必须留在模板目录内，并声明 renderer 输入根对象的 JSON Schema。当前验证复用插件已支持的 Schema 子集，不承诺完整 JSON Schema 2020-12 语义。

### D2：投影器显式、版本化且可复现

当前支持四种确定投影：

- `creative.production.data.identity.v1` 将 `production.data` 原样作为 `input/data.json` 根对象。
- `creative.production.data.lyric-cues.v1` 输出 `{ "duration": production.duration_seconds, "subtitles": production.data.lyric_cues }`。cue 对象及时间值原样保留，不拆句、不平移、不补默认值。
- `creative.production.data.scene-schedule.v1` 输出 `{ "duration": production.duration_seconds, "scenes": production.data.scene_schedule }`。scene 对象与时间值原样保留；来源必须有非空且不重复的 `id`、有限的 `start`/`end`，满足 `0 <= start < end <= duration`，并按非递减 `start` 排序。区间可重叠或留空档；投影器不把 scene 映射成 Storyboard shot，也不推断镜头对应关系。
- `creative.production.data.scene-schedule-lyric-cues.v1` 输出 `{ "duration": production.duration_seconds, "scenes": production.data.scene_schedule, "subtitles": production.data.lyric_cues }`，并分别复用场景和歌词投影的校验。renderer 同时需要两类数据时必须声明该组合投影，避免单字段投影覆盖输入或在 renderer 内隐式拼装。

插件按 Style Pack schema 校验投影结果，再与绑定稿件 revision 的确定投影做规范化 JSON 等价比较；不一致或来源字段缺失时阻止物化/写入。插件不得根据歌词、分镜或字段名自行猜测映射。新增任何数据转换都必须使用新 projector ID 并覆盖输入、输出、错误和来源血缘测试。

### D3：来源与输入摘要分别持久化

项目继续记录 CreativePackage ID/revision/hash，并额外记录 renderer input contract ID/version、projection、规范化 JSON 的 SHA-256 与验证状态。`source_hash` 仍负责覆盖项目实际源码树字节，包括 renderer、schema 和 `input/data.json`；输入摘要不能替代该源码摘要。

验证状态含义：

- `verified`：契约 schema 通过，且 renderer 输入等于所绑定 CreativePackage revision 的确定投影；
- `schema_validated`：契约 schema 通过，但本次没有 CreativePackage 来源声明；
- `unverified`：旧 Style Pack 没有输入契约，保留兼容路径，不得表述为语义血缘已验证。

### D4：兼容旧包，但不隐式升级

没有 `data_contract` 的旧 Style Pack 仍可使用，行为保持兼容；项目输入验证状态记录为 `unverified`。声明了契约但 schema 缺失、格式不合法、投影器未知或数据不匹配时必须失败关闭。迁移旧 Style Pack 必须为其 renderer 写出并验证专属 schema，不得自动套用宽松通用 schema。

## 不变量

1. CreativePackage revision/hash、renderer input contract、输入 JSON 摘要和项目源码 hash 是不同层次的事实，不能互相替代。
2. 声明契约的输入必须符合其 schema；绑定稿件时还必须等于指定稿件版本按 projector 生成的数据。
3. 旧包的兼容运行不代表输入语义已验证。
4. 输入契约和来源 hash 不授予素材使用、公开发布或资产再分发权限；相关范围继续由 ADR-0004 控制。

## 后果与待办

创作阶段必须为目标 renderer 明确整理 `production.data`；插件不自动从剧情、脚本或分镜推断数据。单独的歌词 cue 与 scene schedule 投影都不代表素材引用、Timeline 或成片资产已形成血缘。需要组合字段时必须选择有明确输出形状的组合 projector，不得在 renderer 中隐式拼接。第 81 轮完成契约基础，第 82 轮只读确认《麦地来信》项目 r22 与稿件 r42 的差异；第 83 轮只在隔离 fixture 中实现歌词 cue 投影；第 86 轮增加 scene schedule projector；第 88 轮增加场景和歌词 cue 组合投影，均未迁移真实项目和未保存画布。
