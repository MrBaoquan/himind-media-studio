# Resolve渲染帧率与真实规格

0.96.456，R762–R764。修复渲染脚本把timebase.num直接作为fps，改为num/den。准备结果与渲染说明共用画幅/有理帧率规格；无效、非整数或非正值不静默替换为2160×3840/50fps。应用层唯一Timeline未改型，宿主未改。

475UI、typecheck、Vite、宿主check:ui通过。首次Gateway构建请求300秒超时保留attempt1记录，改生产宿主真实开发入口构建并启用456后，Gateway完整Go112.086秒通过。包校验通过；Gateway重复保存候选被来源保护拒绝（现有候选来自真实源码工作区，制品位于evidence），未移除登记或覆盖。继续使用宿主原候选，通过统一extension.test并重新确认，独立144资源源码/active/两包内容同源。通用transport probe仅错误响应，不证明业务功能。

真实窗口460862、标题自媒体创作台，生产PID37440 / 18181 / production / Agent0.3.93 release0173691，C:/Users/mrma6/AppData/Local/HiMindAgent/versions/0.3.93/himind-agent.exe。6组实际UI交互84.891秒通过：正常入口与空态、准备busy/取消关闭保护、离线准备完成显示320×180 /29.97fps (30000/1001)、发送禁用、重检测保包、未保存阻挡/Undo恢复。R749r2时间线SHA4ac33c2578987bb04691e89a7b398ba98dc66d1abe23297266b04fd94f7fbfdd不变。DOM几何未验，UIA原生矩形/截图保留。

为补在线验收调用官方launch_resolve，60秒启动超时；API仍不可用。未发送、未渲染、未操作已有Resolve工程；不能把UI规格或纯参数测试当实际编码结果。当前Resolve在线render/QA/roundtrip及磁盘交换包校验仍待验。另只读确认media.ai.runtime.status存在本机Whisper能力，但二进制/模型均未安装；未下载或改AI配置。

宿主包SHA4736da797fd3dc4eefe0f364da23e8356349a3565f8247b6a746aa9852846757；Gateway包SHAe34afe07691c14514f590fb567e69ac90ce26f4e172f5fed2fe7cc0325522781。证据evidence/r762-resolve-rational-render/summary.json，回滚点before逐文件备份；Agent持续运行，不commit/push/publish，不整体回滚。A17/A18仍开放。
