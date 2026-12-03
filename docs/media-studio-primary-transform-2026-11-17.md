# 主轨缩放与旋转交付记录 · 0.96.472

主视频原有缩放、旋转字段保存后未进入代理或FFmpeg。现先执行原fit/crop，再绕画布中心缩放和顺时针旋转、黑底补齐至固定画布。保留旧scale=0/缺省解释为1，编辑范围0.05–4，拒绝非法值。

验证：496 UI tests、typecheck、Vite、宿主check:ui与Go vet通过；生产Gateway完整Go121.371秒及候选统一门禁通过。真实生产属性编辑、Undo/Redo、非法0/5提示、保存重开三组；真实按钮输出180帧/30000:1001fps/6.006秒，12采样核对帧与成片已知像素通过。屏幕颜色使用同窗口无变换视频基准；不宣称屏幕RGB等于源文件RGB。初次颜色断言及导出下拉驱动失败原件保留，调整后分段验收通过。

144资源源码/激活目录/宿主包/Gateway包逐项一致；旧三工程与ASR工程SHA不变。宿主包SHA cf79fbb1e1e2292ac6e5910c351f25397d7271fc3a6ffff476e99e3490e0bf41。

真实实例：PID37440，18181，production，0.3.93 release0173691；C:/Users/mrma6/AppData/Local/HiMindAgent/versions/0.3.93/himind-agent.exe。窗口12324330，验收结束保持运行。

证据：.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r809-primary-transform/summary.json，及同目录e2e-result.json、output-e2e-result.json、resources472.json、真实DOM与*-actual-window.png。回滚点同目录before/，未整体回滚现有dirty。

仍开放：基本叠轨实时合成、内部画面圆角、主轨位置与裁切语义、变换关键帧/蒙版、完整CG01–14与A17/A18。本批仅关闭主轨静态缩放/旋转子项。未修改Agent、未commit/push/publish。
