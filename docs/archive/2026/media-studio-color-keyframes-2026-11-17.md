# 颜色关键帧精修 · 0.96.465

同一长任务 R789–R792，适用 Windows 桌面剪辑区。只关闭颜色关键帧精修子项，A17/A18、CG08/CG10整体仍开放。

## 改动与原因

- 基础调色按播放头局部帧显示插值；已有动画时，修改现有点或自动插入完整的四通道点。修复原属性区只改基础值、动画仍沿旧曲线求值的问题。
- 紧凑图标提供前一点、菱形增删、后一点与移除动画。逐点可定位或删除；移除动画或最后一点保留当前外观和 LUT。旧重复点按同帧最后值兼容，新编辑保持每帧唯一点。
- 播放头在片段外禁止动画参数编辑，锁轨/锁片段禁止修改；数值沿用 Enter/失焦确认、Esc取消及就近错误提示。
- 渲染器修复首关键帧晚于零时向前外推的问题，首点前保持；渲染前合并旧重复点，不改变保存对象。线性插值与末点保持继续复用现有渲染链。

应用层文件：`color-keyframes.ts`、`color-inspector.tsx`、`panels-media-inspector.tsx`、`styles.css`、`timeline_export.go`，以及相关测试、Manifest与生成资源。没有修改 Agent 宿主或添加另一套 Timeline。

## 门禁

487 UI tests、TypeScript、Vite、宿主 `check:ui`、Go定向测试2.000秒、模块vet通过。生产 Gateway 完整插件构建124.532秒，包校验、候选测试/确认、统一测试通过。

真实宿主 UIA“构建并生成测试制品”在300秒等待上限后完成，后续从注册表与真实宿主“开发版已激活”确认465。等待超时原件保留；没有重试启动 Agent。

144资源源码、active目录、宿主包、Gateway包逐项一致。宿主包SHA-256：`8613fd11bee44173f5a75e9dc938298cbcd8330d2d0933d34493e0092992041a`。Gateway包SHA-256：`c45cb1bfb3121e8957149ff53ce1557082b82d540a6d43e6a161bfd96ea4225e`。包容器哈希不同，内部文件一致。

## 真实生产验收

项目“R789 颜色关键帧精修验收”，160×90，120帧，30000/1001fps，通过原生产宿主入口重开扩展。

1. 选择视频→属性→调色，静态值与空动画禁用态正确。
2. 第30帧加点并改亮度0.1，第90帧改0.3自动加点；第0帧保持0.1，第60帧插值0.2，再改0.25自动加第三点。
3. 菱形/逐点删除、前后导航、一次Undo/Redo、移除动画保留当前值、越界2触发“亮度应在 -1–1 之间。”且不改点，均通过。
4. 保存第5版，实际磁盘点为30/0.1、60/0.25、90/0.3；锁轨禁改，两次局部Undo恢复锁操作；关闭扩展并从宿主重开，三点与60帧0.25保留。
5. 真实“核对当前帧”显示第60帧导出图，移动播放头恢复代理；真实导出按钮产出120帧、29.97fps、4.004秒MP4，血缘第5版。

9个采样帧0/20/30/45/60/75/90/110/119，动画核对PNG与相同静态调色PNG的RGB最大差为0；最终H.264采样与动画核对PNG最大差也为0。真实能力ID为`media.workbench.timeline.frame`；导出由界面调用既有后台作业能力。

页面主链在attempt9后修正解锁按钮selector分段补证，不称首轮单次全链通过。数字字段提交的busy等待、aria-expanded/Toggle、加载竞态、实际素材名称等驱动失败均保留。导出套件修正datalist字段角色和初始完成文案后，attempt3连续通过。独立复核的首个断言误用了TAP输出前缀，修正为实际Node输出后通过，原件保留。

## 证据与边界

原件目录：`.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r789-color-keyframes/`。关键文件为`e2e-result.json`、`frame-pixel-result.json`、`export-pixel-result.json`、`summary.json`、`resources465.json`，截图`03-navigation-delete-invalid465.png`、`06-reopened465.png`、`07-ui-frame-verified465.png`、`09-real-export-completed465.png`。

保存Timeline SHA：`1ef5580483b4d7a78cb17d29153d44bb8446735d1743ebb45db1fad4ac0dca76`。原R769第14版和R787第9版字节不变。本轮仅验证亮度动画的真实像素路径；其他三个颜色通道具备求值测试，尚未逐通道真实成片核对。不将灰度样片结果扩展为LUT/HDR/色彩空间等价。

DOM调试不可用，几何未验证；UIA矩形和截图不代替DOM测量。窄屏/读屏/200%继续排除。统一变换关键帧/缓动、可视化LUT、跨片复用与完整实时合成仍待后续。

生产实例保持运行：PID37440，18181，production，Agent0.3.93 release0173691；安装产物`C:/Users/mrma6/AppData/Local/HiMindAgent/versions/0.3.93/himind-agent.exe`。创作台窗口8654374。未commit/push/publish，未重启或替换宿主。
