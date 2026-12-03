# 素材搜集与来源许可

检索、下载、入库与取消复用统一媒体库。先使用 media-library.repository.list 确认目标，再使用 media-library.search 或 media-library.discovery.search 寻找素材；在线作品使用 media-library.remote.resolve 和 media-library.acquisition.start。只采集用户选定作品，max_items=1、playlist=false、overwrite=false，记录 idempotency_key；用 acquisition.status/retry/cancel 管理同一任务。

素材进入项目时以固定资产版本通过 media-library.asset.materialize 消费，提交项目使用后调用 media-library.asset.usage.record。来源许可未知不代表可商用或公开输出。

项目特有的许可与用途使用 himind.source-manifest.v1：保留 source 的作者、原始/页面 URL，rights 的 license、署名、核验状态及 permissions 四个使用范围，integrity 的真实摘要/大小/MIME，usage 的 project_id、shot_ids、purpose、transformations，以及 reference/style-profile 等字段。使用 media.workbench.source.register 验证并登记；同 asset_id 内容不同必须建立新版本，禁止覆盖。

需要将项目素材采纳到媒体库时调用 media.workbench.source.adopt，传 source_manifest_ref 和明确的 library_id。它校验当前文件并把完整清单作为 manifest 交给媒体库，保留所有许可、用途、引用和幂等身份。不得把 blocked/unknown 权限改成允许，不移动或删除原件。
