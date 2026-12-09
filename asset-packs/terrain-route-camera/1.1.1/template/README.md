# 地形地图运镜

由创作台的 Browser-Code 入口调用 `render.mjs`。每个镜头 8 秒、30 fps，正式输出 2160 × 3840，静帧为 1080 × 1920。渲染需要 Node.js、锁定版 Puppeteer Core、Chrome 或 Edge，以及 FFmpeg。

- `scene.json` 提供时代、镜头标题、说明、相机起点和终点、移动时段、2–8 个按次序排列的锚点和可选尾帧信息。每段有起始秒数和到达秒数。
- `terrain.json` 指明 Web Mercator 全图边长、裁切左上角、像素比例、图像尺寸和本地文件名。用示例文件结构替换项目数据，图像的像素尺寸须与配置一致。
- 相机俯仰可省略，或提供角度以及进入和退出时段。尾帧信息从首个完整可读时刻留至少约一秒。地名以屏幕坐标度量，优先保留结尾落点，拥挤时隐藏低优先级地名。
- 项目须独立留存历史出处、地形许可和坐标口径。路段虚线表示地点先后次序。示例地形为虚构演示。

```powershell
npm ci
node render.mjs --sheet=0,1.5,3,4.5,6,7.7 --w=360 --cols=3
node render.mjs --frames --frame-format=jpg
node render.mjs --encode --frame-format=jpg
```
