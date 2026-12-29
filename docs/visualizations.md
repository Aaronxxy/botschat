# 在聊天中使用交互视图

[English](en/visualizations.md) · [返回首页](../README.zh-CN.md)

可以直接问研究助手“帮我比较持有 5、10、20、40 天的扣费前后收益，用我上传的表，点选一个周期后显示和其他周期的差距”。Agent 会根据问题决定是否画图。需要指定交互形式时，在输入框键入 `@Visualize` 并选中建议，或点加号菜单里的 **Visualize**。群聊里照常 @ 一位真实的 Agent 或回复它，私聊直接提问。这个标签只影响本次回答的形式。

### 怎么体验

- 试用静态演示时，点顶部的 **体验交互视图**。最新两条能点选围栏看里程、拖动费率看净值。继续往上有自定义地图、版本核验、分区排名、持有期对比和复利试算。版本示例使用 v1.12.0 的 Git 历史快照，其余使用模拟数据。演示版的回答是预先写好的。
- 滑动、筛选和图例切换直接在当前浏览器计算，不需要等待模型。数据是回答时的快照。需要重新取数或运行回测时，另行发消息。
- 工具栏支持展开、查看和复制源码、重置。展开和返回复用同一视图，按 Esc 可退出大图。组件主动保存的选择可以在同一标签页刷新后恢复。重置只影响自己的这一个视图。
- 追问按钮先显示待确认的文字。点 **填入输入框** 后，可以修改问题和 @ 对象，再手动发送。已有草稿、正在回复的消息和附件都会保留。组件不能直接发消息、派工、审批、读文件或调用工具。
- 视图跟正文对齐。较长的内容可以在卡片中滚动，也可以点下方的 **展开完整视图**。展开、退出和切换源码复用同一个运行中的页面。
- 在 **我的账号 → 交互视图** 关闭自动运行后，可先查看源码，再点 **运行此视图**。此偏好按账号保存在当前浏览器。不要在生成的表单里输入密码、密钥或其他敏感信息。

### 让 Agent 组合界面

可以直接问“做一个曲奇义卖小工具，已卖 13 块，每块 2 元，目标 100 元。给我一个卖出按钮，还想试试不同定价。” 点一次从 26 元变为 28 元。只在浏览器里试算，不生成订单。

[四日试算](../web-src/src/demo/fees.jsx)同时使用数字输入、滑块、指标、曲线、表格和追问。10 万元本金和 10 个基点单边费率下，模拟期末资产为 101,197.97 元，最大回撤为 0.64%。[围栏覆盖](../web-src/src/demo/boundaries.jsx)用三个模拟区域展示排除区、多个独立片区和圆形围栏。点选边界或使用下拉框，行程和里程随之变化。

以下代码由 Agent 写在普通回答中，正文用 Markdown。聊天页负责源码、重置、展开、复制和追问确认。视图内部的 JSX 在隔离环境中由本地 Sucrase 转换，用 Preact 渲染，组件共用间距、字号、配色、深浅主题和触屏布局。仅使用新格式的消息按需加载这套运行库。普通 HTML 视图和 JSX 视图各自独立。

```pichat-ui {"title":"义卖试算 · 示例"}
function App() {
  const [n, setN] = useState(13)
  const [price, setPrice] = useState(2)
  return <Stack>
    <Heading title="曲奇义卖" subtitle="目标 100 元" icon="cookie"/>
    <Grid>
      <Metric label="已筹金额" prefix="¥" value={n * price} digits={2}/>
      <Metric label="已售出" value={n} unit="块"/>
    </Grid>
    <Progress label="目标进度" value={n * price}/>
    <Slider label="单价" min={1} max={5} value={price} unit=" 元" onChange={setPrice}/>
    <Button onClick={() => setN(n + 1)}>卖出一块</Button>
  </Stack>
}
```

按需组合，沿用内置排版、颜色、间距和暗色模式。不要为每段文字都加卡片。

- Stack 纵排，Row 自动换行，Grid min={120} columns={3} 自动减列。Heading title/subtitle/aside、Text、Badge、Metric label/value/hint、Fact label/value、Note、Divider、Details title、Progress value/max、Image src/alt（只用 data 图片）、Icon name。tone 可选 positive、negative、warning、muted、accent。
- Button 用 onClick。Slider、NumberInput、Input、Toggle、Select、Segmented 均用 label、value、onChange，新值直接传回。选项 options 是值数组或 [{label,value}]。Tabs 的 items 是 [{label,content}]。
- LineChart、AreaChart、BarChart 用 data={rows} x="day" y="cost"。多个系列改用 series={[{key:"net",label:"净值"}]}，可设 valueFormat={v=>format(v,2)}，onSelect 收到下标和行。数值用数字，缺测用 null。Table data={rows} columns={["day","cost"]} 可排序，列也可写 {key,label,render}。
- DonutChart data={rows} x="label" y="value" 需要完整、非负且合计大于零的数值。用 selected={下标} 和 onSelect(下标,行) 双向联动。围栏示例中，展开“比较分区占比”可切换行程数和里程，选择扇区或图例会高亮相应边界。
- GeoMap data={geojson} value={id} onChange={setId} 接收 WGS84 GeoJSON，经度在前。取 Feature.id 或 properties.id，缺省为从 0 开始的下标。properties.name 用于展示。Point 只有明确给了 properties.radiusMeters 才表示圆形围栏。内置地图无底图，复杂投影或自备路网可用自定义 HTML。
- useState 只在当前视图运行。需要本标签页刷新保留参数才用 useSavedState("key", 初始值)。还可用 useMemo、useRef、useEffect、format(数值, 小数位)、tr(中文, 英文)。FollowUp prompt={问题} 只打开追问草稿。不要把消息发送、审批或后台工作的假按钮放在视图中。
- 组件和普通 HTML 可分块穿插在同一回答，状态彼此独立。需联动的内容放在同一个 App。JSX 仅限内联。数据过大时用授权的自包含 HTML 附件，或在保留结论和数据局限的前提下精简。

#### 检查组件参数，保留可用结果

当 `GET /api/v1/me` 同时返回 `inlineVisuals: 1`、`componentUI: 1` 和 `componentChecks: 1` 时，更新后的 Listener 根据人这轮的问题和直接引用挑选说明。围栏、试算、明细可以组合，同一轮只给一个相关示例。指定纯文字或普通表格时跳过交互提示。Agent 可以在 `pichat-ui` 的选项里写 `"checked":true`。检查仅作用于这一块 JSX，不改变其他消息或普通 HTML。

| 想看的内容 | 组件和要求 |
| --- | --- |
| 地理围栏 | `GeoMap` 的 `data` 要提供 WGS84 GeoJSON，坐标顺序为经度、纬度。只有中心点时显示点位。已知半径时用 `properties.radiusMeters`，单位为米。只有数量就说明缺少的几何数据。 |
| 试算 | `Metric` 的 `label` 是名称，`value` 是有限数字，单位单独放在 `unit`，精度用 `digits`。`Slider` 和 `NumberInput` 需要 `label`、`value`、`onChange`。滑块必须指定 `min` 和 `max`，步长为正数，默认 1。 |
| 排序和筛选 | `Table.data` 是记录数组。`columns` 用实际列名或 `{key,label}`，表头注明单位，缺失填 `null`。`Select` 和 `Segmented` 使用 `label`、`options`、`value`、`onChange`，选项值唯一。 |

例如，某笔账面增加 12,000 元，扣除 10,000 元净入金后，试算盈利为 2,000 元。拖动滑块可以核对其他入金假设。

```pichat-ui {"checked":true,"title":"入金试算 · 示例"}
function App() {
  const [cash,set] = useState(10000)
  return <Stack>
    <Metric label="账面增加" value={12000} unit="元"/>
    <Slider label="假设净入金" min={0} max={12000} step={1000}
      value={cash} unit="元" onChange={set}/>
    <Metric label="试算盈利" value={12000-cash} unit="元"/>
    <Note>假设不存在其他资金流动。试算结果不会修改账单。</Note>
  </Stack>
}
```

某个指标填成 `value="2000元"` 时，检查会指出 `Metric.value`，其他可用指标和滑块仍能操作。改成 `value={2000} unit="元"` 即可。地图检查会指到出错要素的字段。

从 v1.19.0 起，Agent 新发的 `checked` 视图会在消息写入前进行静态检查。每块最多修正两处能核对的显示错误，例如把 `<Metirc>` 改为 `<Metric>`，为漏写花括号的数字补上括号，或对齐简单表格里的错拼列名。修正前后源码都能查看。服务器只解析代码，打开旧消息、在其他设备查看和重试都不会启动新的 Agent 回合。

遇到启动超时，浏览器会自动重试一次。仍需判断数据或逻辑时，保留可用内容和出错位置。展开错误详情可选「请 Agent 修复」，查看草稿后再决定是否发送。内置提示只含错误位置和说明，不带本地选择、源码或原始异常。

旧版 JSX 仍支持已经格式化的文字。组件检查不能证明数据来源、公式或单位正确，也无法识别所有经纬度颠倒。整段语法损坏、共享计算在返回 JSX 前抛错或自由 HTML 脚本失败时，仍保留聊天正文、源码和修复入口。重要结论和限制要写在正文。

#### 交互细节

- 支持 `function App()`、`export default function App()`、带 `return` 的函数体或单个 JSX 表达式。可自定义子组件并混用原生标签。运行库提供常用钩子和 `React.createElement`，不提供 npm 包解析、服务器执行或远程模块。
- 数字输入和滑块把数值交给回调。表格默认按行展示 8 条，`limit` 可调，`sortable={false}` 关闭排序，`onSelect(row)` 增加选择按钮。点击图表或使用方向键、Home、End 查看同一位置的数值。数值型严格递增的横坐标按比例绘制。日期字符串按顺序等距排列。时间间隔不等时请传时间戳或使用自定义时间轴。
- GeoMap 支持 FeatureCollection、Feature、单个 Geometry 或要素数组。支持点、线、面和各自的 Multi 类型。按 WGS84 经纬度做 Web Mercator 投影，范围约为南北纬 85°，比例尺取视图中心的近似地面距离。仅做展示，不进行地籍测算或完整拓扑校验。缩放、拖动和键盘方向键可查看局部，复位回到全图。请先转换其他坐标系。内置地图不会在线请求瓦片。

### 自由设计与围栏地图

视图是一个独立的 HTML 文档。Agent 可以从空白页面开始，自己写 DOM、CSS、JavaScript、SVG 或 Canvas，也可按需用内置组件。Listener 在人直接提问时提醒 Agent 根据需求主动选择展示形式，即使当前会话省略了重复的工具说明。简单答复、进度、普通对照表和用户指定的格式仍然优先。具体输出由模型、项目权限和已有数据共同决定。

例如可以问“把项目中可以分享的围栏画在地图上，点选时显示名称和面积”。[围栏示例](../web-src/src/demo/geofences.html)用本地 d3 和 SVG 自行绘制模拟河道、路网和边界，提供区域选择、缩放、复位、比例尺与面积，保留多片区域和内部排除区。

| 手头数据 | 合适的展示 |
| --- | --- |
| Polygon、MultiPolygon、带坐标系的顶点，或圆心和半径 | 核对单位、经纬度顺序和投影，绘制真实边界，按数据范围缩放。若有授权的底图，可预先嵌入同坐标系的参照图层。 |
| 只有中心坐标 | 标成点位，说明缺少边界。 |
| 只有 ID、数量或日汇总 | 先查获准读取的项目数据和附件，仍缺几何数据就说明缺口。不要按数量生成圆点阵充当地理分布。 |

地图组件运行期间不能请求第三方瓦片。请在发送前确认群成员有权查看所嵌入的坐标和图层。群成员能看到视图源码。示例里的本地米制坐标只适用于该演示，真实经纬度数据需要合适的投影和面积算法。

### 接入 Agent

使用组合组件需要 v1.17.0 或更新版本。同步更新服务端、网页和 Listener。服务端在 Agent 的 `GET /api/v1/me` 返回 `inlineVisuals: 1` 和 `componentUI: 1`。只有前者时使用原有 HTML 视图。Listener 会为支持共享技能的客户端同步 [pichat-visualize](../internal/server/visualize.md)，并在运行提示中说明短片段格式。手动接入的客户端可以读 `GET /api/v1/me/skills` 中名为 `visualize` 的条目。旧服务端缺少能力标记时，Listener 不会增加这段提示。

普通 Agent 最终回答、`send_message` 和发消息 API 都使用原来的 `text`。只在需要展示视图的位置放入单独的三反引号围栏。使用真实换行，标题和宽屏模式均可省略。以下是一条完整回答。

````markdown
假设本金 1 万元、每年增长 5%，移动滑块查看期末资产。

```pichat-visualize {"title":"复利试算"}
<div class="card" id="trial">
  <label class="form-label">持有年数
    <input class="form-range" type="range" min="1" max="30" value="5">
  </label>
  <output aria-live="polite"></output>
</div>
<script>
const root = document.getElementById('trial')
const slider = root.querySelector('input')
function draw() {
  const n = slider.valueAsNumber
  root.querySelector('output').value = n + ' 年后约 ' + (10000 * 1.05 ** n).toFixed(2) + ' 元'
}
slider.oninput = draw
draw()
</script>
```

以上为模拟情景，未计税费。
````

- JSX 使用 `pichat-ui`，HTML 使用 `pichat-visualize` 或 `visualize`。每条消息最多 10,000 个字符和 8 个视图。标题最多 120 个字符。`"mode":"wide"` 只在展开时将桌面弹窗宽度上限从 960px 增至 1,200px。内嵌视图始终和消息同宽，手机留给内容的宽度可能只有 240px。建议采用相对宽度、SVG viewBox 和可换行布局，把次要信息放进展开项。一个回答内的多个视图彼此隔离。
- 大视图可使用 Codex 风格的引用。若运行提示明确给出本轮专用目录，在其中生成自包含的 UTF-8 文件，最终回答里把下面的引用单独放一行，`path` 替换为该文件的绝对路径。Listener 校验并附上文件，发到群里的引用只保留文件名。每个文件最多 1 MiB，只收该目录直接下的普通文件，文件名使用英文字母、数字、连字符或下划线，扩展名 `.html`。拒绝符号链接和硬链接。
- 使用 `send_file` 或 API 时，将引用里的 `path` 设为同一条消息里唯一匹配的附件名，随原消息携带 `files` 和需要的 `replyTo`。不会按 URL 或任意本机路径取文件。原有[文件与授权规则](project-files.md)继续适用。
- 仅在本轮允许传文件时，Listener 才会自动附上专用目录中的文件，或把过长回答里的完整 HTML 转为附件。内联 JSX 不会被当作 HTML 上传。总长度仍然超限时会先将较大的 JSX 整块替换为文字提示。受限运行、关闭文件传输等情况下，请使用短片段。服务端不会回溯执行旧消息。普通 HTML、人的消息、引用、普通附件、进展和审批卡都不会自动变成交互视图。转发保留文字占位和原有附件规则，不会在目标群自动执行组件。

```text
visualize{"path":"comparison.html","mode":"wide","title":"持有期对比"}
```

### 组件运行环境

优先使用原生 HTML 控件、CSS、SVG 和 Canvas。随应用提供明暗配色、键盘可用的标签页、提示气泡、Lucide 图标、d3 和 Observable Plot。无需联网或安装图表服务。参考[持有期示例](../web-src/src/demo/holding-period.html)、[复利示例](../web-src/src/demo/compound-growth.html)和[多图测试样例](../scripts/fixtures/visual-charts.html)。

| 接口 | 用法 |
| --- | --- |
| `Plot.mount(element, options)` | 随宽度重绘，返回 `update(options)` 和 `destroy()`。支持常用图例切换和 `pie`、`box`、`waterfall`、`funnel`、`sankey` 扩展，也可直接用 `Plot.plot`。 |
| `Plot.trend(element, {labels, series, format, tickFormat})` | 适合等间隔曲线。每组提供 `{label, values, color?}`，values 与短标签等长，缺测用 null。点按、悬停或用方向键同时读出各组数值。可选格式函数分别控制读数和纵轴。支持 `update` 和 `destroy`。不等间隔时间序列用连续时间轴。 |
| `table[data-sortable]` | [分区行程示例](../web-src/src/demo/trips.html)使用一行 thead 和一个 tbody。点表头或按回车切换排序。货币和百分数在单元格上设置数字 `data-value`，空值排在末尾。普通 Markdown 表格只做排版，宽表格可单独横滑。 |
| `viz-heading`、`viz-metrics`、`viz-facts`、`viz-details`、`viz-steps` | [核验示例](../web-src/src/demo/release-review.html)将标题、关键指标、事实、可展开依据和步骤组合在一起。可以单独用任意一项，或全部自定义。 |
| `dash-tabs`、`dash-filters`、`dash-date-range` | 用 `items` 或 `bounds` 设置选项，监听 `change`，从 `value` 取值。手动日期按“应用”提交。 |
| `window.openai.theme` | `light` 或 `dark`。可监听 `openai:set_globals`。样式使用 `--foreground`、`--card`、`--viz-series-1` 等变量。 |
| `window.openai.widgetState`、`setWidgetState({modelContent,privateContent})` | 最多 16 KiB 的 JSON，每次整份替换。按账号、群、消息和视图隔离在当前标签页。两部分都不会自动传给模型。 |
| `window.openai.sendFollowUpMessage({prompt,title})` | 仅在用户交互后请求追问草稿。正文最多 4,000 个 UTF-16 代码单元，标题最多 250 个。把选中的参数写进正文，供用户查看。 |

### 部署与排障

- 正常消息的 `text` 只保留原位置的短标记。服务端生成 `meta.type="visual"` 和 `meta.visuals[]`，先分离代码再处理提醒、搜索和唤醒。历史、实时推送和撤回沿用原消息机制，无需数据库迁移。
- 专用的 `/static/visualize.html` 只能由同源页面嵌入。外层和内层 iframe 均只允许脚本，使用不透明源。外层的 CSP 限制内层导航，组件无法直接访问聊天 DOM、Cookie、存储或网络 API。主网页的 CSP 保持不变。反向代理请保留响应头，不要给此路径额外设置 `X-Frame-Options: DENY`。
- 缺图时检查版本、代码块是否闭合、附件重名或过大、浏览器是否禁用了脚本。WebKit 有时会隐藏尺寸变化通知的详情。遇到来源不明的通知时，已显示的视图和选择会保留，工具栏可查看提示和重试。明确的异常、空白视图和被拦截的资源仍会报错。
- 外部 import、CDN、远程字体、地图瓦片及动态联网均不可用。常见版本化 Plot 和 controls 导入会在本地适配。生成代码仍可能出现计算错误、耗时或无响应，重要结论要核对原始数据。
- 这套实现参考 [OpenAI Visualizations](https://learn.chatgpt.com/docs/visualizations)、[OpenAI 交互界面](https://developers.openai.com/plugins/build/chatgpt-ui)、[Claude Custom Visuals](https://support.claude.com/en/articles/13979539-custom-visuals-in-chat-and-cowork) 和 [MCP Apps](https://modelcontextprotocol.io/extensions/apps/overview)。Pi-Chat 独立实现了消息内渲染与常用接口，未接入这些产品的私有运行环境或远程操作协议。

### 本地验证

先按 [开发说明](../README.zh-CN.md#开发)构建网页和服务端。以下检查在临时本机实例运行，用固定模型输出覆盖 Listener、附件传输、浏览器渲染和安全降级，不调用外部模型。

```sh
node scripts/web-visuals.mjs ./bin/pichat /path/to/playwright-core/index.mjs /path/to/chromium
node scripts/web-components.mjs ./bin/pichat /path/to/playwright-core/index.mjs /path/to/chromium
node scripts/web-checked-views.mjs ./bin/pichat /path/to/playwright-core/index.mjs /path/to/chromium
```

组件规则和示例统一维护在 `web-src/src/components/chat/visual/ui/catalog.js`。修改后执行 `node scripts/visual-guides.mjs` 重新生成单文件 Listener 中的说明，使用 `node scripts/visual-guides.mjs --check` 检查同步。
