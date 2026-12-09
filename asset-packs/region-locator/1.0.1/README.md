# 区域定位图

适用于 9:16、5 秒的开场定位。先显示区域轮廓，再显示参照地点和目标，片尾留出读图时间。标题、重点标记和说明可继承项目风格。

## 输入

- 项目内的 WGS84 GeoJSON FeatureCollection，最大 2 MiB。唯一的区域 Polygon 或 MultiPolygon 需要 `properties.role: "region"` 和 `properties.name`。其他面、线可作为参照。
- 目标地点对象包含 `label` 与 `position`，位置为经度、纬度数组。
- 参照地点为一至四个同结构对象，名称与坐标各自唯一。
- 底图和标注的来源说明为一行，最多 52 个字符。

`examples/` 提供完全虚构的区域和地名，便于试用输入结构。正式使用时，由项目填写底图、地点、来源和相关许可。
