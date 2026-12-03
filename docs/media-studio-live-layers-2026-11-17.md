# 多视频轨实时预览 · 0.96.473

代理从只显示最高视频轨改为同时显示所有未隐藏的视频轨。按文档顺序与FFmpeg一致，逐轨预加载当前/下一片段，原尺寸PIP缩放、位置、透明度叠加；状态覆盖全部可见层，底层读取错误不会被上层ready覆盖。媒体内部圆角归零，舞台外框继续保留。

门禁：499 UI tests、typecheck、Vite、宿主check:ui，生产Gateway完整Go120.444s及候选统一门禁通过。真实宿主菜单构建并本地启用，无Agent改动。

实机：独立三层已知色块工程，.5混色、原尺寸缩放、水平修改、UndoRedo、内部角点、11起止/零alpha边界、保存/真实重开通过。真实导出180帧/30000:1001fps/6.006秒，13帧核对图与导出已知颜色/层序通过。独占测试底层原件和代理使实际读取失败，上层ready仍显示底层错误；释放句柄、点真实重试恢复，Timeline不变。

驱动限制：原生诊断热键偶发超时；初次重开把说明文字当就绪导致提前取图，原件保留。后续精确匹配badge并用相同最大化布局已测DOM补证；非首次整链通过。屏幕RGB使用同窗口原色基准，FFmpeg已知像素另验。

144资源源码/active/宿主包/Gateway包逐项一致，旧3工程、ASR及R809工程SHA保全。制品SHA与窗口身份见证据summary.json、error-e2e-result.json。

实例：PID37440，18181，production，0.3.93 release0173691；C:/Users/mrma6/AppData/Local/HiMindAgent/versions/0.3.93/himind-agent.exe。保持运行，未commit/push/publish。

证据：.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r812-live-layers/，包括summary.json、e2e-result.json、output-e2e-result.json、error-e2e-result.json及真实DOM/PrintWindow原件。回滚点before/。

仍开放：缺少原尺寸的旧工程可能误用proxy尺寸；叠轨Inspector缺省显示1而渲染缺省.35；叠轨旋转、主轨位置裁切语义、变换动画/蒙版、实时调色转场、性能与完整A17/A18。下一批先修缺省和源尺寸，不能把本批称为完整合成完成。
