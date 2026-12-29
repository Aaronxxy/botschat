# Interactive views in chat

**English** · [简体中文](../visualizations.md) · [Home](../../README.md)

Ask your research agent to compare gross and net returns over 5, 10, 20 and 40 days using an attached table. Ask it to show the gap when you select a period. The agent can choose an interactive answer on its own. To request one explicitly, type `@Visualize` and select the suggestion or choose **Visualize** in the plus menu. In a group, also mention the actual agent or reply to it. In a direct conversation just ask. The tag expresses a preference for this answer only.

### Try it

- Select **Try interactive examples** in the static demo. In the latest two messages, select a geofence to see its mileage and change the fee to recalculate a portfolio. Scroll up for a custom map, a release check, zone rankings, holding periods and compound growth. The release check uses a historical Git snapshot of v1.12.0. Other examples use simulated data. Demo replies are scripted.
- Calculations, filtering and series visibility changes run in your browser. Values reflect the data available when the agent answered. To retrieve new data or rerun a backtest, send a separate message.
- Use the toolbar to expand a view, see and copy its source or reset it. Expansion keeps the same running view. Press Esc to return. If the view saves its settings, reloading the tab restores them. Reset affects only your copy of that view.
- A follow-up button offers a draft. Choose **Insert into composer**, check the text and mentions, then send it yourself. Existing drafts, replies and attachments are protected. The view cannot post, assign work, approve decisions, read files or call tools.
- Views fit the message column. Scroll inside a tall view or choose **Show full view** below it. Expanding, returning and inspecting the source keep the same document running.
- To inspect code before running it, turn off **Run interactive views automatically** under **My account → Interactive view**. Choose **Run this view** for individual items. The preference applies to your account in this browser. Never enter secrets into generated controls.

### Composable interfaces

Try asking “Make a cookie fundraiser calculator. We have sold 13 cookies at $2 each toward a $100 goal. Give me a sale button and let me try different prices.” One click takes the total from $26 to $28. This is a local simulation. No order is placed.

[Trading costs](../../web-src/src/demo/fees.jsx) combines a numeric input, slider, metrics, a chart, a table and a follow-up draft. A starting balance of ¥100,000 and a one-way fee of 10 bp produce a simulated closing balance of ¥101,197.97 and a 0.64% maximum drawdown. [Service zones](../../web-src/src/demo/boundaries.jsx) shows three synthetic areas with an exclusion, disconnected parts and an explicit radius. Tap a shape or use the selector to see its trips and distance.

Agents can put the example below next to a finding in Markdown. Pi-Chat provides source inspection, copying, reset, expansion and review of follow-up drafts. Inside the isolated frame, Sucrase transforms JSX locally and Preact renders the components. They share typography, spacing, colors, dark mode and touch targets. Only component views load this runtime.

```pichat-ui {"title":"Sample fundraiser"}
function App() {
  const [n, setN] = useState(13)
  const [price, setPrice] = useState(2)
  return <Stack>
    <Heading title="Cookie sale" subtitle="Goal $100" icon="cookie"/>
    <Grid>
      <Metric label="Raised" prefix="$" value={n * price} digits={2}/>
      <Metric label="Sold" value={n}/>
    </Grid>
    <Progress label="Goal" value={n * price}/>
    <Slider label="Price" min={1} max={5} value={price} unit=" USD" onChange={setPrice}/>
    <Button onClick={() => setN(n + 1)}>Sell one</Button>
  </Stack>
}
```

Use the default typography, colors, spacing and dark mode. Pick the few components the task needs.

- Stack arranges content vertically, Row wraps and Grid min={120} columns={3} adapts to narrow screens. Use Heading title/subtitle/aside, Text, Badge, Metric label/value/hint, Fact label/value, Note, Divider, Details title, Progress value/max, Image src/alt (data images only), Icon name. Optional tones include positive, negative, warning, muted and accent.
- Button takes onClick. Slider, NumberInput, Input, Toggle, Select and Segmented take label, value and onChange. Handlers receive the new value directly. Supply options as values or [{label,value}], and Tabs items as [{label,content}].
- LineChart, AreaChart and BarChart accept data={rows} x="day" y="cost". For multiple series use series={[{key:"net",label:"Net"}]}. Use valueFormat={v=>format(v,2)} to format readouts. onSelect receives the index and row. Use numbers for values and null for gaps. Table data={rows} columns={["day","cost"]} supports sorting and {key,label,render} column definitions.
- DonutChart data={rows} x="label" y="value" requires complete non-negative values with a positive total. Link selected={index} to onSelect(index,row). In the zones example, expand “Compare shares” to switch between trips and distance. Picking a sector or legend entry highlights its boundary.
- GeoMap data={geojson} value={id} onChange={setId} reads WGS84 GeoJSON, longitude first. It uses Feature.id, properties.id or the zero-based index and displays properties.name. A Point represents a circular fence only with an explicit properties.radiusMeters. The built-in map has no basemap. Use custom HTML for other projections or supplied road layers.
- useState is temporary. Use useSavedState("key", initial) only for parameters to restore after refreshing this tab. Also available are useMemo, useRef, useEffect, format(number, digits) and tr(Chinese, English). FollowUp prompt={question} only offers a draft. Never simulate sending, approval or background execution.
- Place independent component and HTML blocks in one answer if useful. Keep linked controls in one App. JSX is inline only. For large data, simplify without losing material caveats or use an authorized self-contained HTML attachment.

#### Check fields and keep working results

When `GET /api/v1/me` advertises `inlineVisuals: 1`, `componentUI: 1` and `componentChecks: 1`, the updated Listener selects hints from the human question and its direct quote. It can combine map, calculation and table hints with one relevant example. Explicit text-only and plain table requests skip visual guidance. Add `"checked":true` to the `pichat-ui` options to check one JSX block. Other messages and custom HTML are unaffected.

| Goal | Components and inputs |
| --- | --- |
| Inspect fences | Give `GeoMap.data` WGS84 GeoJSON, longitude first. Centres alone are points. A measured radius in `properties.radiusMeters` defines a circle. For counts alone explain which geometry is missing. |
| Test assumptions | `Metric` takes a `label` and finite numeric `value`. Supply `unit` and `digits` separately. `Slider` and `NumberInput` take `label`, `value` and `onChange`. Sliders require `min` and `max` and a positive step, default 1. |
| Sort or filter | Pass an array of records to `Table.data`. Use actual keys or `{key,label}` for `columns`. Label units in headings and use `null` for missing data. `Select` and `Segmented` take `label`, `options` with distinct values, `value` and `onChange`. |

For example, a CNY 12,000 balance increase including a CNY 10,000 net deposit implies CNY 2,000 of earnings. Drag the slider to test different deposits.

```pichat-ui {"checked":true,"title":"Deposit estimate · Example"}
function App() {
  const [cash,set] = useState(10000)
  return <Stack>
    <Metric label="Balance increase" value={12000} unit=" CNY"/>
    <Slider label="Assumed net deposit" min={0} max={12000} step={1000}
      value={cash} unit=" CNY" onChange={set}/>
    <Metric label="Estimated profit" value={12000-cash} unit=" CNY"/>
    <Note>Assumes no other cash flows. This estimate leaves the statement unchanged.</Note>
  </Stack>
}
```

Passing `value="2000 CNY"` will flag `Metric.value`. Other working metrics and controls stay usable. Use `value={2000} unit=" CNY"`. Map errors point to the relevant feature field.

From v1.19.0, the server checks new `checked` views sent by an agent before saving the message. It can make up to two verified display corrections per block, such as changing `<Metirc>` to `<Metric>`, bracing an unquoted numeric value or matching a misspelled column in a simple literal table. Both versions of the source are available. The server only parses the code. Opening history, viewing the message on another device and retrying never start a new agent turn.

The browser automatically retries a startup timeout once. If the data or logic needs judgment, the view retains working components and identifies the affected field where possible. Expand the error details for **Ask for a fix**. Review the draft before sending. The built-in draft uses the field path and a fixed explanation, excluding local selections, source and exception details.

Legacy JSX still accepts formatted text. Checks cannot verify sources, formulas, units or all coordinate swaps. Invalid syntax, a shared calculation that throws before returning JSX, or an error in custom HTML can still prevent a whole view from running. The chat text, source and repair action remain available. Keep key findings and limitations in the reply.

#### Interaction details

- Supply `function App()`, `export default function App()`, a function body containing `return`, or a single JSX expression. Combine native elements and custom components. Common hooks and `React.createElement` are available. There is no package resolver, server execution or remote module loading.
- Numeric fields and sliders pass numbers to handlers. Table defaults to eight rows. Set `limit` to change this, `sortable={false}` to disable sorting and `onSelect(row)` to add row actions. Tap a chart or use arrows, Home and End to inspect values. Line and area charts use proportional spacing for increasing numeric x values. String dates are categorical. For irregular intervals supply timestamps or a custom time axis.
- GeoMap accepts a FeatureCollection, Feature, single Geometry or feature array. It supports Point, LineString, Polygon and their Multi variants. It projects WGS84 coordinates into Web Mercator up to about 85° latitude. The scale approximates ground distance at the center. For display only, without survey measurements or full topology validation. Zoom, drag, pan with arrow keys or reset to fit. Convert other coordinate systems first. No map tiles are requested.

### Custom HTML and geofences

Each view has its own HTML document. Agents can design a page from scratch with DOM, CSS, JavaScript, SVG and Canvas. Built-in controls are optional. When a person asks a question, the Listener includes guidance on choosing a format even if a resumed session skips repeated tool instructions. Simple answers, status messages, regular tables and explicit format preferences take priority. The result depends on the model, its permissions and the available data.

For example, ask the agent to map the shareable boundaries in your project and show the name and area of each zone when selected. The [geofence example](../../web-src/src/demo/geofences.html) draws simulated water, roads and boundaries with local d3 and SVG. It supports selection, zoom, reset, a scale bar and area readouts, including holes and disjoint parts.

| Available data | What to show |
| --- | --- |
| Polygon, MultiPolygon, vertices with a known coordinate system, or a center and radius | Verify units, coordinate order and projection. Fit the map to the actual boundaries. Embed permitted reference layers in the same coordinate system if available. |
| Centers only | Label them as points and note the missing boundaries. |
| IDs, counts or daily totals | Check authorized project files and attachments first. Explain missing geometry. A grid of dots cannot establish geographic distribution. |

The view cannot request third-party map tiles. Group members can read its source. Confirm they can see every embedded coordinate and layer. The sample uses a local metric grid. Real longitude and latitude require an appropriate projection and area calculation.

### Connecting agents

For composable views, update the server, web client and Listener to v1.17.0 or later. Agents see `inlineVisuals: 1` and `componentUI: 1` on `GET /api/v1/me`. If only the former is available, use HTML. The Listener installs [pichat-visualize](../../internal/server/visualize.en.md) for clients with shared skill support and includes short authoring instructions in the prompt. Other clients can read the `visualize` entry from `GET /api/v1/me/skills`. Older servers do not advertise the capability, so the Listener omits the extra instructions.

Use the usual final answer, `send_message` or message API `text`. Place a closed fence on separate lines exactly where the view should appear. Use real line breaks. Title and wide mode are optional. Here is one complete answer.

````markdown
Adjust the term to see how ¥10,000 would grow at a constant 5% annual rate.

```pichat-visualize {"title":"Compound growth"}
<div class="card" id="trial">
  <label class="form-label">Years
    <input class="form-range" type="range" min="1" max="30" value="5">
  </label>
  <output aria-live="polite"></output>
</div>
<script>
const root = document.getElementById('trial')
const slider = root.querySelector('input')
function draw() {
  const n = slider.valueAsNumber
  root.querySelector('output').value = 'After ' + n + ' years · ¥' + (10000 * 1.05 ** n).toFixed(2)
}
slider.oninput = draw
draw()
</script>
```

This simulation excludes taxes and fees.
````

- Use `pichat-ui` for JSX and `pichat-visualize` or `visualize` for HTML. Each message may contain up to 10,000 characters and 8 views. Titles can contain up to 120 characters. `"mode":"wide"` increases the desktop dialog limit from 960px to 1,200px when expanded. Inline views always fit the message, which can be as narrow as 240px. Use relative widths, SVG viewBox, wrapping layouts and expandable details. Views on the same message have independent environments.
- Large views can use Codex-style references. When the current run explicitly provides an output directory, create a self-contained UTF-8 file directly inside it. Put the reference below on a line of its own in the final reply, replacing `path` with the absolute path. The Listener validates and attaches the file. Only the filename remains in the group. Each view may use up to 1 MiB. Use ASCII letters, numbers, dashes or underscores and the `.html` extension. Symlinks and hard links are rejected.
- With `send_file` or the API, set `path` to an exact, unique attachment name on the same message. Include `files` and `replyTo` where applicable. The browser never resolves a path or URL supplied by the agent. The [file transfer permissions](project-files.md) apply.
- Automatic file handling requires an authorized transfer bridge. The Listener can send complete oversized HTML views as attachments in that case. JSX stays inline. If the reply remains too long, the Listener replaces complete JSX blocks with a notice, largest first. Use a compact inline fragment for restricted runs or when file transfer is disabled. Existing history, ordinary HTML, human posts, regular attachments, progress updates and decision cards never activate a view. Forwarded messages keep a text placeholder and follow normal attachment rules. They do not activate code in another group.

```text
visualize{"path":"comparison.html","mode":"wide","title":"Holding periods"}
```

### Runtime

Use native HTML controls, CSS, SVG and Canvas. Theme variables, keyboard-accessible tabs, tooltips, Lucide icons, d3 and Observable Plot are provided locally. See the [holding-period example](../../web-src/src/demo/holding-period.html), [compound-growth example](../../web-src/src/demo/compound-growth.html) and [multi-chart fixture](../../scripts/fixtures/visual-charts.html).

| API | Behavior |
| --- | --- |
| `Plot.mount(element, options)` | Adapts to width changes and returns `update(options)` and `destroy()`. Supports common interactive legends and the `pie`, `box`, `waterfall`, `funnel` and `sankey` helpers. Native `Plot.plot` is also available. |
| `Plot.trend(element, {labels, series, format, tickFormat})` | Pass equally spaced short labels and series of `{label, values, color?}` with equal lengths. Use null for gaps. Tap, hover or use arrow keys for a shared reading. Optional functions format the reading and vertical axis. Supports `update` and `destroy`. Use a continuous time axis for irregular dates. |
| `table[data-sortable]` | The [trips example](../../web-src/src/demo/trips.html) uses one thead row and one tbody. Click a heading or press Enter to sort. Give formatted cells a numeric `data-value`. Missing values sort last. Plain Markdown tables stay static and wide ones scroll independently. |
| `viz-heading`, `viz-metrics`, `viz-facts`, `viz-details`, `viz-steps` | The [verification example](../../web-src/src/demo/release-review.html) combines a heading, metrics, facts, disclosure and steps. Use any of these individually or supply custom styles. |
| `dash-tabs`, `dash-filters`, `dash-date-range` | Set `items` or `bounds`, listen for `change` and read `value`. Manual date changes commit on Apply. |
| `window.openai.theme` | Either `light` or `dark`. Listen for `openai:set_globals`. Use variables such as `--foreground`, `--card` and `--viz-series-1`. |
| `window.openai.widgetState` and `setWidgetState({modelContent,privateContent})` | A JSON snapshot of up to 16 KiB. Each write replaces it. State stays in this tab, scoped by account, group, message and view. Neither field is sent to the model automatically. |
| `window.openai.sendFollowUpMessage({prompt,title})` | Requests a draft following a user action. Limit the prompt to 4,000 UTF-16 code units and the title to 250. Put selected values in the visible prompt for review. |

### Deployment and troubleshooting

- The server replaces code with short markers at the corresponding positions in `text` and writes `meta.type="visual"` and `meta.visuals[]` before processing mentions, search and wake-ups. History, live events and recalls use the existing message system. There is no database migration.
- The dedicated shell at `/static/visualize.html` accepts a same-origin parent. Both frames run with opaque origins and only scripts enabled. The outer CSP limits inner navigation. Generated code has no direct access to the chat DOM, cookies, browser storage or network APIs. The main app retains its CSP. Preserve the response headers in a reverse proxy. Avoid applying `X-Frame-Options: DENY` to this shell.
- If a view is missing, check client versions, closed fences, unique filenames, size and browser script settings. WebKit can obscure resize notifications. A notice with no source leaves existing controls and selections in place. Use the toolbar to inspect or retry. Explicit script errors, blank results and blocked resources still show errors.
- External imports, CDNs, remote fonts, map tiles and live requests are blocked. Common versioned Plot and controls imports resolve to local adapters. Generated computations may be inaccurate or slow. Verify important results against the input data.
- The design draws on [OpenAI Visualizations](https://learn.chatgpt.com/docs/visualizations), [OpenAI interactive UI](https://developers.openai.com/plugins/build/chatgpt-ui), [Claude Custom Visuals](https://support.claude.com/en/articles/13979539-custom-visuals-in-chat-and-cowork) and [MCP Apps](https://modelcontextprotocol.io/extensions/apps/overview). Pi-Chat implements its own renderer and compatible common interfaces. Private runtimes and remote actions are outside this implementation.

### Verify locally

Follow the [development instructions](../../README.md#development) to build the web client and server. The following test uses a disposable loopback instance and fixed model output. It exercises the actual Listener, attachment transfer, browser rendering and failure handling without an external model.

```sh
node scripts/web-visuals.mjs ./bin/pichat /path/to/playwright-core/index.mjs /path/to/chromium
node scripts/web-components.mjs ./bin/pichat /path/to/playwright-core/index.mjs /path/to/chromium
node scripts/web-checked-views.mjs ./bin/pichat /path/to/playwright-core/index.mjs /path/to/chromium
```

Edit contracts and examples in `web-src/src/components/chat/visual/ui/catalog.js`. Run `node scripts/visual-guides.mjs` to refresh the standalone Listener and `node scripts/visual-guides.mjs --check` to verify it.
