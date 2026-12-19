# 精剪包只读完整性校验

0.96.457，R765–R767。应用层新增 `media.workbench.nle.handoff.validate`，准备包同时返回清单 SHA-256。发送、渲染、QA、回导前核对保存时间线的版本与内容、清单身份及指纹、交换文件和源媒体摘要。面板提供离线可用的“校验精剪包”；失败后阻挡外部动作，恢复文件后可重新校验，或重新准备包。校验不重建包，也不修改受检文件。

476 UI 测试、typecheck、Vite、宿主 check:ui、完整 Go 测试 111.851 秒、Gateway 包校验与候选统一门禁通过。独立复核 144 项资源在源码、启用目录、宿主包与 Gateway 包之间内容一致。通用 transport probe 返回不支持的合约错误并被框架判为通信通过，不作为业务通过证据。宿主未改，没有重复 Rust 构建。

真实 production 窗口 22090110（自媒体创作台）通过 13 项检查，用时 99.422 秒：入口、空态、准备忙碌互斥、输出规格、离线提示、重检测保包、未保存阻挡及撤销恢复；正常校验、实际改动 FCPXML、保存时间线版本和清单后三种明确错误，分别恢复再校验通过。校验期间各文件字节及 mtime 保持不变；测试修改按字节守卫恢复，R749r2 时间线最终 SHA 为 `4ac33c2578987bb04691e89a7b398ba98dc66d1abe23297266b04fd94f7fbfdd`，与基线一致。

生产 PID 37440 / 18181 / production，Agent 0.3.93 release/0173691，路径 `C:/Users/mrma6/AppData/Local/HiMindAgent/versions/0.3.93/himind-agent.exe`，持续运行。宿主候选包 SHA 为 `ad1f995706e6b4b168bde390bd3ac7a0efb809bc39e92198cce37daf35c5f531`；Gateway 包 SHA 为 `c0a7385acec1fd8902b02c9399172bae2d901043c5c816e1a3fd904f8e554a8b`，包内容资源一致，封装字节不同。

证据在原长任务 `evidence/r765-handoff-readonly-validation/summary.json`、`e2e-result.json`、三组修改/恢复截图及 UIA 树、`resource-hashes.json`；回滚点为该目录 `before/`，只用于本批逐文件恢复，未整体回滚未提交改动。

Resolve 脚本 API 不可用，在线发送、渲染、QA、回导的真实结果和互斥尚未验收；不再次自动启动。预检完成后其他应用改变文件仍存在时间窗口。DOM 几何未验证，仅保留原生 UIA 矩形和实际截图。ASR 真实闭环仍待本机模型安装授权或可用 Provider。A17/A18 保持开放，窄屏、读屏和 200% 专项保持排除；没有 commit/push/publish，也没有改变宿主或复制媒体模型。
