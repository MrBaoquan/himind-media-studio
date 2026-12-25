# HiMind Media Workbench Design System

状态：accepted（2026-11-06）
适用：自媒体创作台桌面 UI（Windows WebView2）
边界：应用层 UI 规范，不属于 HiMind Agent Core/Capability/扩展

实施时配合[扩展 UI 实施规范](../extension-ui-spec.md)、[创作台实施细则与项目库用例](pages/workbench-implementation.md)和[验收单](../ui-review-checklist.md)。本页保留创作台的领域设计与剪辑例外。

## 产品原则

- 专业创作工作台，不是分析仪表盘，也不是营销页面。
- 信息密度可以高，但层级必须可读。
- 每一屏只允许一个主要 CTA。
- 对象、阶段、动作、状态使用不同词汇。
- 设计令牌先于组件补丁。

## 语义层

基础品牌色由 `--ink-*`、`--fg-*`、`--accent*`、`--ok/warn/err*` 承载；新 UI 必须优先引用以下语义 token，不直接写颜色字面量。

### Surface

- `--surface-app`：应用主背景
- `--surface-chrome`：顶栏、侧栏
- `--surface-raised`：按钮、工具、普通卡片
- `--surface-sunken`：输入框、内嵌区域
- `--surface-panel`：内容面板
- `--surface-canvas`：创作画布工作区

### Text

- `--text-primary`：主标题、正文
- `--text-secondary`：次级说明
- `--text-tertiary`：辅助元数据、时间码
- `--text-inverse`：强调色背景上的文字

### Border / Action / Status

- `--border-subtle`：普通分隔
- `--border-strong`：强调分隔
- `--border-control`：可操作控件
- `--action-primary` / `--action-primary-hover` / `--action-on-primary`
- `--status-success` / `--status-warning` / `--status-error`
- `--status-success-soft` / `--status-warning-soft` / `--status-error-soft`

## 尺寸与间距

Spacing：4 / 8 / 12 / 16 / 24 / 32 / 48 / 64。页面主内边距默认 24px；紧凑工具区 12–16px；表单行间 12px。

Controls：

- 小控件：26px，仅限密集工具条
- 中控件：32px，默认按钮、Tabs、图标按钮
- 大控件：36px，主 CTA 和主要表单操作
- 关键命中区至少 32×32 CSS px。其他指针目标参照 WCAG 2.2 第 2.5.8 条的 24×24 CSS px 基准及适用例外。

Radius：控件 8px，面板 12px，胶囊 999px。

## Typography

- 正文：13–14px，行高 1.5–1.6
- 辅助元数据：11–12px
- 阶段标题：16px
- 页面标题：20–24px
- 9–10px 仅用于时间码、快捷键等非关键数据

字体沿用本地回退：
`Inter, "Microsoft YaHei UI", "Microsoft YaHei", "PingFang SC", system-ui, sans-serif`

## 核心组件

### Shell

统一使用 `surface-app` / `surface-chrome` / `surface-panel`；明暗主题属于同一套层级，不出现浅色壳体内嵌入无关联深色产品面的情况。

### Topbar

面包屑、阶段/对象、全局动作、保存状态。保存状态 clean 时是文本，不占用主按钮；主 CTA 不放在顶栏右侧与保存并排竞争。

2026-11-13 导航修订：项目工作区采用两行各48px。第一行命名工作区切换、项目与素材入口、当前项目及全局操作；第二行只承载创作流程和当前项目检查。面板开关使用面板图标并直接显示用途，不能借用返回箭头。创作稿关闭入口写“返回项目”，避免误导为打开列表。此条替代R34将项目操作和六阶段挤在同一行的布局。

2026-11-14 版本入口修订：项目已应用的稿件版本以非交互状态呈现；打开当前创作稿使用独立按钮，能确认当前版本时在按钮标明。不能将历史应用版本写在会打开较新稿件的按钮上，也不能用“打开原稿”暗示可查看历史快照。

### 剪辑工作区补充（2026-11-12）

- 剪辑阶段采用连续的深色编辑表面，明暗外壳共用 `--editor-*` 语义令牌；面板和模态不借用浅色外壳文字色。
- 项目栏保留项目名、保存状态与唯一强调色“导出”入口（进入导出设置）；自动剪辑为次级任务入口。此条是剪辑工作区对 Topbar 的明确例外。
- 仅保留一条时间轴高频工具栏；片段命令随选择进入属性，字幕/代理等媒体操作归素材管理。AI 修改固定在时间轴上方。
- 自动剪辑在独立模态选择素材与时长，先生成预览，再明确应用到唯一 Timeline；预览不得显示“已应用”。
- 模态居中并适应视口，正文与标题水平内边距一致（默认 16px，窄窗 12px）；关闭后回到触发器。
- 监视器画面按容器可用宽高等比显示，不使用按窗口宽度固定 78px/96px 的旧限高。

### Rail

只承担对象导航、阶段导航或检查器之一。窄屏是带 scrim、Esc、焦点返回的抽屉；不允许无遮罩覆盖主内容。

### Phase Navigation

4 阶段：定义、叙事、视觉、交付；阶段内二级 Tabs 最多 5 项。1100px 为 4 列，900px 为 2×2。状态使用文字 + 颜色。

### Tabs

使用 ARIA Tabs pattern。选中项进入 Tab 顺序，其他项 roving tabindex；左右方向键、Home/End 可用。

### Buttons

`btn-primary` 只用于唯一主 CTA。保存、取消、刷新等为次级或 ghost。图标按钮必须有可读名称和可见 tooltip。

### Fields

背景使用 `surface-sunken`，边框 `border-control`。focus-visible 使用 2px outline、offset 2px。错误提示说明问题和修正方式。

### Panels

背景 `surface-panel`，边框 `border-subtle`，圆角 12px。标题、正文、全宽块、尾部操作共享正文内容基线。

## 状态与反馈

- 成功：`status-success` + 文本/图标
- 警告：`status-warning` + 文本/图标
- 阻断：`status-error` + 文本/修复动作
- busy：明确显示“处理中”，禁用重复提交
- 颜色不得作为唯一信息通道
- 不使用无意义的微标签堆叠

## 响应式与无障碍

验证宽度：900、1100、1440；补充 320px 重排与 200% 缩放。要求：

- 无核心横向溢出
- 主内容始终有单一纵向滚动路径
- 抽屉有 scrim、Esc、焦点返回
- 键盘可完成核心路径
- 正文对比度 ≥4.5:1，大号文本 ≥3:1
- 非文本对比度 ≥3:1
- 支持 prefers-reduced-motion

## 使用规则

1. 新增/修改核心组件不得引入裸十六进制或 rgba 颜色。
2. 颜色先选语义角色，再引用变量。
3. 字号、间距、控件高度使用令牌或受控 scale。
4. 同类控件在不同页面保持同一高度、圆角、边框和 focus 行为。
5. 不把业务领域类型放进 Agent Core；本设计系统只属于应用层。

## 验收

- token 校验无 error
- 核心组件无新增裸色值
- 明/暗主题截图
- 900/1100/1440 无横向溢出
- 关键 CTA 唯一
- 真实生产 Agent 界面完成 e2e

### 前期内容优先补充（2026-11-12 / R105）
- 创作稿名、版本和保存状态由顶栏承担，内容区保留读屏标题与检查入口，不重复项目大标题和阶段路径。
- 阶段导航采用40px紧凑控件，阶段名13px、状态12px；说明移入原生提示与无障碍描述。四列/900两列规则沿用。
- 分镜列表优先出现，生成前检查与角色/连续性总览位于列表之后；面板标题保留制作检查入口和必须修改数，键盘进入检查后可返回触发器。
