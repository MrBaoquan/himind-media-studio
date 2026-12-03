# 片段属性体验优化

## 0.97.13 监视器调色修复

沿用0.97.12 → 调色后原始代理图无变化，影响所有Color/LUT与监视器消费者 → 本轮只改前端，定向验证来源变更、同帧连续编辑、播放抑制、最新结果及过期保护，前端构建后复用明确哈希的既有后端二进制 → 生产暂停画面自动更新、撤销恢复及原项目未改后收尾。当前Go源码不变，不重试上一批600秒超时的无关后端构建；二进制复用必须逐字节核对上一成功包。

实现：暂停且播放头有画面时，500ms静止后自动调用真实timeline.frame；同一来源只尝试一次避免错误循环，运行中不再并发，变更后丢弃旧结果并在原请求结束后生成最新来源。调色时自动暂停并把播放头限制在选中片段内，避免改A却看B。播放仍用原代理，暂停重新生成导出效果；此边界在监视器与调色面板明确显示。

验证与交付：类型检查、前端构建通过；frame-preview-policy、lut-thumbnail、timeline-color-reuse定向8例通过，验证暂停/播放、同来源不循环、帧/稿件/工作区变化、运行中抑制并在结束后采用最新来源。复用0.97.11成功构建且与本次二进制逐字节一致的后端（e4b9af1b43bd33e61e4da9448ecac6d871b9e8b64dfe7915b5550da0d2fbce85），本轮未运行或宣称新的Go全量通过。extension.plugin.validate、package、candidate save/test/confirm/activate成功；candidate test仅运输/注册门禁，业务另行验收。0.97.13包及生产激活SHA为`5d135fa0f8de6b5827440db18585140490cd6a501768d9902a863e1109637aab`。宿主check:ui复用前批通过结果。

真实UI：生产创作台恢复并刷新新前端后，发现本机存在用户9项未提交草稿，已通过真实“恢复到编辑器”恢复，未保存或清除。播放头90帧，暂停后无需点击预览，监视器自动显示“导出效果 · 第90帧”。选择纪实黑白后自动生成灰度画面，UIA定位导出图像截取，RGB相邻通道平均差0.0111（8位像素），证据monitor-auto-mono.png及其picture原件；随后真实撤销，当前滤镜恢复“自然清透”、亮度0，监视器自动重新生成彩色画面，证据monitor-final.png及monitor-final-uia.json。全程未点“刷新调色预览”。原有用户草稿仍显示未保存，不擅自写入项目。API比较timeline-before-monitor.json与验收后持久化timeline完全相同，monitor-integrity.json核对生产激活版本和摘要。

限制：亮度数值的独立UI自动化在UIA Spinner写入能力及不可见窗口截图处失败，未提交该数值改动，不能记为该分支真实通过；LUT切换与撤销真实路径已闭合。播放仍不实时叠加LUT，自动导出帧需要本机渲染时间；持续播放仅显示代理，暂停更新。真实DOM几何与控制台日志未验证。生产实例PID19604、port18181、profile production保持运行，未重启宿主。前期自动化曾因窗口未真正前置导致未刷新旧资源，已原生恢复窗口后刷新并确认新文案与新行为；失败原件没有删除。

## 0.97.12 续批

沿用0.97.11及原有未提交改动 → 本轮风险是宽窗面板生命周期、CUBE解析与卡片图像消费者 → 定向验证三线性插值/红轴顺序/错误数据，复用既有色彩修改测试；集中前端构建及扩展候选门禁，生产界面验证常驻与卡片 → 卡片真实可见、应用/撤销成功、项目无变化后结束。宽窗常驻，不再恢复旧收起偏好；窄窗保留抽屉。卡片按可见区域排队读取真实LUT并应用同一代理参考画面，不能读取时使用明确标注的原创标准参考画面。参考图不修改、不上传原素材。

本轮结果（0.97.12）：

- 1000 CSS px及以上固定属性检查器，主编辑区留出右侧宽度；不恢复旧收起偏好。Esc取消选片后仍显示空态；宽窗“属性”入口只定位/展开，不再切换收起；关闭按钮仅窄窗出现。返回宽窗自动常驻。
- LUT两列卡片使用同一未调色代理帧，中心等比裁切生成缩略图，逐卡读取真实CUBE并执行三线性RGB插值，显示名称、资源库、已选；只加载可见卡片，队列并发2，固定版本缓存。手动“更新参考画面”统一换帧。源画面无法读取时显示“标准参考画面”，预览失败有明确状态。参考缩略图仅展示LUT，非包含全部调色/转场的最终输出。
- `npm run typecheck`和`npm run build`通过；定向8项测试通过（滤镜发现/路径、素材分类、真实CUBE身份映射/通道顺序/透明度/插值、错误数据、既有复制粘贴）。额外对本机77个CUBE全部执行解析及采样，覆盖16/25/32/33/64网格，全部通过。token.validate错误0、硬编码颜色0；宿主check:ui复用上一批通过记录，宿主源码未因本轮修改。
- extension.plugin.validate通过。**本轮extension.plugin.build的Go测试阶段超过600秒，由工具终止，不计为通过**。本轮没有修改Go代码；当前二进制与上一批成功构建、测试及部署的0.97.11包中二进制逐字节一致，SHA256为`e4b9af1b43bd33e61e4da9448ecac6d871b9e8b64dfe7915b5550da0d2fbce85`。复用该明确身份的二进制，实际修改的前端资源已重新构建，未重启或替换宿主。原失败及复用证据分别保留在gateway.jsonl、cards-binary-reuse.json。
- 0.97.12新包经过生产package/save、extension.test、confirm/activate，候选测试passed（transport与注册门禁，非业务验收）。包SHA256为`3c9729705967de4609c5e6cbc934d217153475aa8861005c3d0dca163bf3da3d`，最终生产激活账本及文件摘要一致。
- 真实UIA验收：刷新生产创作台即出现未选片段引导（cards-default.png）；选择视频→调色→更新90帧参考，实际看到彩色/黑白卡片及已选角标（cards-visible.png）；点黑白卡片出现当前滤镜与未保存，撤销恢复逆光柔亮及已保存（cards-applied.png）；搜索无结果（cards-empty-search.png）；Esc取消选择仍保留属性空态、点属性不收起（cards-docked-empty.png）；物理1540×1200窄窗及恢复原2226×1535后恢复常驻（cards-narrow.png）；最终停留两列效果卡片（cards-final.png）。生产脚本cards-e2e.py全部断言通过。
- timeline-before-cards.json与最终API返回完整timeline相同；没有把验收试用保存到中国舞02项目。原成片、封面、滤镜资产不变。
- 实例保持PID19604、port18181、profile production、宿主路径同下文，未关闭。DOM几何、CSS精确视口及computed样式依然未验证；截图仅作真实画面证据，物理窗口尺寸不冒充DOM测量。0.97.11先前的抽屉行为说明由本节常驻规则替代。

基线：当前未提交工作区及生产创作台0.97.10，保留已有修改 → 本轮风险为片段选择、属性分类、调色/LUT物化及导出帧预览调用方 → 定向类型检查、交互逻辑测试、扩展合法构建/候选门禁及生产UI验收 → 当前对象明确、筛选/应用/撤销可用、原项目不被验收覆盖后收尾。

生产创作预检：extension.authoring.preflight(kind=plugin, workspace_root=本仓库) state=passed，workspace.source=request；environment.preflight ready。UI设计检查确认沿用design-system/himind-media-workbench/MASTER.md与现有语义令牌。MCP传输关闭，使用同一生产18181 Capability Gateway；原始请求结果保留在本会话gateway-evidence.jsonl。

范围：按素材类型组织属性分类；持续显示当前素材、轨道与作用范围；基础校正、LUT风格与关键帧分层；从已校验资产包选择LUT并通过既有物化接口应用；在调色面板直接触发真实导出帧核对。沿用现有保存/撤销与源权限契约，不改变色彩引擎。

设计：桌面WebView2；沿用32px控件与13px正文、12px元信息；标题/正文/尾部对齐到12px内边距，分类可换行；高级参数折叠。单选与多选作用范围分开说明。空库、无匹配、加载与失败有各自反馈，不在普通操作中展示路径、内部ID与长许可证说明。

## 实现结果

- 属性入口在未选择片段时仍可打开，显示“选择要调整的片段”；标题持续显示真实素材标题、轨道、时长及作用范围。
- 视频分类为片段/画面/调色/变速/转场，音频为片段/音量/变速；字幕保留对应编辑入口。切换素材不保留无效分类。锁定时禁用编辑。
- 调色按基础校正、滤镜、随时间变化、预览组织。LUT库从既有资产目录读取；可搜索、按包筛选，通过既有asset.materialize复制固定版本资源后仅替换当前LUT字段。原有基础参数、关键帧与时间信息不被套用滤镜覆盖。
- 自定义路径与关键帧下沉折叠；增加“预览调色效果”，复用真实timeline.frame渲染及过期结果防护，播放头在片段外时先定位到所选片段范围。
- 提升属性正文/字段到12–13px，控件32px，分类可换行，长名称收缩，表单/标题使用同一12px基线；独立样式文件引用既有编辑器令牌，未另建设计系统。

## 门禁与制品身份

1. `ui/npm run typecheck`通过；定向运行lut-library、timeline-color-reuse、timeline-inspector-number三组，共10个测试用例通过。覆盖滤镜发现/固定版本及路径边界、素材分类、调色复制粘贴保护、空数值/越界数值保护。
2. `ui/npm run build`通过；保留既有单包体积警告（主JS约1.64MB），没有为本轮重构打包架构。
3. `HiMind-Agent/frontend/npm run check:ui`通过；输出包含既有重复文案及Node模块类型提示。
4. 生产`extension.plugin.validate`通过；`extension.plugin.build`成功，返回根包Go测试134.101s与两个internal包cached，随后成功编译。请求总耗时约10分钟，期间宿主记过租约失效，最终构建接口明确返回ok=true；未将途中状态当作失败或重跑。
5. 0.97.11包经candidate.save、extension.test通过；该工具运行时检查是transport探针，不冒充业务验收。按同一包SHA确认并在原生产Profile激活，未公开发布/提审。首次包保存在`.himind/packages`导致候选来源被识别为该目录，激活因来源不符被拒；将同一制品复制到仓库根重新保存并核对SHA，修正来源后通过。原拒绝记录保留。
6. 唯一候选SHA256：`703026acba2c01e9cade8d6bd21140a16ff2a745d975ca0c180606c874e8cdef`。制品为仓库根`com.himind.media-workbench-0.97.11.hmpkg`及同内容`.himind/packages/`副本。最终激活账本再次核对版本0.97.11、profile production、workspace本仓库、status active；文件SHA再次一致。
7. `ui-ux.token.validate`没有新增硬编码颜色，错误0；扫描器未解析出令牌，contrast_checks为空，不能据此宣称对比度自动验收。另用声明编辑器令牌离线计算正文/次要文字/辅助文字在surface上的对比度为15.18/9.05/6.35，均超过4.5；这不是computed DOM测量。

## 真实界面验收

证据目录：`C:/Users/mrma6/Documents/HiMindExtensions/.codex-temp/inspector-ux-20261202/`。

| 场景 | 真实操作与实际结果 | 证据 |
|---|---|---|
| 生产入口/新版身份 | 原生产Agent加载候选，Ctrl+R刷新已开创作台；中国舞02→剪辑→选片段→属性→调色，出现新素材标题、分类、滤镜库与预览按钮 | reload.json、color.json、activation.json、final-integrity.json |
| 读取失败与恢复 | 首次读取显示“滤镜库读取失败，请重试”；点击真实“重新读取”后返回77个已有LUT条目（包含原六款与新71款）。未修改权限或网络造假 | color.json/png、后续search-Portrait.json |
| 无匹配筛选 | 输入zzzz-no-filter-match，显示“没有匹配的滤镜”和清除筛选；输入Portrait得到人像条目 | search-zzzz-no-filter-match.json/png、search-Portrait.json/png |
| 应用与保存心智 | 点击slay Portrait，当前滤镜更新，时间线显示“未保存 · 1项”；没有自动保存或替换原交付 | apply.json/png |
| 导出效果核对 | 点击属性内“预览调色效果”，先核对片头0帧；再移到90帧验证人物画面，监视器显示“导出效果 · 第90帧” | preview.json/png |
| 撤销 | 点击真实撤销，当前恢复逆光柔亮、显示已保存；最终API完整比较timeline与验收前相同 | undo.json/png、timeline-before-e2e.json、final-integrity.json |
| 音频分类 | 选音轨，属性仅片段/音量/变速，没有画面或调色 | audio.json/png |
| 未选片段空态 | 刷新后从属性入口打开，显示“选择要调整的片段”及选择引导；按钮不再灰掉 | empty-verified.json/png |
| 窄窗 | 调整原生窗口到1540×1200物理像素，属性抽屉可读、分类与输入正常；随后恢复原2226×1535窗口 | narrow.png、window-before-resize.json、final.png |
| 主题 | 浅色壳体、深色壳体下检查同一深色编辑器，恢复用户原浅色主题 | dark-shell.png、final.png |

实际实例：PID19604，端口18181，profile=production；可执行文件`C:/Users/mrma6/AppData/Local/HiMindAgent/versions/0.3.94/himind-agent.exe`。本任务未重启、替换或关闭宿主；只激活扩展并刷新其界面。生产扩展工作区保持非空，原项目与滤镜库保留。

## 限制与未改范围

- 几何未验证：没有既有DOM调试接口，未为此重启宿主；使用UIA驱动实际控件并保存截图，不把物理窗口尺寸当CSS视口或DOM几何测量。360/768/1024/1440 CSS视口、200%缩放、computed颜色及控制台未完整验证。
- 多选范围说明已实现；本次Ctrl选择验收未得到可核对的多选状态，不能记为真实多选通过。既有原子粘贴与锁定保护由定向测试覆盖。
- 没有通过删除素材包或修改真实权限造空库/拒绝；空库分支未做真实生产验收。真实读取失败及恢复、筛选空结果已验证。
- 未新增LUT强度混合、实时播放调色、完整缩略图网格或自动色彩空间转换；所选滤镜效果以导出帧核对为准。
- 已有大量未提交文件未清理或提交；本轮只修改属性相关TSX、独立样式/筛选逻辑及定向测试、主入口样式导入、版本说明和文档；编译二进制/UI产物随候选构建更新。未重建宿主，未运行无关Rust全量。
