# 研究型论文写作规范调研（2026-12-22）

目标：从近期仍活跃维护、GitHub 关注度较高的论文写作 skill / 方法中提炼可复用的文本规范，并按章节和写作阶段拆分，供 ThesisLoom 按任务选择性注入。

> 数据说明：Star / Fork 数为 2026-12-22 通过 GitHub API 查询的近似值；仓库仍在更新中。规范正文为对公开方法的二次归纳，不是对原仓库文本的逐字复制。

## 调研来源

| 来源 | 关注度（约） | 最近更新 | 主要可借鉴内容 |
| --- | ---: | --- | --- |
| [Imbad0202/academic-research-skills](https://github.com/Imbad0202/academic-research-skills) | 61.5k stars / 4.7k forks | 2026-12-22 | 12-agent 写作流水线、摘要/引言/文献综述/审稿、anti-patterns、写作质量检查 |
| [Yuan1z0825/nature-skills](https://github.com/Yuan1z0825/nature-skills) | 57.9k stars / 3.0k forks | 2026-12-22 | Nature 风格按章节路由：title / abstract / intro / related work / method / experiments / discussion / conclusion |
| [Leey21/awesome-ai-research-writing](https://github.com/Leey21/awesome-ai-research-writing) | 36.9k stars / 2.6k forks | 2026-08-19 | 中文科研写作 prompt：逻辑检查、去 AI 味、实验分析、Reviewer 视角 |
| [Adkid-Zephyr/anti-defensive-writing-Skill](https://github.com/Adkid-Zephyr/anti-defensive-writing-Skill) | 8.4k stars / 208 forks | 2026-11-15 | 防御性写作识别：能删则删，不能删则具体化，严谨 ≠ 自我削弱 |
| [AIScientists-Dev/academic-humanizer](https://github.com/AIScientists-Dev/academic-humanizer) | 7.9k stars / 534 forks | 2026-12-10 | 学术去 AI 味：删除空泛重要性、机械三段式、AI 高频词，保留证据边界 |
| [Norman-bury/research-writing-skill](https://github.com/Norman-bury/research-writing-skill) | 3.8k stars / 237 forks | 2026-12-22 | 逐章写作：写前最小上下文、机制轴文献综合、方法六步序、报数口径、章节记忆 |
| [delibae/claude-prism](https://github.com/delibae/claude-prism) | 1.9k stars / 184 forks | 2026-12-03 | 本地优先科研写作工作台与技能路由思路 |
| [writing-resources/awesome-scientific-writing](https://github.com/writing-resources/awesome-scientific-writing) | 1.1k stars / 76 forks | 2026-09-15 | 科学写作工具与教程索引 |
| [kgraph57/paper-writer-skill](https://github.com/kgraph57/paper-writer-skill) | 74 stars / 9 forks | 2026-08-12 | IMRAD 阶段门禁、报告指南、对抗式审稿、论文类型检查 |

补充方法来源：Nature-Style Scientific Writing 的章节片段（abstract / intro / related-work / method / experiments / discussion / conclusion / title）；Research Writing Skill 的 `intro-axes`、`methods-component`、`results-numbers`、`literature-synthesis`；Leey21 的论文逻辑检查、实验分析与去 AI 味 prompt；本地 `anti-defensive-writing` 规则。

## 提炼出的 13 条规范与归类

| # | 规范 | 分类 | 主要解决的问题 |
| ---: | --- | --- | --- |
| 1 | 文章架构：章节分工与论证链 | 文章架构 | 章节很多但主线不清、贡献与证据不对应 |
| 2 | 标题与摘要：一句话主张与五步证据链 | 标题与摘要 | 摘要像引言缩写、标题口号化 |
| 3 | 引言：漏斗、缺口与贡献定位 | 引言 | 背景过长、缺口写成“没人用我们的方法” |
| 4 | 相关工作：机制轴综合而非逐篇罗列 | 相关工作 | 文献报菜名、引用无对比 |
| 5 | 方法：目的—机制—可复现 | 方法与模型 | 模块像黑盒、公式无动机、不可复现 |
| 6 | 结果：证据阶梯与数字口径 | 结果与实验 | 逐格念表、显著性误用、百分比/百分点混淆 |
| 7 | 讨论：解释、竞争解释与边界 | 讨论与局限 | 重复结果、跳过替代解释、泛泛局限 |
| 8 | 结论：贡献—证据—边界 | 结论 | 结论塞新主张、夸大意义 |
| 9 | 行文逻辑：一段一义与已知到未知 | 行文逻辑 | 段落多主题、机械连接词、章节断裂 |
| 10 | 证据与引用：主张—证据—出处 | 证据与引用 | 引用装饰化、数字不一致、claim 过强 |
| 11 | 语言表达：清晰、克制、去模板腔 | 语言表达 | AI 高频词、空泛重要性、防御性写作 |
| 12 | 学术诚信与 AI 使用边界 | 学术诚信 | 造引用/数据、AI 使用不披露、p-hacking |
| 13 | 投稿规范：格式、报告清单与图表 | 投稿规范 | 模板不符、缺少报告清单、图表不可读 |

## 选择性注入设计

`standardCategoriesForText` 按“任务 + 章节关键词”选择类别，而不是每轮注入全部规范：

- 所有写作任务默认注入：文章架构、行文逻辑、证据与引用、语言表达、学术诚信。
- 摘要/标题、引言、相关工作、方法、结果、讨论、结论：根据任务关键词只注入对应章节规范。
- 全文/整篇/完整初稿：注入全部章节规范。
- 审稿/改稿/润色：额外注入审稿修改与投稿规范；若未指定章节，则补齐全部章节规范。
- 投稿/期刊/格式/checklist：额外注入投稿规范。

这样写作 AI 拿到的是一组短而相关的约束；Lead 仍可通过 `list_standards` / `read_standard` 查看和选择具体规范。
