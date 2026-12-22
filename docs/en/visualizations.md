# Interactive views in chat

**English** · [简体中文](../visualizations.md) · [Home](../../README.md)

Ask your research agent to compare gross and net returns over 5, 10, 20 and 40 days using an attached table. Ask it to show the gap when you select a period. The agent can choose an interactive answer on its own. To request one explicitly, type `@Visualize` and select the suggestion or choose **Visualize** in the plus menu. In a group, also mention the actual agent or reply to it. In a direct conversation just ask. The tag expresses a preference for this answer only.

### Try it

- In the static demo, select **Try interactive examples**. The first example has term and cost sliders. The second lets you compare gross and net returns, select a period, inspect the underlying numbers and prepare a follow-up. Both examples use simulated data.
- Calculations, filtering and series visibility changes run in your browser. Values reflect the data available when the agent answered. To retrieve new data or rerun a backtest, send a separate message.
- Use the toolbar to expand a view, see and copy its source or reset it. Expansion keeps the same running view. Press Esc to return. If the view saves its settings, reloading the tab restores them. Reset affects only your copy of that view.
- A follow-up button offers a draft. Choose **Insert into composer**, check the text and mentions, then send it yourself. Existing drafts, replies and attachments are protected. The view cannot post, assign work, approve decisions, read files or call tools.
- To inspect code before running it, turn off **Run interactive views automatically** under **My account → Interactive view**. Choose **Run this view** for individual items. The preference applies to your account in this browser. Never enter secrets into generated controls.

### Connecting agents

Update the server, web client and Listener together. Agents see `inlineVisuals: 1` on `GET /api/v1/me`. The Listener installs [pichat-visualize](../../internal/server/visualize.en.md) for clients with shared skill support and includes short authoring instructions in the prompt. Other clients can read the `visualize` entry from `GET /api/v1/me/skills`. Older servers do not advertise the capability, so the Listener omits the extra instructions.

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

- The two fence names are `pichat-visualize` and `visualize`. Each message may contain up to 10,000 characters and 8 views. Titles can contain up to 120 characters. Regular views use up to 736px. Add `"mode":"wide"` for panels up to 1,024px. Use the actual container width when drawing. Views on the same message have independent environments.
- Large views can use Codex-style references. When the current run explicitly provides an output directory, create a self-contained UTF-8 file directly inside it. Put the reference below on a line of its own in the final reply, replacing `path` with the absolute path. The Listener validates and attaches the file. Only the filename remains in the group. Each view may use up to 1 MiB. Use ASCII letters, numbers, dashes or underscores and the `.html` extension. Symlinks and hard links are rejected.
- With `send_file` or the API, set `path` to an exact, unique attachment name on the same message. Include `files` and `replyTo` where applicable. The browser never resolves a path or URL supplied by the agent. The [file transfer permissions](project-files.md) apply.
- Automatic file handling requires an authorized transfer bridge. The Listener can also send complete oversized inline views as attachments in that case. Use a compact inline fragment for restricted runs or when file transfer is disabled. Existing history, ordinary HTML, human posts, regular attachments, progress updates and decision cards never activate a view. Forwarded messages keep a text placeholder and follow normal attachment rules. They do not activate code in another group.

```text
visualize{"path":"comparison.html","mode":"wide","title":"Holding periods"}
```

### Runtime

Use native HTML controls, CSS, SVG and Canvas. Theme variables, keyboard-accessible tabs, tooltips, Lucide icons, d3 and Observable Plot are provided locally. See the [holding-period example](../../web-src/src/demo/holding-period.html), [compound-growth example](../../web-src/src/demo/compound-growth.html) and [multi-chart fixture](../../scripts/fixtures/visual-charts.html).

| API | Behavior |
| --- | --- |
| `Plot.mount(element, options)` | Adapts to width changes and returns `update(options)` and `destroy()`. Supports common interactive legends and the `pie`, `box`, `waterfall`, `funnel` and `sankey` helpers. Native `Plot.plot` is also available. |
| `dash-tabs`, `dash-filters`, `dash-date-range` | Set `items` or `bounds`, listen for `change` and read `value`. Manual date changes commit on Apply. |
| `window.openai.theme` | Either `light` or `dark`. Listen for `openai:set_globals`. Use variables such as `--foreground`, `--card` and `--viz-series-1`. |
| `window.openai.widgetState` and `setWidgetState({modelContent,privateContent})` | A JSON snapshot of up to 16 KiB. Each write replaces it. State stays in this tab, scoped by account, group, message and view. Neither field is sent to the model automatically. |
| `window.openai.sendFollowUpMessage({prompt,title})` | Requests a draft following a user action. Limit the prompt to 4,000 UTF-16 code units and the title to 250. Put selected values in the visible prompt for review. |

### Deployment and troubleshooting

- The server replaces code with short markers at the corresponding positions in `text` and writes `meta.type="visual"` and `meta.visuals[]` before processing mentions, search and wake-ups. History, live events and recalls use the existing message system. There is no database migration.
- The dedicated shell at `/static/visualize.html` accepts a same-origin parent. Both frames run with opaque origins and only scripts enabled. The outer CSP limits inner navigation. Generated code has no direct access to the chat DOM, cookies, browser storage or network APIs. The main app retains its CSP. Preserve the response headers in a reverse proxy. Avoid applying `X-Frame-Options: DENY` to this shell.
- If a view is missing, check client versions, closed fences, unique filenames, size and browser script settings. Retry a failed view or inspect its source. External imports, CDNs, remote fonts, map tiles and live requests are blocked. Common versioned Plot and controls imports resolve to local adapters. Generated computations may be inaccurate or slow. Verify important results against the input data.
- The design draws on [OpenAI Visualizations](https://learn.chatgpt.com/docs/visualizations), [OpenAI interactive UI](https://developers.openai.com/plugins/build/chatgpt-ui), [Claude Custom Visuals](https://support.claude.com/en/articles/13979539-custom-visuals-in-chat-and-cowork) and [MCP Apps](https://modelcontextprotocol.io/extensions/apps/overview). Pi-Chat implements its own renderer and compatible common interfaces. Private runtimes and remote actions are outside this implementation.

### Verify locally

Follow the [development instructions](../../README.md#development) to build the web client and server. The following test uses a disposable loopback instance and fixed model output. It exercises the actual Listener, attachment transfer, browser rendering and failure handling without an external model.

```sh
node scripts/web-visuals.mjs ./bin/pichat /path/to/playwright-core/index.mjs /path/to/chromium
```
