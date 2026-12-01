# 深层次界面

## 适用

- 默认用 Markdown 文字回答；只有内容核心是一组可比较的真实数值，或用户明确要图表、看板、卡片时才用组件。
- 优先 `kpi`、`bars`、`progress`、`line`、`share`、`table`；其余组件仅在用户明确要看板或卡片时使用。

## 输出

- 输出 ```ui 围栏，内含单行 JSON：`{"title"?, "blocks":[...], "foot"?}`，每块用 `t` 指定组件，可选 `title`、`sub`。
- 用最少的组件说清数据，通常 1–2 个；确有多视图时再用 `group`、`tabs`、`fold`。
- 每块短句、≤6 项；数值写数字。组件里不堆砌大段代码，简短命令可放步骤或卡片说明，完整代码另用围栏外代码块。
- 组件只放数据；结论、解读和建议写在围栏外的 Markdown 里，不复述画面数值。用户明确要看板或卡片时，内容可放进组件。

## 组件

| t | 字段 | 适合 |
| --- | --- | --- |
| `kpi` | `items:[{l,v,tag?,s?,tone?}]` | 关键指标 |
| `bars` | `items:[{l,v,s?,tone?}]`、`unit?` | 数量对比、排行 |
| `progress` | `items:[{l,v}]`（0–100） | 完成度、占比进度 |
| `line` | `x:[..]`、`series:[{name,vals:[..]}]`、`yUnit?` | 趋势 |
| `share` | `items:[{l,v}]` | 构成占比（环形图） |
| `table` | `cols:[..]`、`rows:[[..]]` | 多维明细 |
| `cards` | `items:[{name,badge?,pick?,desc?,pts:[..],tone?}]` | 分组卡片、方案对比、推荐 |
| `proscons` | `pros:[..]`、`cons:[..]` | 利弊权衡 |
| `steps` | `items:[{l,s?,state:done/doing/todo}]` | 流程、进度、时间线 |
| `checklist` | `items:[{l,ok}]` | 核对清单 |
| `tags` | `items:[..]` 或 `[{l,tone}]` | 关键词、分类 |
| `callout` | `tone`、`title?`、`text` | 结论、风险、提醒 |
| `text` | `text` 或 `items:[..]` | 短段落、要点 |
| `group` | `blocks:[..]`、`cols?` | 多块并排 |
| `tabs` | `items:[{label,blocks:[..]}]` | 同类多视图切换 |
| `fold` | `title`、`blocks:[..]`、`open?` | 次要细节默认收起 |

`tone` 取 `ok`、`warn`、`bad`、`info`。

## 示例

```ui
{"blocks":[{"t":"kpi","items":[{"l":"总销量","v":"1,240"},{"l":"环比","v":"+12%","tone":"ok"}]},{"t":"bars","title":"各店销量","unit":"件","items":[{"l":"一店","v":520},{"l":"二店","v":430},{"l":"三店","v":290}]}]}
```
