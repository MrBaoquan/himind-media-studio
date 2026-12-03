# 自动字幕的音频准备与时间码基础

同一长任务 R726–R730，A18/CG07。0.96.444 已在原生产 Agent 的真实扩展入口启用。本批交付应用层音频准备和时间码预演接口；语音识别界面、真实对白/歌词识别及自动添加字幕仍未完成，不将测试时间码数据计作识别成功。

## 已实现

`media.workbench.timeline.transcript.prepare` 接收唯一 Timeline、媒体路径及片段/轨道/时间线范围，生成单声道16kHz PCM WAV。音频复用已有源范围、速度、轨道与片段音量、淡入淡出、静音/独奏语义；范围不得为空或超过10分钟，不修改项目时间轴，不调用 Provider。当前只读音频轨，不自动提取视频内嵌音轨或分离歌曲人声。

识别音频已经处于节目时间：返回起始帧、长度、时间轴版本/内容哈希及音频哈希。后续 Provider 返回的时间码只加范围偏移，不再重复乘除素材速度。混音加入零时刻静音底，避免延迟首输入经过混音和裁取后丢失节目原点；真实波形测试覆盖延后2秒的音频位置。

`media.workbench.timeline.transcript.preview` 校验音频内容和时间轴基线，读取实际 `segments` 或 `speaker_turns` 的起止秒和文字，按时间轴帧率取整，裁掉范围以外的尾部，保留统计。不接受负数、倒置、非有限数、缺文字或缺时间码；整批无效时拒绝。纯文本返回 untimed，空结果返回 empty，两者均不可添加，不平均分句伪造对齐。不写入字幕或命令日志。

## 门禁与真实验收

生产 Capability Gateway 源码校验、完整 Go 测试/构建106.640秒、打包/包校验、候选保存/测试/确认及统一 extension.test 通过。定向测试还覆盖静音/独奏、越界、过长、纯文本、错误时间码、过期时间轴、有理数帧率、不足一帧及音频哈希变更。

本批没有修改 UI 或宿主代码。144资源源码/宿主包/Gateway包/实际启用目录同源；UI资源与0.96.443完全一致，沿用443已通过的457 UI测试、typecheck、Vite与host check:ui，不重复宿主Rust构建。

在实际18181 production执行：

- 真实本地音频9例：0.5/1/2倍速 × 片段/轨道/范围；逐例解码检查采样数、节目开头静音及预期波形，校验节目偏移后的测试时间码。
- 纯文本和空结果2例，均不生成字幕。
- 过期时间轴、无效时间码、缺媒体、静音轨、音频已改变5个拒绝分支。
- 真实创作台字体回归7项，pytest单次1/1、JUnit67.272秒：原生选择、Undo/Redo、同值不新增、锁定、全屏真实DOM、保存重开与恢复内容。项目最终r162 clean，本轮开始前并行会话已移动的文本时间保留；没有用旧项目副本覆盖。
- 另实际导出3个5秒样片，验证延后2秒的单轨声音在0.5/1/2倍速下保持起点，实际首个可听样本位于2.0000625/2.0000625/2.005秒。之前诊断的延迟丢失在本批识别音频裁取链可复现；既有导出这3例未复现，不改动导出混音代码、不扩大到多总线结论。

节目音频测试使用真实FFmpeg和生产能力；分段文字和时间码明确标记为测试数据，没有识别服务调用或音频外发。

## 运行与证据

- 固定PID37440 / 18181 / production / Agent0.3.93 release0173691，保持运行；宿主路径 `C:\Users\mrma6\AppData\Local\HiMindAgent\versions\0.3.93\himind-agent.exe`。
- 实际扩展包 `C:\Users\mrma6\AppData\Local\HiMindAgent\plugin-drafts\com.himind.media-workbench\0.96.444\com.himind.media-workbench-0.96.444.hmpkg`，SHA `eec2b96dba574b5eb39dde62c5a8ce6e27918288f2356052ec0ace2e46c40715`。
- Gateway包SHA `f10cd9c81afc6868f9b65e6af71e1624862d93c9d7a45b935a3498a5ddbc7bca`；ZIP内容相同。
- 原件：长任务 `evidence/r726-asr-preflight/`、`evidence/r727-asr-source-timing/`、`evidence/r729-asr-source444/`；独立复核 `evidence/r730-asr444-review/summary.json`。
- 局部备份 `evidence/r727-asr-source-timing/before`，新文件列表 `new-files.json`，独立复核包含局部补丁与源码哈希。未整体回滚现有dirty，未commit/push/publish，未重启或另起Agent。

## 仍开放

生产公开 `media.provider.catalog` 显示 audio.transcribe 路由 missing/no_candidate，配置Provider为0。未改AI服务清单，也没有读取凭据；因此无法完成真实对白/歌词识别验收。

下一批接入创作台的识别入口、音频范围选择、对白/歌词模式、来源和费用确认、校正预览、原子添加字幕及重复导入策略，再补取消/重试、过期结果保护、一次撤销和保存重开。真实Provider与有效时间码为最终验收前提。现有SRT导入或本批接口不替代这条闭环；A17/A18/CG07继续开放。
