# 手工剪辑的目标时长与实际成片长度

2026-11-16，0.96.451，Windows正常桌面。生产PID37440/18181/production/Agent0.3.93，安装版路径C:\Users\mrma6\AppData\Local\HiMindAgent\versions\0.3.93\himind-agent.exe，始终保持运行。

问题：手工source_cut创建时默认15秒Recipe被当作成片强制长度，实际Timeline5.005秒无法从真实导出页导出，项目属性又没有有效修正路径。

实现：无关联创作稿、无已保存AI计划的source_cut/blank，已有Timeline作为实际长度。项目15秒继续作为可检查的目标事实，不写回或覆盖项目/时间线。模板/代码/关联稿/实际AI计划及额外时长事实仍严格校验；无Timeline时不编造实际长度。新增Capability级文件保全、有理fps、计划/额外事实/缺时间线回归。

门禁：针对Go通过，生产Gateway完整Go112.140秒、目录/包/候选/统一测试通过，宿主check:ui通过。前端资源逐字节等于450，复用已通过469UI/typecheck/Vite，不声称本版重跑前端。

真实界面5组单次35.591秒通过：R749入口不再有错误banner；真实导出页清空保存目录并选不落地/母版，仅生成项目产物；ffprobe150帧/30000/1001/5.005秒并含音轨，实际解码0/75/149三帧全黑；模板R751仍显示冲突并禁用导出；空项目无虚构时间线、生成禁用；切回手工项目恢复可导出并刷新重开，Timeline字节不变。截图03-exported-project-artifact.png、04-template-conflict-still-blocked.png与07-reopened-manual.png，窗口“自媒体创作台”。本版没有布局改动，未重复全屏几何。

初六次UIA驱动失败原件attempt1–6保留：保存目录dat​​alist的Edit/ComboBox映射、搜索范围及原生select选项异步挂载/按键未选中。最终通过真实控件枚举、先确认已有选择、原生Expand后等待ListItem并SelectionItem完成，未绕过UI或调用delivery.publish。宿主启用后的短暂COM失败保留activation原件，注册与宿主可见451已复核。

独立144资源源码/双包/active同源，宿主SHAaa539ecd5620e73d3b296555c527e2b425bf1a0c8754999b5652630c720675aa，GatewaySHAa498976c50ec2b9866fe637c9d8f6a13b4d4fbcff0b1c9132c238437ccc97b98。证据evidence/r751-manual-duration451/summary.json、scoped-duration451.patch及before/。无commit/push/publish、AI服务修改或付费调用。

未完成：CG01–14、A17/A18整体保持开放；ASR无Provider，实际识别/校正添加未验。下一音频bus检查应复用导出变速/淡变并隔离报告输出，之后继续NLE时基/Solo及核心剪辑链。用户排除窄屏、读屏、200%。
