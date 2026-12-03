# 旧工程画中画尺寸与默认值 · 0.96.474

旧Timeline缺素材宽高时，编辑预览不能用540宽proxy当原素材。proxy.build现在用有界15s ffprobe仅查源尺寸，build/cache均返回source_width/height；编辑器只存临时预览元数据，不改写Timeline。探测失败时用原件intrinsic尺寸。叠轨Inspector缺省scale同步渲染0.35，主轨仍1。

门禁：500UI/typecheck/Vite、宿主check:ui；真实FFmpeg build/cache几何2.347s、Gateway完整Go137.675s、候选门禁通过。首个测试lavfi d=.2不支持，改0.2后通过，原件保留。

真实生产三组：缺宽高的三素材工程，原320x180画中画、80x40下层、默认.35和.5透明混合、显式.5/UndoRedo、水平修改/保存重开、主轨默认1；保存后媒体仍缺宽高、scale仍省略。真实导出180帧/30000:1001fps6.006秒，13核对帧/成片已知颜色通过。仅独占测试原件制造探测失败及实际读取错误，释放句柄后真实重试，原件固有尺寸恢复正确。生产cache两次均返回三素材正确原尺寸。

144资源源码/active/双包一致，旧三+ASR+R809+R812工程SHA保全。宿主构建等待300s超时后实际完成，未重复构建；UIA COM节点替换失败后改动态重新取字段再验，未掩盖失败。

证据：.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r816-overlay-metadata/summary.json、e2e-result.json、output-e2e-result.json、error-e2e-result.json、真实DOM和PrintWindow原件。回滚点before/。

PID37440/18181/production/0.3.93 release0173691；C:/Users/mrma6/AppData/Local/HiMindAgent/versions/0.3.93/himind-agent.exe，保持运行。未改Agent、未commit/push/publish。

仍开放：叠轨旋转、主轨位置裁切语义、变换动画/蒙版、实时调色转场、复杂性能和完整A17/A18。下一批叠轨旋转。
