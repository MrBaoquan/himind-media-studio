# Opuscar 风格索引

固定上游提交 `439b98af08b04400f8fd8a8dd19cd773c0c96532`。索引覆盖公开目录的 99 个条目和 15 个分类。来源为 [Lemo-Opuscar by Lemomo (LemoLab)](https://github.com/lemomo-ai/lemo-opuscar)，名称、分类和稳定 ID 从 MIT 许可的 `styleboard/catalog.json` 提取，字段筛选和中文通用做法由本项目编写。源代码的 [许可范围](https://github.com/lemomo-ai/lemo-opuscar/blob/439b98af08b04400f8fd8a8dd19cd773c0c96532/LICENSE) 和 [逐文件许可](https://github.com/lemomo-ai/lemo-opuscar/blob/439b98af08b04400f8fd8a8dd19cd773c0c96532/REUSE.toml) 保留在上游。

[逐项索引与通用规则](opuscar-style-inventory.json)

## 使用

- 先按分类、名称或 ID 找风格。用 `effect` 确定可复用的画面规则，用 `inputs` 替换项目素材。条目的 `source_gallery` 可打开上游画廊查看原始表现。
- `target` 记录建议的创作台落点。跨项目沿用的构图、配色、笔触、材质与动画语言进入项目风格。由地图坐标、文档框选、表格、信号、模型或镜头轨迹驱动的局部效果进入镜头模板。依赖多段结构、阅读顺序或剪辑节奏的条目进入项目模板。
- 在同一条目安排两套独立输入，以 `acceptance` 做画面核对。静态关键帧应让人看懂风格。运镜、时间变化和相互作用按需要附本地可播放样片。项目模板展示分镜结构，项目风格验证至少两类镜头，镜头模板验证完整输入到成片。
- `method_draft` 表示有待实现的通用方法。进入生产创作库前需完成实际渲染、预览、兼容性及使用入口验证。未验证效果仍由索引指向上游画廊。
- 本索引只包含通用输入、独立撰写的视觉规则与验收条件，以及来源地址。项目素材、真实案例、第三方素材、上游样片与说明正文没有随索引入库。

## 回查

- 上游含模板占位目录 `styles/_template`，正式目录按 `styleboard/catalog.json` 的 99 个稳定 ID 对照各自 `styles/<id>/style.json`。
- 参考转换保留 15 类与类内原顺序。后续新增、修订、合并均以固定提交和逐项审查记录为准。
