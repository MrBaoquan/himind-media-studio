# 素材检索配方

## 查询扩展模板

```text
<主体> <动作> <场景> <镜头> <情绪> <技术>
```

示例：

```text
rainy city night aerial no people 4k
night city b-roll cinematic rain
earth at night time lapse nasa
product dashboard close up screen recording
laboratory scientist close up slow motion
```

## Provider 选择

| 需求 | 首选 | 备选 | 注意事项 |
| --- | --- | --- | --- |
| 科学影像 | NASA / NOAA | Wikimedia | 区分真实观测与艺术图 |
| 城市空镜 | Wikimedia / Pexels | Pixabay | 检查人像、商标和音乐 |
| 历史资料 | Internet Archive | Wikimedia | 检查上传者是否有权再分发 |
| 产品界面 | 本地/官网 | 用户提供的控制台 | 隐藏 Token 和个人信息 |
| 音效/BGM | 原创生成 | Pixabay / 已授权素材 | 不得截取参考视频原声 |
| 角色/场景参考 | 用户授权参考包 | AI 生成 | 记录肖像与商用授权 |

## 失败回退

```text
本地素材
→ 用户 URL
→ Wikimedia / NASA
→ Internet Archive
→ 已配置 Stock API
→ 程序化包装
→ AI 生成 + 明确标注
```

## 复用规则

- 同一查询连续成功两次后，可沉淀为检索预设；
- 每次复用都重新校验许可和文件哈希；
- 来源 URL 或许可变更时，旧 SourceManifest 不得静默修改；
- 新许可信息产生新 revision。
