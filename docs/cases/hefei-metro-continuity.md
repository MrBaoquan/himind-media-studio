# 合肥轨道十周年 · 续作与交付回归

用于自媒体创作台 0.97.79。示例验证时使用工程副本。受管项目、素材与个人路径不随仓库提交。

## 换会话后先查看哪一版

在项目库打开工程，进入「续作与交付」。先看项目名、上次决定和最近任务，再看「确认与对照」及「交付归档」。直接交付的版本可能比项目库最新的渲染任务更新。应以归档的版本名、文件路径、内容摘要和源版本为准，并在使用前核对实际文件。单独归档不会发布作品或替它通过平台检查。

自动化接入时调用 `media.workbench.project.context`，带上 `workspace_root` 和 `project_id`。读取 `continuity`、`references`、`jobs`、`artifacts`、`review_keys`。更新走 `media.workbench.project.continuity`，同时传入最新 `studio.version`、`studio.action` 与变更字段。旧版本写入会被拒绝，重新读取后再合并。档案位于项目的 `.himind-media/projects/<id>/continuity.json`。

- `note` 保存已选方案和下一步。试验方案和正式决定分开记。
- `confirm` 保存确认点的 key、label、seconds，以及可选的 source、clip、sample。绑定的源文件路径相对工程根目录，音频和归档文件相对工作区。只核对实际绑定项的摘要。标志、日期、车头共用同一脚本时，改动脚本将触发整项复核。需要独立继承时，将不同设计拆到不同文件或片段。确认点可在同一时间码对照当前成片和样片。用 `release` 解除单项保护。
- `cue` 按唯一 id 记录一次播报，分别保存台词及读音、音色、情绪、录音、入点、停顿、增益和压低幅度。`mix` 使用现有音频，复制视频流。底片建议选无旧播报的音乐和环境声版本，避免人声重叠。
- `patch` 在恒定帧率、同尺寸同帧率视频之间替换选定区间，素材从对照样片开头截取。保留主片原声，首次建立分段缓存，再改相同源片、相同范围可复用左右段。新成片单独登记。
- `archive` 需要版本名和母版，可附手机版、封面和发布文案。保存路径与 SHA-256。移动文件后需重新关联。

## 检查与恢复

`media.workbench.quality.artifact.record` 接收项目、产物编号、原文件 SHA-256、`background: true` 和 `inspection`。direct 读头，standard 抽查三个时段并检查响度，deep 完整解码计帧。前两档用于快速判断，只有 deep 复检更新正式结论。后台任务用 `media.workbench.render.status` 和 `media.workbench.render.cancel` 查询或请求停止。同一原件有活跃任务时先返回该任务。需要换档时等待结束或取消后再提交。

遇到中断，先查任务号和文件摘要。未收到写入结果时先读项目档案和最近任务，防止重复排队。中断后从同一原件重新检查，无需重新编码。过期心跳、检查失败和内容不合格分别处理。工作时限根据分辨率、帧率、时长及实测解码速度调整，连续 90 秒无帧进展触发停止。提醒可查看局部时间、采样线和小图，并用 `review` 记录理由。复核键绑定成片摘要、检查项、提醒和证据，复核不能覆盖严重错误。AI 客户端额度、宿主连接、渲染失败与质检错误应分别记录。

封面目录读取遇到临时断连时回退到当前会话内同一工作区的缓存。皖美拾光另有[中英联署原版](../../asset-packs/wanmei-shiguang-cover-final/1.0.0/README.md)，本地素材库的 `render-wanmei-cover.ps1` 可在不联网时合成。确认模板版本和底图后指定新的 PNG 输出路径。

## 可重复验收

1. 第四版原件为 2160 × 3840、30 fps、300 秒。设置 `HIMIND_METRO_ROOT` 为工作区、`HIMIND_METRO_REGRESSION_VIDEO` 为原件绝对路径，在插件 Go 模块运行 `go test . -run '^TestMetroLongReadOnly$' -count=1 -v`。应读到 9000 帧。缺少审计适配器时文字检查应显示跳过。
2. 在隔离目录复制原件及登记摘要，模拟心跳中断。再次对原件排队，重复提交应获得同一个活动任务号。取消并重检，应仍为同一文件和产物号。实际回归中平坦段位于 255 秒、采样线 y=2841。该提醒不代表出现黑帧。
3. 用第五版工程的干净副本和 62 秒日期动画样片登记 4 秒的轨道标志确认点，绑定 reel/stage.cjs。复制生成独立工程，修改另外的日期文件不触发标志确认。在副本移除标志调用，排队前应提示 4.00 秒和轨道标志。恢复后，副本仍需自己的预览，不能继承旧工程的通过状态。代码副本保留依赖清单和锁文件，需按工程准备运行依赖。
4. 登记 300 秒的工程请求 180 秒渲染，应提示差异。9∶16 画面检查顶部标题中心和中下部右侧控件避让。将两次幸福坝播报分别定位到第 1693 和 5671 帧，改第一段停顿后验第二段各项不变，并比较混音前后视频流摘要。
5. 在插件模块运行 `go test . -run '^(TestReviewEvidenceAndIsolation|TestContinuityScopeCopyAndGate|TestContinuityMediaReuse|TestInspectionHeaderAndFailure)$' -count=1`。在 ui 目录运行 `node --experimental-strip-types --test tests/douyin-safe-area.test.mjs tests/project-status.test.mjs tests/capability-retry.test.mjs`。
