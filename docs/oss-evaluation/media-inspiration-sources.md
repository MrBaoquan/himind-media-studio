# 内容灵感来源与依赖评估

状态：实施中，2026-11-23；原始探测证据位于工作区 `.himind/long-tasks/20261123-media-inspiration/evidence/source-probes/`。

## 真实来源结果

- 抖音网页热词：不含凭据的公开请求返回 HTTP 200、0字节，不能视为可用榜单。DailyHotApi 当前源码还包含临时 Cookie 获取逻辑，本次没有获取或读取 Cookie；该适配预设默认关闭。
- newsnow 公共服务：本地公开请求返回403；与 DailyHotApi 的抖音数据也并非独立上游。
- 人民网时政 RSS：XML可解析，但最新样例发布时间为2025-06-05，不能充当2026-11-23的新热点；发布时间必须保留并标记过期。
- 安徽省政府网页：公开请求200，127881字节；包含公开新闻及公告链接，可进入通用网页链接连接器的提取验证。列表未明确给出的发布时间保持未知，不能以采集时间代替。
- 抖音音乐：开源API文档提供音乐详情/使用作品能力描述，但没有验证到可用音乐榜授权和真实运行服务，不能宣称已支持自动热门BGM。

音乐发现、趋势证明、10秒片段定位、可制作音频是四个不同事实；人工收藏不标记为平台热门。

## 实现依赖

| 依赖 | 决策 | 许可及理由 |
|---|---|---|
| modernc.org/sqlite v1.54.0 | SQLite存储驱动 | BSD-3-Clause；纯Go，无另起数据库服务；锁定版本并保留go.sum |
| golang.org/x/net v0.63.0 | HTML解析、字符集识别 | BSD-3-Clause；使用标准DOM解析，支持RSS字符集转换 |
| DailyHotApi | 只参考来源语义 | MIT；不部署整套服务，不复制Cookie获取机制 |
| Douyin_TikTok_Download_API | 作为可选连接器的接口参考 | Apache-2.0；首版不引入服务栈，文档存在不代表本机可用 |
| MediaCrawler | 不纳入核心 | 当前非商业学习许可，不适合作为本产品默认依赖 |

本机 Go 1.26.4。默认 proxy.golang.org 连接失败，依赖解析在单次命令中使用 goproxy.cn；不修改全局Go配置、不关闭校验和验证。

## 适配边界

RSS、网页链接、JSON字段映射和人工导入均为通用连接器。账号定位与关键词在独立预设和订阅里；连接器不识别安徽或软件等业务题材。

## 2026-11-24 接续验证

- GitHub官方Changelog RSS（https://github.blog/changelog/feed/）采集到2026-11-23/11-20条目；第二领域配置software-explainer复用同一Workflow完成三步运行。证据：r17-software-rss-probe、r19-second-domain-result。
- 抖音开放平台两个官方入口可访问；尚未确认当前账号可授权使用的热榜、热门视频或音乐榜API。不把“未确认”写成“官方不存在”。
- 生产媒体库确有航拍成片和已收藏抖音音轨；ffprobe实测12.01秒与19.56秒。音乐来源、趋势证据和公开发布许可分别记录，库名含“热门”不构成榜单证据。
- 每日生成09:00、每期2条已有真实自然调度成功；工作流采集时间不替代新闻发布时间。

## 官方榜单接口与接入限制复核（2026-11-24）

已找到明确的官方文档，补充此前“尚未确认”的结论：

| 项目 | 官方依据 | 工程结论 |
| --- | --- | --- |
| 音乐飙升榜 | `GET /data/extern/billboard/music/soar/`，Scope `data.external.billboard_music`；需申请权限、使用 `client_token`，无需用户OAuth；文档说明每日10:00前更新 | 接口文档存在，不等于本应用已获准调用。当前未读取凭据、未发起鉴权调用 |
| 热歌榜与飙升榜接入 | 官方公告2024-11-08发布：移动/网站应用自2024-11-05起不再接受新增申请，自2024-11-29逐步回收权限 | 不将旧接口或旧SDK包装为默认可用来源；小程序等应用类型资格仍需实际核验 |
| 热门视频榜 | 官方能力中心列有娱乐、社会、美食等热门视频榜能力和独立Scope | 需要确认对应应用能力及权限，不把文档页面当作本账号授权证明 |

官方原文：
- 音乐飙升榜：https://open.douyin.com/platform/resource/docs/openapi/data-open-service/tops-data/music-list-data/ascending-songs-list/
- 音乐榜权限调整公告：https://developer.open-douyin.com/forum/bulletin/post/672d828be9f6234d658c8dd2
- 热门视频榜能力：https://developer.open-douyin.com/capacity-center-page/capacity-detail/7180577040481910795

原始HTTP响应、采集时间和SHA256：`evidence/source-probes/r28-verified-official-api-documents.json`及同前缀HTML。此前试探的文档slug虽然返回HTTP200，但不能证明命中目标文档，已明确排除。

落地约束：官方来源应由独立认证适配器接入，令牌留在宿主凭据管理，不进入Source配置、日报、IdeaSeed或模型上下文。本轮尚未实现或启用该鉴权适配器。当前09:00计划已验证的是现有公开线索生成；未来启用官方音乐榜时，需按实际榜单更新时间选择生成时间，不能在09:00把前一日榜单冒称为当天新榜。音乐榜单发现、曲目作品页面、可制作音频及授权范围分别保存证据。
