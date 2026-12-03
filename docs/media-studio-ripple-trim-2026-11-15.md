# 同轨波纹边界修剪 · 0.96.413

UI70在生产412复现：选择“波纹”工具后，将第二段片尾缩短10帧，片段由51帧变为41帧，但第三段仍在80帧，未跟随到70帧。已单次Undo恢复，无测试保存。

413在拖动开始时捕获波纹意图，将两侧边界统一送入应用层trim_edge执行器。普通修剪保留其他片段的位置；同轨波纹修剪按净时长变化移动后续片段。片头波纹修剪保持时间线入点，改变源入点与时长，保留源出点；片尾保留入点，改变时长与源出点。时长修剪入口复用相同执行层，不新增Timeline或Agent领域对象。

执行前检查锁轨、锁定目标、被移动的锁定后续片段、源不足、零时长和重叠，整批失败不留下部分修改。工具提示明确仅同轨联动。跨轨同步、关联音画、拖动过程的后续片段预览、拖动Esc取消、播放头修剪与快捷键、时基按钮、保存重开仍开放。

门禁：typecheck、391/391前端测试、实际UI build和Agent frontend check:ui通过。Gateway完整Go测试100.789s、二进制构建、包校验、候选和统一测试通过。新增Go测试覆盖25/30/50/30000÷1001时基、0.5/1/1.5/2倍速、左右增减、普通/波纹区别及锁定/源不足/重叠原子保护。首次测试fixture缺少源秒时长导致预期不成立，补齐fixture后通过；失败响应及旧fixture保留，没有放宽产品校验。

仅应用扩展变更，未改宿主/Rust，未重建宿主或重跑Rust门禁。既有UI bundle超过500kB提醒仍存在。

真实production单次4/4通过，48.215s，不使用computer-use或模拟桥接：

| 路径 | 期望与实际 |
| --- | --- |
| 普通左右修剪各缩短10帧 | 右修剪第二段start29/duration41；左修剪start39/duration41；第三段均保持80 |
| 波纹左右修剪各缩短10帧 | 第二段start29/duration41，第三段80→70；其他轨不变，各一次Undo |
| 波纹片头向左扩展10帧 | 第二段start29/duration61，第三段80→90；一次Undo恢复 |
| 锁定V1再拖动 | 中文锁定错误，片段没有部分修改；仅测试锁轨本身一次Undo恢复 |
| 全屏波纹修剪 | 第三段移到70；Undo→Redo→Undo正确；退出后无选择切换工具不写入 |

每次拖动保存真实DOM矩形、UIA物理矩形和坐标换算，未用截图推测几何。原件位于r537-ripple413-e2e，各操作保留PNG、UIA及DOM；最终99-restored-r46确认8片段及“输入文本”保留、未保存测试修改。锁定后续片段和其他源边界组合仅有应用层测试，未在用户工程人为制造状态，不冒充实机通过。

142个资源源码/包/active一致；54业务文件与最新授权保存后的r46基线相同。生产PID24844 / 18181 / production / Agent0.3.93 release/0173691保持运行，扩展工作区2个；宿主3543392、创作台3673844。Agent路径为C:\Users\mrma6\AppData\Local\HiMindAgent\versions\0.3.93\himind-agent.exe。

本地启用包：C:\Users\mrma6\AppData\Local\HiMindAgent\plugin-drafts\com.himind.media-workbench\0.96.413\com.himind.media-workbench-0.96.413.hmpkg。

SHA256：`7ca4bfa5490fe1592df422acc60e07b2c33669e73e61d7cfa725fb9735fc37c7`。以真实宿主最终启用包为准，原始Gateway候选另行留存。

局部备份r535-ripple413-implementation/before；5文件精确补丁r538-ripple413-final/scoped-ripple413.patch；失败HTTP原件、菜单首次未打开及恢复记录全部保留。其他未提交改动未回滚，未commit/push/publish/付费外发。

独立只读复核见r539-ripple413-review/review.json。A17/A18及CG01–14保持开放，36编号矩阵仍14已验/21部分/1移出。用户排除专项未重跑。
