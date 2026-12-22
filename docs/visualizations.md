# 在聊天中使用交互视图

[English](en/visualizations.md) · [返回首页](../README.zh-CN.md)

可以直接问研究助手“帮我比较持有 5、10、20、40 天的扣费前后收益，用我上传的表，点选一个周期后显示和其他周期的差距”。Agent 会根据问题决定是否画图。需要指定交互形式时，在输入框键入 `@Visualize` 并选中建议，或点加号菜单里的 **Visualize**。群聊里照常 @ 一位真实的 Agent 或回复它，私聊直接提问。这个标签只影响本次回答的形式。

### 怎么体验

- 试用静态演示时，点顶部的 **体验交互视图**。第一张图可以调年数和费率。第二张可以切换扣费口径、点选持有期、展开原始数据和准备追问。示例都是模拟数据。
- 滑动、筛选和图例切换直接在当前浏览器计算，不需要等待模型。数据是回答时的快照。需要重新取数或运行回测时，另行发消息。
- 工具栏支持展开、查看和复制源码、重置。展开和返回复用同一视图，按 Esc 可退出大图。组件主动保存的选择可以在同一标签页刷新后恢复。重置只影响自己的这一个视图。
- 追问按钮先显示待确认的文字。点 **填入输入框** 后，可以修改问题和 @ 对象，再手动发送。已有草稿、正在回复的消息和附件都会保留。组件不能直接发消息、派工、审批、读文件或调用工具。
- 在 **我的账号 → 交互视图** 关闭自动运行后，可先查看源码，再点 **运行此视图**。此偏好按账号保存在当前浏览器。不要在生成的表单里输入密码、密钥或其他敏感信息。

### 接入 Agent

同步更新服务端、网页和 Listener。服务端在 Agent 的 `GET /api/v1/me` 返回 `inlineVisuals: 1`。Listener 会为支持共享技能的客户端同步 [pichat-visualize](../internal/server/visualize.md)，并在运行提示中说明短片段格式。手动接入的客户端可以读 `GET /api/v1/me/skills` 中名为 `visualize` 的条目。旧服务端缺少能力标记时，Listener 不会增加这段提示。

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

- `pichat-visualize` 和 `visualize` 两种围栏都可用。每条消息最多 10,000 个字符和 8 个视图。标题最多 120 个字符。常规宽度上限 736px，多面板可加 `"mode":"wide"`，上限 1,024px。按实际容器宽度排版。一个回答内的多个视图彼此隔离。
- 大视图可使用 Codex 风格的引用。若运行提示明确给出本轮专用目录，在其中生成自包含的 UTF-8 文件，最终回答里把下面的引用单独放一行，`path` 替换为该文件的绝对路径。Listener 校验并附上文件，发到群里的引用只保留文件名。每个文件最多 1 MiB，只收该目录直接下的普通文件，文件名使用英文字母、数字、连字符或下划线，扩展名 `.html`。拒绝符号链接和硬链接。
- 使用 `send_file` 或 API 时，将引用里的 `path` 设为同一条消息里唯一匹配的附件名，随原消息携带 `files` 和需要的 `replyTo`。不会按 URL 或任意本机路径取文件。原有[文件与授权规则](project-files.md)继续适用。
- 仅在本轮允许传文件时，Listener 才会自动附上专用目录中的文件，或把过长回答里的完整视图转为附件。受限运行、关闭文件传输等情况下，请使用短片段。服务端不会回溯执行旧消息。普通 HTML、人的消息、引用、普通附件、进展和审批卡都不会自动变成交互视图。转发保留文字占位和原有附件规则，不会在目标群自动执行组件。

```text
visualize{"path":"comparison.html","mode":"wide","title":"持有期对比"}
```

### 组件运行环境

优先使用原生 HTML 控件、CSS、SVG 和 Canvas。随应用提供明暗配色、键盘可用的标签页、提示气泡、Lucide 图标、d3 和 Observable Plot。无需联网或安装图表服务。参考[持有期示例](../web-src/src/demo/holding-period.html)、[复利示例](../web-src/src/demo/compound-growth.html)和[多图测试样例](../scripts/fixtures/visual-charts.html)。

| 接口 | 用法 |
| --- | --- |
| `Plot.mount(element, options)` | 随宽度重绘，返回 `update(options)` 和 `destroy()`。支持常用图例切换和 `pie`、`box`、`waterfall`、`funnel`、`sankey` 扩展，也可直接用 `Plot.plot`。 |
| `dash-tabs`、`dash-filters`、`dash-date-range` | 用 `items` 或 `bounds` 设置选项，监听 `change`，从 `value` 取值。手动日期按“应用”提交。 |
| `window.openai.theme` | `light` 或 `dark`。可监听 `openai:set_globals`。样式使用 `--foreground`、`--card`、`--viz-series-1` 等变量。 |
| `window.openai.widgetState`、`setWidgetState({modelContent,privateContent})` | 最多 16 KiB 的 JSON，每次整份替换。按账号、群、消息和视图隔离在当前标签页。两部分都不会自动传给模型。 |
| `window.openai.sendFollowUpMessage({prompt,title})` | 仅在用户交互后请求追问草稿。正文最多 4,000 个 UTF-16 代码单元，标题最多 250 个。把选中的参数写进正文，供用户查看。 |

### 部署与排障

- 正常消息的 `text` 只保留原位置的短标记。服务端生成 `meta.type="visual"` 和 `meta.visuals[]`，先分离代码再处理提醒、搜索和唤醒。历史、实时推送和撤回沿用原消息机制，无需数据库迁移。
- 专用的 `/static/visualize.html` 只能由同源页面嵌入。外层和内层 iframe 均只允许脚本，使用不透明源。外层的 CSP 限制内层导航，组件无法直接访问聊天 DOM、Cookie、存储或网络 API。主网页的 CSP 保持不变。反向代理请保留响应头，不要给此路径额外设置 `X-Frame-Options: DENY`。
- 缺图时检查版本、围栏是否闭合、附件重名或过大、浏览器是否禁用了脚本。加载失败可重试或查看源码。外部 import、CDN、远程字体、地图瓦片及动态联网均不可用。常见版本化 Plot 和 controls 导入会在本地适配。生成代码仍可能出现计算错误、耗时或无响应，重要结论要核对原始数据。
- 这套实现参考 [OpenAI Visualizations](https://learn.chatgpt.com/docs/visualizations)、[OpenAI 交互界面](https://developers.openai.com/plugins/build/chatgpt-ui)、[Claude Custom Visuals](https://support.claude.com/en/articles/13979539-custom-visuals-in-chat-and-cowork) 和 [MCP Apps](https://modelcontextprotocol.io/extensions/apps/overview)。Pi-Chat 独立实现了消息内渲染与常用接口，未接入这些产品的私有运行环境或远程操作协议。

### 本地验证

先按 [开发说明](../README.zh-CN.md#开发)构建网页和服务端。以下检查在临时本机实例运行，用固定模型输出覆盖 Listener、附件传输、浏览器渲染和安全降级，不调用外部模型。

```sh
node scripts/web-visuals.mjs ./bin/pichat /path/to/playwright-core/index.mjs /path/to/chromium
```
