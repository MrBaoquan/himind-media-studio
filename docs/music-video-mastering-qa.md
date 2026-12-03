# 原音频 MV 母版装配与 QA

## 定位

这条链路服务于大量相似的歌词 MV、纪念片、人物短片和品牌音乐短片：画面仍由 Browser-Code / Canvas 或其他确定性渲染器产出，原音频作为时间基线进入母版装配，而不是把源视频画面当作模板复制。

## 输入

- 连续编号的渲染帧：`f00000.png/jpg` 开始，无缺号；
- 原音频文件：时长不得短于目标成片；
- `SourceManifest`：保留原始来源、许可证和限制事实；
- 用户授权 sidecar：记录用户原话、音频 SHA-256 和使用范围，不替代版权方许可证；
- 目标规格：时长、FPS、宽高、响度、真峰值和淡入淡出。

## 母版装配

`scripts/mv-master.mjs master` 执行以下确定性步骤：

1. 校验帧序列、原音频和目标时长；
2. 若提供授权 sidecar，校验其中音频 SHA-256 与当前输入一致；
3. H.264 / CRF 18 / yuv420p 编码；
4. 原音频裁切到目标时长，执行 -14 LUFS / -1.5 dBTP 响度目标；
5. AAC 192kbps / 48kHz / stereo；
6. 视频与音频同步淡入淡出，严格锁定目标时长；
7. 输出 MP4 与同名 `.manifest.json`，记录帧目录、音频哈希、编码参数和成片哈希。

## 自动 QA

`scripts/mv-master.mjs qa` 生成 `qa.json`，并逐项检查：

- 视频流和音频流存在；
- 容器时长与目标相差不超过 0.05 秒；
- 分辨率、帧率、音频采样率和声道；
- 集成响度在目标 ±0.5 LU 内；
- 真峰值不高于目标 +0.25 dB；
- 无正文黑帧，首尾淡入淡出产生的边缘黑帧单独允许；
- 无 1.2 秒以上冻结帧；
- 自动生成联络表、音频波形和频谱，供人工复核。

## 可复用命令

```powershell
# 记录用户对原音频的使用确认
node scripts\mv-master.mjs authorize `
  --audio=<audio> --out=<authorization.json> `
  --statement="<用户原话>" --source-manifest=<source.json>

# 装配母版
node scripts\mv-master.mjs master `
  --frames-dir=<frames> --audio=<audio> --authorization=<authorization.json> `
  --duration=<seconds> --fps=30 --width=1080 --height=1920 `
  --lufs=-14 --tp=-1.5 --fade-in=0.35 --fade-out=0.85 `
  --out=<master.mp4>

# 完整 QA
node scripts\mv-master.mjs qa `
  --video=<master.mp4> --out-dir=<qa-dir> `
  --duration=<seconds> --fps=30 --width=1080 --height=1920
```

## 边界

- 该链路不自动判定版权归属，也不把用户确认伪装成开放许可证；
- 公开发布、商业分发和资产再分发必须继续走独立权利确认；
- 母版 QA 只能证明技术质量，不能替代创作者对叙事、表演和审美的人工签核；
- 增量重渲染应先复制已确认帧，只重画受影响区间，再由本链路重新装配和 QA。
