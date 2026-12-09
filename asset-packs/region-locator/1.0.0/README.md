# 区域定位图

适用于 9:16、5 秒的开场定位。先交代区域，再用邻近参照和强调标记帮助观众找到目标。前半段逐步显示信息，片尾可读全图。镜头可继承「墨青铜金纪实」项目风格。

## 输入

- 底图为项目内不超过 2 MiB 的 GeoJSON FeatureCollection。使用 WGS84 经度和纬度。在唯一的区域 Polygon 或 MultiPolygon 上设置 `properties.role: "region"` 与 `properties.name`。其他多边形及线可作参照。避免跨日期变更线，局部底图仍需覆盖全部标注。
- 目标地点为 `{"label":"合肥","position":[117.228,31.823]}`。参照地点填写包含 1 至 4 项的同结构数组。名称和坐标需各自唯一。
- 底图与标注来源为长度不超过 52 个字符的一行文字，可写区域口径和来源简称。

样片使用 Natural Earth 5.1.2 的今安徽省轮廓、河流和湖泊。地点为城区参考点，画面提供现代位置参照。素材包包含样片与渲染代码，底图由项目传入。

方法参考 Lemo-Opuscar `439b98af` 的地图镜头设计。绘制代码和示例编排由 HiMind 实现。Browser-Code 渲染命令来自 HiMind 地形地图运镜 1.1.1，沿用 Node、Puppeteer、Chrome/Edge 和 FFmpeg。
