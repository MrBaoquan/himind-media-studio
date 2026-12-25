# HiMind Media Workbench Design System

状态：accepted（2026-11-06）
适用：自媒体创作台桌面 UI（Windows WebView2）
边界：应用层 UI 规范，不属于 HiMind Agent Core/Capability/扩展

## 1. 产品原则

- 专业创作工作台，不是分析仪表盘，也不是营销页面。
- 信息密度可以高，但层级必须可读。
- 每一屏只允许一个主要 CTA。
- 对象、阶段、动作、状态使用不同词汇，不用同一个词描述两种东西。
- 设计令牌先于组件补丁：先确认表面、文字、边框、状态和尺寸，再写页面样式。

## 2. 语义层

基础品牌色继续由 `--ink-*`、`--fg-*`、`--accent*`、`--ok/warn/err*` 承载；新 UI 必须优先引用以下语义 token，不直接写颜色字面量。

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

## 3. 尺寸与间距

### Spacing

4 / 8 / 12 / 16 / 24 / 32 / 48 / 64。

页面主内边距默认 24px；紧凑工具区 12–16px；表单行间 12px。

### Controls

- 小控件：26px（仅限密集工具条，不使用关键任务）
- 中控件：32px（默认按钮、Tabs、图标按钮）
- 大控件：36px（主 CTA、主要表单操作）
- 关键命中区至少 32×32 CSS px。其他目标按[扩展 UI 实施规范](../../extension-ui-spec.md)第 09 节核对基准及例外。

### Radius

- 控件 8px
- 面板 12px
- 胶囊 999px

## 4. Typography

- 正文：13–14px，行高 1.5–1.6
- 辅助元数据：11–12px
- 阶段标题：16px
- 页面标题：20–24px
- 9–10px 仅用于时间码、快捷键等非关键数据，不承载主要状态

字体沿用项目本地回退：
`Inter, "Microsoft YaHei UI", "Microsoft YaHei", "PingFang SC", system-ui, sans-serif`

## 5. 核心组件

### Shell

- 统一使用 `surface-app` / `surface-chrome` / `surface-panel`。
- 明暗主题属于同一套层级，不出现浅色壳体内嵌入无关联深色产品面的情况。
- 顶栏、侧栏、画布必须有明确表面层级。

### Topbar

- 面包屑、阶段/对象、全局动作、保存状态。
- 保存状态 clean 时是文本，不占用主按钮。
- 主 CTA 不放在顶栏右侧与保存并排竞争。

### Rail

- 只承担对象导航、阶段导航或检查器之一。
- 窄屏是带 scrim、Esc、焦点返回的抽屉。
- 不允许无遮罩覆盖主内容。

### Phase Navigation

- 4 阶段：定义、叙事、视觉、交付。
- 阶段内二级 Tabs 最多 5 项。
- 阶段卡片在 1100px 为 4 列，900px 为 2×2。
- 状态使用文字 + 颜色，不用颜色单独表达。

### Tabs

- 使用 ARIA Tabs pattern。
- 选中项进入 Tab 顺序，其他项 roving tabindex。
- 左右方向键、Home/End 可用。

### Buttons

- `btn-primary` 只用于唯一主 CTA。
- 保存、取消、刷新等为次级或 ghost。
- 图标按钮必须有可读名称和可见 tooltip。

### Fields

- 背景使用 `surface-sunken`，边框 `border-control`。
- focus-visible 使用 2px outline，偏移 2px。
- 错误提示说明问题和修正方式，不使用模糊“失败”。

### Panels

- 背景 `surface-panel`，边框 `border-subtle`，圆角 12px。
- 标题、正文、全宽块、尾部操作共享正文内容基线。

## 6. 状态与反馈

- 成功：`status-success` + 文本/图标
- 警告：`status-warning` + 文本/图标
- 阻断：`status-error` + 文本/修复动作
- busy：明确显示“处理中”，禁用重复提交
- 不把颜色作为唯一信息通道
- 不使用无意义的微标签堆叠

## 7. 响应式与无障碍

验证宽度：900、1100、1440；补充 320px 重排与 200% 缩放。
要求：

- 无核心横向溢出
- 主内容始终有单一纵向滚动路径
- 抽屉有 scrim、Esc、焦点返回
- 键盘可完成核心路径
- 文本对比度：正文 ≥4.5:1，大号 ≥3:1
- 非文本对比度：控件/边界 ≥3:1
- 支持 prefers-reduced-motion

## 8. 使用规则

1. 新增/修改核心组件不得引入裸十六进制或 rgba 颜色。
2. 颜色先选语义角色，再引用变量。
3. 字号、间距、控件高度使用令牌或已声明的受控 scale。
4. 同类控件在不同页面保持同一高度、圆角、边框和 focus 行为。
5. 不把业务领域类型放进 Agent Core；本设计系统只属于应用层。

## 9. 验收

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
