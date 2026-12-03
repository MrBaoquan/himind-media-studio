# 透明度与监视器一致性 · 0.96.469

显式透明度0原先被省略；主轨alpha在最终转为yuv420p时丢失。现在应用层区分未填写（默认1）与显式0，主轨调色后合成到黑底、上层使用alpha，代理使用同一静态透明度。监视器黑底避免深绿背景透出；完全透明的上层跳过并显示下层，全部透明时保留有效黑画面，不误报没有视频。

## 验证

- 生产Agent PID37440 /18181 /production /0.3.93 release0173691，原安装路径`C:/Users/mrma6/AppData/Local/HiMindAgent/versions/0.3.93/himind-agent.exe`。未停止或重启。
- 494 UI测试、typecheck、Vite构建、宿主check:ui、Gateway完整Go135.178秒、源/包校验与统一候选门禁通过。宿主真实开发入口构建激活469。
- 真实原生UIA/RenderWidget HWND四组：默认1、0.5/0编辑与核对帧、无效2拦截、Undo/Redo、两轮保存/实际关闭重开保留显式0。又补两组：全透明占用帧保持黑色且无空态；零透明上层显示白色下层，局部Undo恢复且文件字节不变。
- 真实导出按钮产出180帧/30000:1001fps/6.006秒。11个已知黑白采样，导出核对PNG与最终MP4均符合独立期望。真实PrintWindow代理中心0.5为RGB128、0为RGB0。
- 独立只读复核144资源在源码/active/宿主包/Gateway包逐项一致；原R769/R787/R789工程哈希保持。

证据：`.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r798-opacity-preview-matte/summary.json`、`e2e-result.json`、`fallback-e2e-result.json`、`output-e2e-result.json`、`resources469.json`、`*-actual-window.png`。屏幕裁片可能有其他应用遮挡，不作视觉证据。UIA矩形不等同DOM几何，几何未验证。

## 未完成

CG02完整实时多层合成尚未实现；上层视频颜色/速度输出链另有已复现缺口，下一批整改。主轨缩放/旋转、统一变换动画等也未关闭。A17/A18继续开放。只改扩展，未改Agent宿主或Core媒体模型，因此本批不重跑宿主Rust编译。未提交、推送、发布，未整体回滚dirty。

回滚点为本证据目录`before/`；保留467/468/469各版本候选，未同版本覆盖。
