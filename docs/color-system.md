# ThesisLoom 配色规范（Color System v1）

> **适用范围**：`desktop_ui/` 下的全部界面组件（Tauri / React）。  
> **唯一真相**：[`desktop_ui/src/tokens.css`](../desktop_ui/src/tokens.css)  
> **自动守卫**：`cd desktop_ui && npm run check:colors`（`npm run build` 前自动执行）  
> **更新日期**：2026-12-20

![暗色主题：对话主视图](images/ui-color-dark.png)

<sub>暗色主题（默认）· 1600×1000 · 已输入草稿时发送按钮为 32px 墨蓝实心圆</sub>

![亮色主题：对话主视图](images/ui-color-light.png)

<sub>亮色主题 · 同一套语义 token，仅 token 值不同</sub>

## 0. 先读这一页

**一句话原则：灰阶承载信息，强调色只标记两件事——「Agent 正在工作」和「这是你的动作」。其余一律不用色。**

本仓库已选定 **方案 A：靛蓝（暗 `#818CF8` / 亮 `#4F46E5`）**，与品牌图标的靛蓝渐变保持一致，不再更换。全站只允许存在 **1 个 accent**，以及 **1 个安全例外红 `#F87171`**（只用于失败 / 破坏性确认 / 失败步骤）。

新组件 / 新页面的最短路径：

1. 先读本文第 3、4、5 节，确认你的元素是否真的需要强调色。
2. 只从 `tokens.css` 取 `--bg-*`、`--border-*`、`--text-*`、`--overlay-*`、`--accent*`、`--danger*`。
3. 不写任何 hex / rgb / hsl / `color-mix()`；不在组件里定义 `--tsl-run / --tsl-ok / --tsl-warn / --tsl-err`。
4. 状态必须同时有**文字或形状**（✓ / ● / ○ / ✕ / 文案），颜色只是冗余信号。
5. 跑 `npm run check:colors` 和 `npm run build`；界面改动再按第 8 节做截图验收。

### 文件结构

| 文件 | 职责 |
| :--- | :--- |
| `desktop_ui/src/tokens.css` | 应用源码中**唯一**允许写原始色值的文件；暗 / 亮两套 token、字体 token、阴影 token |
| `desktop_ui/src/base.css` | reset、字体、链接、焦点环、选区、启动兜底 |
| `desktop_ui/src/studio/studio.css` | 应用骨架、通用原子（按钮 / chip / dot / bar / 输入框）、模态、焦点环 |
| `desktop_ui/src/studio/chat.css` | 左栏、对话流、工具卡、Composer、发送按钮 |
| `desktop_ui/src/studio/console.css` | 右栏：计划 / 智能体 / 上下文 / 记忆 / 轨迹 / 任务板 |
| `desktop_ui/src/studio/v4.css` | 大页面、文档树画布、附件库、设置、论文预览、批注 |
| `desktop_ui/scripts/check-color-tokens.mjs` | token 一致性、magic hex、旧状态色、对比度守卫 |

> 旧版 `desktop_ui/src/styles.css`（暖色主题）与 `theme-monochrome.css` 已删除，不要重新引入。  
> 主题属性仍沿用后端兼容值：`<html data-theme="mono-dark">` / `mono-light`；**默认暗色**。亮色主题在 `[data-theme="mono-light"]` 下覆盖 token。

---

## 1. 三条铁律

1. **一个强调色。** 全站只允许 1 个 accent（`#818CF8` / `#4F46E5`），禁止第二品牌色、装饰色。
2. **强调色占比 ≤5% 像素，一屏内实心强调色块 ≤2 个。** 实心强调色块目前只有发送按钮；进度条和运行点都是细线 / 小点。
3. **层级靠明度差 + 字重 + 留白 + 1px 发丝线，不靠颜色数量。**

叠加规则（不新增色值）：

| 交互 | 暗色 | 亮色 | Token |
| :--- | :--- | :--- | :--- |
| hover | `rgba(255,255,255,.06)` | `rgba(0,0,0,.04)` | `--overlay-hover` |
| 按下 | `rgba(255,255,255,.10)` | `rgba(0,0,0,.08)` | `--overlay-pressed` |
| 选中 | `rgba(255,255,255,.08)` | `rgba(0,0,0,.06)` | `--overlay-selected` |
| 遮罩 | `rgba(0,0,0,.55)` | `rgba(0,0,0,.55)` | `--overlay-scrim` |

**实现方式**：有底色的元素用 `background-image: linear-gradient(var(--overlay-hover), var(--overlay-hover))` 叠加；透明底元素可直接叠 `background-image`。不要用 `color-mix()` 或手写 rgba 去“调浅一点”。

---

## 2. Token 表

### 2.1 暗色主题（主用）

| Token | Hex / 值 | 用途 | 对比度（对 canvas `#121316`） |
| :--- | :--- | :--- | :--- |
| `--bg-base` | `#0A0A0B` | 最外层 / 侧栏 / 右栏 / 状态栏 | — |
| `--bg-canvas` | `#121316` | 对话区 / 主内容底 / 顶栏 | — |
| `--bg-surface` | `#17181B` | 卡片、输入框、工具卡、按钮 | — |
| `--bg-elevated` | `#1C1D21` | 弹层、抽屉、菜单、toast | — |
| `--border` | `rgba(255,255,255,.08)` | 1px 发丝线 | — |
| `--border-strong` | `rgba(255,255,255,.14)` | 输入框、hover 边框 | — |
| `--text-1` | `#F2F2F3` | 正文、标题 | **16.6:1** |
| `--text-2` | `#A9ACB2` | 次级、时间戳、说明 | **8.2:1** |
| `--text-3` | `#80838A` | 占位符、禁用、辅助（仅 ≥12px 非关键信息） | **4.9:1** |
| `--ink-inverse` | `#0B0B0C` | 中性反白底上的文字 | — |
| `--accent` | `#818CF8` | 仅第 3 节 6 类位置：运行点 / 进度填充 / 选中下划线 / 焦点环 / 可点文本 | **6.2:1** |
| `--accent-fill` | `#818CF8` | 发送按钮实心底 | — |
| `--on-accent` | `#0B0B0C` | 强调底上的文字 | **6.6:1** |
| `--danger` | `#F87171` | 错误 / 破坏性 / 失败步骤（安全例外） | **6.7:1** |
| `--on-danger` | `#0B0B0C` | 红色实心底上的文字 | **7.1:1** |

### 2.2 亮色主题

| Token | Hex / 值 | 用途 | 对比度（对 canvas `#F7F7F8`） |
| :--- | :--- | :--- | :--- |
| `--bg-base` | `#FFFFFF` | 主底 / 侧栏 / 右栏 | — |
| `--bg-canvas` | `#F7F7F8` | 对话区 / 主内容底 | — |
| `--bg-surface` | `#FFFFFF` | 卡片、输入框、工具卡 | — |
| `--bg-elevated` | `#FFFFFF` | 弹层（配 `--shadow-md`） | — |
| `--border` | `rgba(0,0,0,.08)` | 发丝线 | — |
| `--border-strong` | `rgba(0,0,0,.14)` | 输入框、hover 边框 | — |
| `--text-1` | `#141518` | 正文、标题 | **17.1:1** |
| `--text-2` | `#4A4D53` | 次级、时间戳、说明 | **7.9:1** |
| `--text-3` | `#6A6D73` | 占位符、禁用、辅助（仅 ≥12px 非关键信息） | **4.9:1** |
| `--ink-inverse` | `#FFFFFF` | 中性反白底上的文字 | — |
| `--accent` | `#4F46E5` | 仅第 3 节 6 类位置：运行点 / 进度填充 / 选中下划线 / 焦点环 / 可点文本 | **5.9:1** |
| `--accent-fill` | `#4F46E5` | 发送按钮实心底 | — |
| `--on-accent` | `#FFFFFF` | 强调底上的文字 | **6.3:1** |
| `--danger` | `#F87171` | 错误边条 / 图标 / 反白底（安全例外） | 浅底上不直接做正文色 |
| `--on-danger` | `#0B0B0C` | 红色实心底上的文字 | **7.1:1** |

### 2.3 派生语义 token（不产生新色值）

| Token | 暗色 | 亮色 | 说明 |
| :--- | :--- | :--- | :--- |
| `--danger-ink` | `var(--danger)` | `var(--text-1)` | 错误文案 / 破坏性按钮文字。亮色下 `#F87171` 对白底仅 2.8:1，所以文字改用 `--text-1`，红色由边条 / 图标 / 红底承担 |
| `--shadow-sm` | 低透明度黑 | 低透明度黑 | 仅用于卡片 / 弹出层层级，不承载语义 |
| `--shadow-md` | 深阴影 | 浅阴影 | 弹层 / 模态 / 抽屉 |
| `--font-sans` / `--font-serif` / `--font-mono` | 不变 | 不变 | 字体 token，与配色无关 |

> `--text-3` 在 `--bg-elevated` 上仅 4.4:1（暗色）。因此**弹层 / 菜单里的辅助文案统一用 `--text-2`**；`--text-3` 只用于占位符、禁用态、图标或 12px+ 的非关键信息。  
> 正文与界面正文层级 ≥12px；当前 `--tsl-fs-xs` 在 `v4.css` 中已提升到 12px。仍保留少量 9–11.5px 的纯图标 / 极次要标签，不得承载关键信息。

---

## 3. 强调色的合法位置（照表执行）

**只允许这 6 类位置使用 accent：**

| 位置 | 形态 | 当前实现 / 选择器 | 为什么 |
| :--- | :--- | :--- | :--- |
| 发送按钮 | **32px 实心圆** | `.tsl-send-btn`（`--accent-fill` + `--on-accent`）；禁用态降透明度但保留圆形 | 唯一主动作，视线终点 |
| 进度条填充 | **4px 条** | `.tsl-bar > i.run`、`.tsl-outline-bar > span`、`.tsl-agent-card-running .tsl-agent-bar > i`、启动兜底进度条 | “在推进”的信号 |
| 运行中指示点 / 指示器 | **6–8px 脉动圆**（或同语义 spinner） | `.tsl-dot.run`（7px）、`.tsl-spinner`、`.tsl-plan-step-running .tsl-plan-node` | Agent 活着 |
| 选中 Tab 下划线 | **2px 线** | `.tsl-viewtab.active`、`.tsl-console-tab.active`、`.tsl-outline-tab.active`、`.tsl-seg-mini > button.active` 的 `inset 0 -2px 0` | 位置感 |
| 焦点环 | **2px accent + 2px offset** | 全局 `:focus-visible`；Composer `.tsl-composer-box:focus-within` | 键盘可达 |
| 可点文本 / 链接 | **仅文字**（可加下划线） | 全局 `a`、`.tsl-pp-cite`、正文外链 | 告诉用户“能点” |

### 禁止（见到即改）

- ❌ 卡片 / 面板 / 大面积背景用强调色
- ❌ 图标、边框、分隔线、标签体系用强调色（运行中指示点 / 焦点环 / 选中 Tab 下划线除外）
- ❌ 表格斑马纹、图表多色、彩虹色标签
- ❌ 用强调色做渐变、发光、彩色阴影
- ❌ 同屏出现第二个彩色元素（红色例外除外）
- ❌ 用饱和绿 / 橙 / 黄 / 紫表达成功 / 警告 / 提示
- ❌ `color-mix()` 调色、在组件里写 magic hex、在 `tokens.css` 之外写 `rgba()`

---

## 4. 状态怎么用灰阶表达（方案 A）

采用 **1 强调色 + 1 安全例外色**，因为这是学术写作 / 审稿 / 回滚场景，出错必须醒目。

| 状态 | 表达方式 | 禁止 |
| :--- | :--- | :--- |
| 运行中 | accent 脉动点（7px）+ accent 进度填充 + 文案「运行中」 | 不要用 accent 涂整张卡 / 整行背景 |
| 成功 / 已完成 | `--text-1` 的 ✓ 图标 + 文案「已完成 / 已核验」 | 禁止绿色 |
| 等待 / 待审 / 阻塞 | `--text-2` 的 ● 实心点 + 文案「待审 / 待执行 / 阻塞」 | 禁止琥珀色 / 黄色 |
| 禁用 / 未开始 | `--text-3` 的 ○ 空心 / 低透明度 + 文案 | 不要用 accent 假装可点 |
| 失败 / 破坏性 | 唯一例外红 `--danger #F87171`：错误边框 / 左边 2px 竖条 / 图标；文字用 `--danger-ink`；红底用 `--on-danger` | 不用于警告、重试、普通待办；全屏 ≤0.5% 像素 |

### 状态冗余要求

- **失败**：红色 + ✕ / 文案「失败」/ 左边条，三者至少两项。
- **运行中**：accent 点 / 进度 + 文案「运行中」；不能只靠蓝点。
- **待审**：`--text-2` 圆点 + 文案「待审 / 待确认」；不能用黄色。
- **完成**：✓ + 文案「已完成 / 已核验」；颜色只用 `--text-1` / `--text-2`。
- **Diff**：原文 `--bg-surface` + 2px `--text-2` 左边条；修改为叠加 `--overlay-hover` + 2px `--text-1` 左边条；不靠红绿。
- **图表**：1 个 accent + 3 级灰（`--text-2` / `--text-3` / `--border`）；类别用形状 + 标签，不用色相区分。

---

## 5. 逐元素映射（当前实现）

| 元素 | 用色 / 规则 | 选择器 |
| :--- | :--- | :--- |
| 应用最外层 | `--bg-base` | `.tsl-app` |
| 侧栏 / 右栏 / 状态栏 | `--bg-base` + 1px `--border` 分隔 | `.tsl-side` / `.tsl-console` / `.tsl-statusbar` |
| 侧栏选中行 | `--overlay-selected` 叠加 + 左侧 2px `--text-1` 竖条（**不用 accent**） | `.tsl-proj.active` |
| 顶栏 | `--bg-canvas` + 底边 `--border` | `.tsl-topbar` |
| 主内容 / 对话区 | `--bg-canvas` | `.tsl-main` / `.tsl-chat` |
| 顶栏 Tab | 选中 `--text-1` + 2px accent 下划线；未选 `--text-2` | `.tsl-viewtab.active` |
| 右栏 Tab | 选中 `--text-1` + 2px accent 下划线；未选 `--text-2` | `.tsl-console-tab.active` |
| 用户消息气泡 | `--overlay-pressed` 底 + `--text-1`，圆角 16px | `.tsl-chat-bubble` |
| Agent 消息 | 无底色，直接 `--bg-canvas`，`--text-1` | `.tsl-chat-text` |
| 工具卡 | `--bg-surface` + `--border`；运行中 spinner accent；完成 ✓ 用 `--text-2` | `.tsl-tool` / `.tsl-tool-glyph` |
| 文件 / 附件卡 | `--bg-surface` + `--border`；类型图标 / 标签 `--text-2` | `.tsl-attach-row` / `.tsl-att-item` |
| 状态栏 | `--text-2`；运行点 accent；上下文进度 accent | `.tsl-statusbar` / `.tsl-dot.run` |
| 侧栏项目状态 | 运行中 = accent 点 + 文案「运行中」；当前项目 = 选中叠加 + 左侧 `--text-1` 竖条；空闲 = `--text-3` 点 | `.tsl-side-projsub` / `.tsl-proj.active` |
| 画布大纲状态 | ✓ 已成稿 / 已修订 = `--text-1`；… 待补全 = `--text-2`；○ 未开始 = `--text-3`（字形 + 颜色冗余） | `.tsl-outline-state` |
| Trace 状态 | 失败 = `✕ 失败` + `--danger` 左边条 + `--danger-ink`；运行中 = accent 点 + 文案「运行中」 | `.tsl-trace-state` / `.tsl-trace-row-error` |
| Diff | 原文 `--bg-surface` + 2px `--text-2` 左边条；修改 `--overlay-hover` + 2px `--text-1` 左边条 | `.studio-diff-before` / `.studio-diff-after` |
| 三段声明 / 出版元数据 | 当前实现为灰阶文本 chip：已填 `--text-1`，待填 `--text-2`，不用绿/黄/红表达「待填」。若后续增加三段声明汇总：✅⚠️⛔ 图标与文案全用 `--text-2`，计数 `--text-1`；只有「未完成 >0」属于阻断项时计数才用 `--danger` | `.tsl-chip` / `.tsl-standard-card` / 元数据状态 |
| 设置 / 表单 | 输入框 `--bg-surface` + `--border-strong`；焦点环 accent；switch 开态中性反白 | `.tsl-input` / `.tsl-switch` |
| 弹层 / 抽屉 / 菜单 / 模态 | `--bg-elevated` + `--border-strong` + `--shadow-md`；遮罩 `--overlay-scrim` | `.tsl-palette` / `.tsl-modelpop` / `.studio-modal` / `.tsl-canvas2-drawer` |
| 论文预览 / 引用 | 正文 `--text-1`；可点引用 accent + 下划线；缺失引用用 `--danger` 下划线 + `--danger-ink` 文字 | `.tsl-paper-preview` / `.tsl-pp-cite` |
| 批注高亮 / 编号 | 选中叠 `--overlay-selected` / `--overlay-pressed`，编号中性反白；**不用黄色 / 蓝色** | `.tsl-pp-ann-hl` / `.tsl-pp-ann-pin` |
| 图表 / 大纲进度 | 进度填充 accent，轨道 `--border`；其他条形 / 类别用灰阶 | `.tsl-outline-bar` / `.tsl-trace-bar` |

---

## 6. 写新组件的正确姿势

```css
/* ✅ 推荐：全部来自 tokens.css */
.my-card {
  background: var(--bg-surface);
  border: 1px solid var(--border);
  color: var(--text-1);
}

.my-card:hover {
  background-image: linear-gradient(var(--overlay-hover), var(--overlay-hover));
  border-color: var(--border-strong);
}

.my-card[data-selected="true"] {
  background-image: linear-gradient(var(--overlay-selected), var(--overlay-selected));
  box-shadow: inset 2px 0 0 var(--text-1); /* 选中用中性竖条，不用 accent */
}

.my-link {
  color: var(--accent); /* 仅可点文本 / 链接 */
}

.my-error {
  color: var(--danger-ink);
  border-left: 2px solid var(--danger);
}
```

```css
/* ❌ 以下都会被 check:colors 拦下，或在评审时打回 */
background: #17181B;                    /* magic hex */
color: var(--tsl-ok);                   /* 旧的第二套状态色 */
background: color-mix(in srgb, var(--accent) 12%, transparent); /* 调色 */
border: 1px solid var(--accent);        /* 强调色用在边框 */
```

### 新组件自检 8 问

1. 这个颜色是在表达「Agent 正在工作」或「这是用户动作」吗？不是 → 用灰阶。
2. 是否新增了第二个强调色 / 绿 / 橙 / 黄 / 紫？删掉。
3. hover / 按下 / 选中是否用了 `--overlay-*`，而不是新色值？
4. 一屏内实心 accent 块是否 ≤2 个？超过 → 把按钮改成中性反白。
5. 12px+ 正文是否至少 `--text-2`？辅助文案是否避开了 `--text-3` 的 4.5:1 边缘？
6. 状态是否除了颜色还有 ✓ / ● / ○ / ✕ / 文案？
7. 弹层是否用 `--bg-elevated` + `--shadow-md`，卡片是否用 `--bg-surface` + `--border`？
8. 是否跑了 `npm run check:colors` 和 `npm run build`？

---

## 7. 自动守卫与构建

```powershell
cd desktop_ui
npm run check:colors
npm run build
```

`check:colors` 当前会检查：

- 暗 / 亮两套核心 token 的精确值（19 × 2，含 `--ink-inverse`、`--on-danger`）；
- `tokens.css` 之外禁止 `#hex` / `rgb()` / `rgba()` / `hsl()` / `color-mix()`；
- 禁止旧的 `--tsl-run / --tsl-ok / --tsl-warn / --tsl-err` 颜色变量；
- 正文 / 次级 / 辅助 / accent / on-accent / danger / on-danger 的 WCAG AA 对比度。

> 构建命令已绑定 `check:colors`，出现 magic hex 会直接让 `npm run build` 失败。

---

## 8. 验收（每次 UI 改动都做）

1. **灰度打印测试**：整页转灰度打印，层级、按钮、状态仍能一眼分清 → 通过。
2. **眯眼测试**：眯眼看 2 秒，视线应落在「正文 → 发送键 → 进度条」这条线上，而不是被某个色块抢走。
3. **对比度测试**：正文 ≥4.5:1、大字 / 图标 ≥3:1；`--text-3` 只用于 12px+ 非关键信息。
4. **强调色预算**：截图取色，accent 像素占比 ≤5%，一屏内实心 accent 块 ≤2 个。
5. **真实页面**：用 `http://127.0.0.1:1510/?preview=1` 固定 fixture 检查暗 / 亮两套主题，并确认浏览器 console 无错误。

### v1 落地验收记录（2026-12-20）

- `npm run build`：通过（含 `check:colors`、`tsc`、`vite build`）。
- 应用源码 `desktop_ui/src/**` + `index.html` 中，除 `tokens.css` 外原始色值 **0** 处；旧 `--tsl-*` 状态色 **0** 处。`public/thesisloom.svg` 的品牌黑白与 `scripts/check-color-tokens.mjs` 的期望值不在扫描范围（文档已注明）。
- 暗 / 亮两套核心 token 与对比度：通过；亮色下 `--danger` 不直接做正文色，文字用 `--danger-ink`（`--text-1`）。
- 真实页面：`?preview=1` 下主视图 / 画布 / 附件 / 证据 / 审稿 / 导出 / 写作规范 / 设置 全部加载，无 console error。
- 强调色预算（1600×1000 截图取色，`#818CF8` / `#4F46E5` 容差 24）：暗 / 亮均约 **0.12%**；实心强调色块均只有 **1 个**（32px 发送按钮）。即使把键盘焦点环算进来也仅 0.53%，远低于 5%。
- 灰度打印：整页转灰度后，侧栏层级、选中行、用户气泡、发送键、进度条、状态点仍可区分 → 通过。
- 正文 / 次级 / 辅助 / 强调色 / 危险色：逐 token 通过 checker；`--text-3` 仅用于占位符、禁用态、图标、分隔符与 12px+ 非关键信息。
- 状态冗余：画布大纲用 ✓ / … / ○ 字形 + 颜色；Trace 失败显示「✕ 失败」+ 红色左边条，运行中显示 accent 点 + 「运行中」；侧栏运行中项目带「运行中」文案；Composer 仅保留外层 2px 焦点环，不再出现双重焦点环。
- 参考截图：`docs/images/ui-color-dark.png`、`docs/images/ui-color-light.png`。

---

## 9. 变更记录

| 日期 | 版本 | 变更 |
| :--- | :--- | :--- |
| 2026-12-20 | v1 | 首次落地极简配色：选墨蓝 A；新建 `tokens.css` / `base.css`；删除暖色 `styles.css` 与旧 `theme-monochrome.css`；统一迁移 Studio 四个样式表与 TSX 内联色；默认主题改为暗色；新增 `check:colors` 守卫与本文档 |
