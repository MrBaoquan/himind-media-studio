# 音频试听增益整改（0.96.419）

同一长任务 R570–R577，处理 CG06 的片段/轨道增益试听不一致。生产已启用419，A17/A18继续开放。

## 改动

**UI82**：原试听把轨道与片段的分贝相加后，转换为 `HTMLAudioElement.volume`，其最大值为1；正增益全部被截断，组合负增益还受总量−60dB限制。导出使用 `10^((trackDb + clipDb)/20)`，两者不一致。

419复用既有WebAudio图，在媒体源与电平分析器之间增加 `GainNode`，媒体元素volume保持1。轨道与片段分贝按导出同一公式相加，运行中用10ms时间常数平滑更新；电平表读取增益后的信号。显式支持诊断读取实际AudioParam值与AudioContext状态，不记录媒体地址。没有修改Agent宿主或媒体领域边界。

## 验收

生产“自媒体创作台”，1536×890 CSS px、DPR2；**PID24844 / 18181 / production / Agent0.3.93 release/0173691**。Agent路径为 `C:\Users\mrma6\AppData\Local\HiMindAgent\versions\0.3.93\himind-agent.exe`，未停止、重启或替换。

最终**完整单次9/9，93.568秒**，使用真实UIA按钮/属性数值框/轨道滑杆，以及真实命令菜单读取WebView诊断。

| 操作 | 期望与实测 |
| --- | --- |
| 片段音量+6dB并播放 | 实际AudioParam≈1.995262、AudioContext=running、媒体volume=1；一次Undo回1 |
| 片段−6dB、轨道+6dB | 分别约0.501187、叠加回1；两次对应Undo回原数据 |
| 片段+12dB、轨道+6dB | 组合参数约7.943282，不再截断为1；仅暂停测参，未播放高增益信号 |
| 418六项播放回归 | 视频/音频0.5×/2×、source入点、跳转/暂停、静音、无视频区间、无效速度输入、全屏全部通过 |

这些证据确认实际音频图参数和播放状态，不等于扬声器声学测量、响度母带或导出最终波形等价。

首轮2项通过后，音频变速立即读取的时长仍312而非8260；测试只等待dirty，没有等待目标片段选择与时长，不能据此判产品缺陷。失败原件保存在 `r573-audio419-e2e/attempt1`；补选中标签及目标时长等待后，应用源码未变，完整9项重跑通过。未拼接JUnit。

静态门禁：**419项UI测试**、typecheck、UI build、Agent frontend `check:ui`通过。生产Gateway validate/build/package/candidate/test通过，Go测试99.899秒。现有bundle体积提醒保留。仅修改扩展，宿主/Rust未改，未重建宿主或重跑Rust。

独立只读复核**48/48**。142项资源源码/启用包/active相同；Gateway候选与宿主最终启用包所有条目字节相同，包容器SHA分别记录。

## 保全与交接

- R27保持r46、8片段、clean，普通文本/原4帧转场保留。54业务文件SHA256未变，不保存测试编辑，不消费旧保存授权。
- 最终启用包SHA256：`914c5114de3947651926a4b587c243ec10d722d0bcc16386cf0fb216bc3106a7`。
- 包路径：`C:\Users\mrma6\AppData\Local\HiMindAgent\plugin-drafts\com.himind.media-workbench\0.96.419\com.himind.media-workbench-0.96.419.hmpkg`。
- 备份：`evidence/r571-audio419-implementation/before`；5文件精确补丁：`evidence/r576-audio419-final/scoped-audio419.patch`；保留其他未提交修改。
- 证据根：`.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/`，r570源码审计、r571静态门禁、r572Gateway、r573完整e2e、r575结果、r576保全、r577复核。

UI82在本批真实路径内关闭。CG06完整试听/导出等价仍开放：响度母带、ducking、淡入淡出、多音频混合的最终信号尚未闭环。

R570还确认两项源码缺口，未冒充实测或修复：**UI80**固定1→2→1“速度曲线”被平均/归一化为两段恒速，缺少真实连续曲线编辑；**UI81**源视频原声尚缺少明确的导入/分离/关联音画语义。它们与CG02预览合成、CG03长时同步、保存重开及字幕/文本完整成熟度继续在同一任务推进。
