# 当前帧导出效果核对 · 0.96.449

节目监视器新增“核对当前帧”图标。暂停时按唯一 Timeline 的整数帧，使用同一成片导出图生成 PNG，可查看实际调色、转场、叠轨、普通标题和字幕效果；“返回编辑预览”恢复代理。字幕开关控制本次核对是否烧录字幕。图像不登记成片、不保存工程、不生成音频母带。

切帧、编辑、切换工程、播放或改变字幕开关后立即失效；渲染中移动播放头会拒绝后到结果。每次限制 45 秒，成功结果最多保留 24 个目录。错误支持重试；已修复宿主包装后的错误被通用提示吞掉的问题。核对是暂停时的导出效果检查，实时代理的完整合成仍未完成。

## 验证

- 469 UI 测试、TypeScript、Vite、宿主 frontend `check:ui` 通过。Gateway 完整 Go 测试 110.469 秒，Manifest/包/依赖/开发注册/运行时/生命周期/清理候选门禁通过。本段没有修改 Agent 或 Rust，不重建宿主。
- 实际 FFmpeg 7 个整数帧与同图 H264 成片对应帧 RGB 均差不超过 3；含调色、画中画、转场及 30000/1001 帧率。负帧/导出范围越界受保护。
- 生产单次 8 条真实界面路径，76.427 秒：真实按钮生成合成画面、下一帧失效、字幕切换、转场缩短后的末尾错误与恢复、播放禁用/返回代理、渲染中 seek 拒绝旧响应、原生全屏、刷新重开。Timeline 字节不变，未变 dirty。DOM 实测 PNG 四边贴合 stage 内容区，外侧保留准确的 1px 容器边框。
- 144 资源源码/宿主包/Gateway包/实际 active 哈希相同，两包 ZIP 内容一致。宿主包 SHA256 `6930ab55e665b1727b2fd498c223fbb54cb4c419806a5111ce716476c03346ab`；Gateway包 `08393d1f77679550d01252dcf1ac95ecc70ced0dfa02b7bfff6de752f1213801`。

原件：长任务 `evidence/r744-exact-frame448/` 保存初版像素测试和失败原件；`evidence/r746-frame-errors449/summary.json`、`frame-ui-result.json`、`resource-hashes.json`、`scoped-frame449.patch` 与截图保存最终闭环。448曾在错误态失败，不作为完整通过版本。

## 未完成与边界

转场当前仍会缩短输出，主轨空隙未进入导出图。R739 5400 帧输出 5394 帧，界面如实显示差异，末尾帧拒绝核对。这是待修时序缺陷，不能因核对图与现有导出相同就认定正确。实时叠轨/转场/调色合成、复杂素材性能、真实 ASR 服务与歌词识别等仍开放；A17/A18 未整体关闭。

生产保持 PID37440、18181、profile production，Agent0.3.93 release0173691，路径 `C:\Users\mrma6\AppData\Local\HiMindAgent\versions\0.3.93\himind-agent.exe`。开发包在同一目录的 `plugin-drafts/com.himind.media-workbench/0.96.449/`。未停止或重启 Agent，未 commit/push/publish，未回滚并行改动。
