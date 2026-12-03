# Lyric Karaoke

| Time | Shot | What the viewer must read |
| --- | --- | --- |
| 开场 | 舞台灯光建立 | 固定模板标题与聚光灯 |
| 歌词段落 | 当前句高亮、逐字填充 | 按字幕时间轴逐句推进 |
| 收束 | 最后一句与波形渐隐 | 以输入时长结束 |

读取 `input/data.json` 的 `duration` 与 `subtitles`。该数据由 CreativePackage 的 `production.duration_seconds` 和 `production.data.lyric_cues` 投影生成。缺少或不符合契约时渲染失败，不使用示例歌词。
