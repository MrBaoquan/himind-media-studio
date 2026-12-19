# 叠轨调色与变速 · 0.96.470

上层画面原来使用独立简化滤镜，忽略片段调色、颜色关键帧、LUT与速度。已提取主轨的片段局部时间和调色滤镜供叠轨共用；完成调色后才移入绝对时间轴，并使用半开帧区间避免结束帧残留。Alpha在调色后作用，继续显示下层。

## 门禁与真实验收

- FFmpeg定向像素/编号帧测试5.837秒、go vet、完整Gateway Go137.334秒、源/包校验、候选/统一测试通过。真实宿主入口构建并激活470。宿主check:ui通过；未修改前端资源，沿用469的494项UI测试，未重复构建UI。
- 生产PID37440 /18181 /production /0.3.93 release0173691保持运行，未重启或另起Agent。真实入口→选上层片段→调色.3/核对帧→UndoRedo/无效2→颜色关键帧local10/30→local20插值.15→保存/实际关闭重开；0.5与2倍速度属性/实际核对/结束帧通过。
- 一次UIA快照节点失效中断，产品保存重开断言当时已通过；保留ui470-attempt1.log，加入快照重试后分段继续。不得称首次单次全链通过。
- 实际导出按钮生成180帧/30000:1001fps/6.006秒；23个PNG/MP4采样均一致，9个独立编号采样符合所选源帧及速度。首关键帧前保持、插值/归零、片段前后黑帧符合期望。
- 独立复核144资源源码/active/宿主包/Gateway包逐项相同；本次仅grade.color变化（speed缺省1显式化），原base/slow/fast与R769/R787/R789/R796工程字节不变。

## 证据和边界

原件在`.himind/long-tasks/20261108-unified-media-studio-maturity/evidence/r801-overlay-time-color/`，索引summary.json、resources470.json、e2e-result.json、output-e2e-result.json；实际窗口截图为*-actual-window.png。UIA矩形不等DOM几何，几何未验证。

已复现旧版亮度0/.3都为RGB128的原件在r798-opacity-preview-matte/overlay-color-open-finding.json。本批已修该输出路径。完整实时多层调色合成、叠轨转场/蒙版、主轨缩放/旋转、统一变换动画与CG01–14整体仍开放，A17/A18保持开放。

仅改应用层唯一Timeline与扩展；未改宿主，故不重跑Rust编译。未commit/push/publish或整体回滚已有dirty。回滚点为本证据目录before/，保留469和470候选包。
