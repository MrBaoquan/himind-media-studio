# 跨镜头调色复用 · 0.96.466

同一任务R793–R795。复制当前帧的亮度/对比/饱和/Gamma及LUT，粘贴为静态外观；动画替换有明确提示。单/多选复用既有原子命令，一次撤销；锁片段/锁轨、混合字幕/音频、目标失效和相同值整批保护。调色预设统一收纳，四参数以外的时间/源区间/声音/构图/来源保留。

491 UI测试、typecheck、Vite、宿主check:ui、生产Gateway完整Go121.058秒及候选全门禁通过。真实宿主入口构建激活，144资源源码/active/两个包逐项相同；具体包路径与SHA见任务evidence/r793-color-reuse/summary.json。

真实工程“R793 跨镜头调色复用验收”：当前帧复制不产生修改；单片段粘贴/相同值禁用/一次UndoRedo、原动画替换与恢复、源动画保留、锁轨禁用、保存实际重开4组通过。真实Ctrl多选b+c粘贴产生2命令，一次Undo恢复两片段；Redo保存r5，混合锁轨/字幕整批禁止；实际重开两片段静态.1保留，共3组通过。测试分段修正定位与默认speed1保全断言，失败原件保留，不称首轮单次全链。

真实核对190帧、界面导出270帧30000/1001fps9.009秒MP4；11采样RGB均值与同版核对PNG差0。此导出关闭台词烧录；不能外推字幕像素验证。R769r14/R787r9/R789r5三个原工程SHA不变。

原capture_as_image为屏幕裁片，可能含覆盖应用，不能作产品视觉证据。改用PrintWindow，实际图为13/15/16/17/18/19/20的actual-window.png；保留UIA树与事件原件。DOM接口不可用，几何未验证。

独立复核发现主轨opacity写入RGBA后转yuv420p丢失alpha、显式0因float omitempty被省略。调色复用只保证原透明度属性保全，本批不声称透明度效果正确；R796接续整改。主轨scale/rotation、统一变换动画/缓动、可视化LUT和完整实时合成仍开放；A17/A18/CG10整体保持开放。

Agent PID37440/18181/production/0.3.93 release0173691保持运行，安装产物C:/Users/mrma6/AppData/Local/HiMindAgent/versions/0.3.93/himind-agent.exe，创作台6160610。未重启/替换宿主，不commit/push/publish。原件位于同一任务evidence/r793-color-reuse，回滚点为该目录before逐文件备份。
