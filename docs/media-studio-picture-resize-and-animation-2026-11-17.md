# 画中画角点缩放与变换动画准备

## R828 · 0.96.478 源码待生产验收

选中画中画显示四个紧凑角点。拖动按旋转后的对角线投影等比缩放，默认固定对角，Alt 围绕中心。使用渲染器实际的偶数像素宽高计算锚点，避免非整数缩放时固定角漂移。保留旋转、适配和未改属性；临时画面不写 Timeline，释放只提交一条 update_clip，可单次撤销。Esc、失焦、尺寸/全屏变化取消；锁定、播放、未就绪和片段不在当前帧时保护。

实现位于应用层 `ui/src/features/timeline/picture-resize.ts`、`monitor-picture-layer.tsx`、`monitor-framing.ts` 和样式中；沿用唯一 Timeline 的 transform，没有 Agent 媒体模型或第二套动画事实源。原代码备份和本轮局部差异在长任务 `evidence/r828-picture-resize/before/`、`changes.patch`。

已通过 TypeScript、509 UI tests、Vite 和 Agent frontend check:ui。当前生产 Gateway 在目录校验阶段拒绝原有 `ai.text.generate` 外部能力声明，未运行 Go 构建、未打包候选、未激活、未进行新版真实 e2e。不能把源码完成写成已应用到扩展。已准备 `fixture.py`、`verify478.py`，只做了语法检查。

R827 开始时生产为 PID37440 / Agent0.3.93 release0173691；期间由外部换成 PID35932 / Agent0.3.92 local/fdfcb8d，仍18181/production/原state。本任务没有停止或启动宿主。0.96.477 激活目录未变。当前原扩展工作区在宿主页面还出现 ownership 枚举兼容错误。根据用户“不停止production”的约束，已请求宿主恢复决策，答复前保持运行。

宿主门禁也保留真实失败：fmt 指向本轮未改的 `HiMind-Agent/src/launcher.rs`，check 在 libsqlite3/bzip2/zstd 的 MSVC cl 编译阶段退出2，已试导入 vcvars64。没有改动或回滚这些宿主文件。

## R829 · 隔离渲染可行性验证

使用已有320×180红蓝素材和160×90白底，在工作区 CLI 中测试缩放、旋转、二者组合各60帧。固定29.97有理输出时钟，在第0/15/30/59帧分别与独立静态渲染比较，共12组最终逐像素相同。原件：长任务 `evidence/r829-transform-animation-probe/summary.json` 和 `probe.py`。这是技术验证，不是应用能力或生产验收。

保留的失败说明了实现前必须约定的细节：

- 不显式设置输出时钟时，CLI退回25fps并丢帧；不能按原帧号读取该输出作对比。
- 动态尺寸直接交给后续格式转换/合成时，本次图像保持了初始尺寸。验证使用固定120×120透明缓冲区、pad逐帧求值后恢复连续缩放；该缓冲区只适合本次小尺寸探索，不能直接当4K实现。
- rotate 的 `c=none` 会留下之前旋转的扇形像素；显式 `c=black@0` 逐帧填充透明背景后，旋转样本匹配静态帧。
- 本机 FFmpeg 的 scale 表达式首帧计数需用 `n-1`，rotate 用 `n`；最终均映射为片段局部0基帧。不能把一个过滤器的计数约定套到另一个过滤器。

下一实施按以下范围收敛：先做叠轨 transform 的局部帧关键点、线性/保持/缓动求值、属性菱形增删与前后定位，再接监视器求值和共用核对/导出。明确首末点外保持、同帧唯一、清除动画冻结当前值；缩放角点在开启动画时写当前局部帧，不悄悄改整段静态属性。剪切/修剪必须在边界采样并保留曲线相位，保存/重开/Undo沿用现有命令与唯一Timeline。

尚未验证：非零片段起点、主轨 fit/crop/黑底、曲线跨修剪/分割、4K缓冲区与性能、完整实时合成和真实生产 UI/保存重开/导出。A17/A18/CG08/CG09保持开放。
