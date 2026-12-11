# 静态图片导出修复

基线：media-workbench 0.97.70 → 图片三秒片段被 ffprobe 单帧 0.04 秒误拦截，影响时间线 QA 与导出调用方 → 定向测试图片保持、视频越界及画幅警告，集中构建候选 0.97.71 → 同一候选生产加载、真实项目 1080×1920 导出与产物核对后结束。

- 用户授权：修复并导出；不修改其他封面插件已有改动。
- 修复：媒体规格检查只对有时间边界的非静态图片素材执行源时长检查。
- 构建卫生：候选构建触发的全包 Go 测试首次失败，发现版本化 `terrain-route-camera` 模板仍默认 JPEG，与 lossless PNG 合同测试冲突；模板现将最终帧默认格式设为 PNG，保留 `--frame-format=jpg` 快速测试选项。修复后合同测试与本次两个定向用例共 3 项全部通过（2.552s）。插件构建工具的全包执行在 300 秒超时；当时插件二进制已更新。之后正式打包、候选校验及测试通过。
- 定向用例：TestTimelineMediaSpecEvaluationHoldsStillImageForClipDuration、TestTimelineMediaSpecEvaluationBlocksSourceRangeBeyondFile。2 个匹配，均通过（go test -count=1 -run '^TestTimelineMediaSpecEvaluation(HoldsStillImageForClipDuration|BlocksSourceRangeBeyondFile)$' -v .，2.473s）。图片测试同时保护画幅警告。
- 候选：0.97.71，副驾 UI 修复最终激活 SHA-256 `488b986685ba982506612d9419687e154ef4c17763647af8bb4a0dab731c010f`。候选测试 manifest、依赖、包、命名、冲突、生命周期均通过；运行时传输探测触发插件不支持的探针返回，但 lifecycle 注册/注销/重注册通过。候选激活于 production profile 的原有 `himind-short-video/dist` 工作区；previous_sha256 为包含 Go 修复的根工作区候选 `e4e20d42ed02b068cb906398883824a4266548b0a5be05c446a020ee5b94a8c1`。
- 缺失副驾原因与修复：此前只运行 Go 插件构建，没有按 `scripts/package-workbench.ps1` 重建前端静态包，因此新候选带着旧的 `plugins/.../ui/app/assets/index-CxrF6QZG.js`，缺少 `ui/src/app.tsx` 中现有的副驾启动按钮。按正式脚本完成 TypeScript 检查、UI 构建及定向 UI 入口 Go 测试；新 UI 包 `index-DDP-230s.js` 包含“打开创作副驾”及“副驾”字符串，SHA-256 `ff4718b36175246831d416fe4cb2112762f737cfa2d304433b5bf2d3b1e631ad`。未改动副驾源代码。
- 生产应用验收：按 workspace 匹配重新激活 dist 候选后，从 production Agent「插件应用 → 自媒体创作台」真实入口打开成功。窗口“自媒体创作台”里 AX 显示顶栏按钮“关闭创作副驾”、对话框标题“创作副驾”和空态“先选择一个创作稿”；点击关闭后顶栏变为“打开创作副驾”，再点击可重新打开。空态说明未选择创作稿，符合当前项目库视图。未重启 Agent。
- 包装次数：完整 package 2 次（同一 0.97.71 功能批次中的初版和 UI 资源修正）。源码 UI 入口未改动，只重新构建了静态 UI。候选草稿保留 1 个版本；激活 SHA 与 previous SHA 两个 dev-versions 槽位分别为 `488b986685ba982506612d9419687e154ef4c17763647af8bb4a0dab731c010f` 与 `e4e20d42ed02b068cb906398883824a4266548b0a5be05c446a020ee5b94a8c1`；未删 previous SHA 槽位。
- 临时打包清理：尝试移除本轮临时 `.hmpkg` 与候选 staging 目录时，PowerShell 文件删除命令被执行策略拒绝；临时文件保留在仓库根目录、`dist/`、`.candidate-stage-media-workbench-09771/` 和 `%LOCALAPPDATA%\Temp\himind-workbench-copilot-09771-20261210/`。未尝试绕过执行策略。
- 源码校验：`timeline_delivery.go` SHA-256 `df0753c74beb756b6402b02e33ee89b747feca7c7e7a05ba5107f6b4e9143b96`；`timeline_delivery_extra_test.go` `cafcff40da52297d16eeed58c18a1c26e445e2b56889db37f9ec46d0861b5a8a`；`render.mjs` `92615b2fbe3ee48107848d632665da3095c38a9cccf8fe8f863989d4e3fcc56b`。
- 实例：PID 46440，端口 18181，profile production，宿主 0.3.94；不重建或重启宿主。
- 实际工程：yilu-trio-cover-20261206；素材 artifact-1796909827577018900，1080×2400 JPG；目标 1080×1920、30fps、3秒。
- 项目时间线第 6 版保存为画布 1080×1920、90 帧（3秒）。时间线 QA passed，保留 `MEDIA_ASPECT_RATIO_MISMATCH` 警告（图片 1080×2400，竖向裁切边缘）；静态图片单帧时长不再阻断。
- 导出 artifact：`artifact-1796911444759810100`，`E:\HiMind\创作项目\艺路繁华\日常练习\yilu-trio-cover-20261206\.himind-media\artifacts\artifact-1796911444759810100.mp4`，433406 字节，SHA-256 `ea80aa0b54972b608fbbd8d5cbc26988e3a497e6c08beae284478aaa903bf771`。ffprobe 确认 H.264、1080×1920、30fps、3.000秒；交付 QC passed。响度项因静态图片无音轨发出 warning，不影响视频质量通过。
- 真实 UI：本轮实际界面验收未完成。目标创作台 WebView2 窗口的 CUA 句柄返回前台 Chrome 内容/不可用 AX，无法核对刷新后的项目卡片与文案；不记为通过。生产领域能力已确认时间线与导出状态，视频文件及 QC 已确认。
- 完整打包次数：1 次（0.97.71）；保留的版本：当前激活 0.97.71 与 previous_sha256 0.97.70；插件 dev-versions SHA 槽位清理 0 个、释放 0 B。候选草稿目录最多 1 个版本；本批不删除 previous_sha256。
- 其他未覆盖：未生成新封面；旧封面已显示 stale，因用户只要求修复视频导出而保留原状。封面插件已有改动未触碰。
