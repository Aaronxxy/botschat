import { getLang } from '@/lib/t'
import { validSnapshot } from '@/lib/visuals'
import styles from './base.css?raw'
import runtime from './runtime.js?raw'

// These imports return text, not executable dependencies of the chat page.
// Only fetch same-origin, build-pinned packages, never a URL from the model.
const plot = () => import('../../../../node_modules/@observablehq/plot/dist/plot.umd.min.js?raw')
const mount = () => import('./plot.js?raw')
const chartMarks = () => import('./charts.js?raw')
const trend = () => import('./trend.js?raw')
const d3 = () => import('../../../../node_modules/d3/dist/d3.min.js?raw')
const icons = () => import('../../../../node_modules/lucide/dist/umd/lucide.min.js?raw')
const controls = () => import('./controls.js?raw')

const script = (js: string) => '<script>' + js.replace(/<\/script/gi, '<\\/script') + '\n</script>'

export async function visualDocument(source: string, saved: string | null, jsx = false, checked = false): Promise<string> {
  const state = validSnapshot(saved) ? saved.replaceAll('<', '\\u003c') : 'null'
  const head = '<!doctype html><html lang="' + getLang() + '"><head><meta charset="utf-8">' +
    '<meta name="referrer" content="no-referrer"><meta name="viewport" content="width=device-width,initial-scale=1">' +
    '<style>' + styles + '</style><script type="application/json" id="visual-settings">' + state + '</script>'
  if (jsx) {
    const [ui, css] = await Promise.all([import('virtual:pichat-ui'), import('./ui/theme.css?raw')])
    // Prevent end tags, HTML comments and strings in JSX from becoming
    // elements in the document before the isolated compiler has started.
    const input = JSON.stringify(source).replaceAll('<', '\\u003c')
    return head + '<style>' + css.default + '</style>' + script(runtime) +
      '</head><body><div id="ui-root"></div><script type="application/json" id="ui-source"' + (checked ? ' data-checked' : '') + '>' +
      input + '</script>' + script(ui.default) + '</body></html>'
  }
  const usePlot = /\bPlot\s*\.|\bimport\s+\*\s+as\s+Plot\b/.test(source)
  const libraries = await Promise.all([
    usePlot || /\bd3\s*\./.test(source) ? d3() : null,
    usePlot ? plot() : null,
    usePlot ? mount() : null,
    /\bPlot\s*\.\s*(?:waterfall|funnel|box|pie|sankey)\b/.test(source) ? chartMarks() : null,
    /\bPlot\s*\.\s*trend\b/.test(source) ? trend() : null,
    /\bdata-lucide\b|\blucide\s*\./.test(source) ? icons() : null,
    /<dash-(?:filters|date-range|tabs)\b|\bdata-sortable\b|\/controls\.js/i.test(source) ? controls() : null,
  ])
  // Resolve Codex's common Plot import locally. All other remote imports
  // remain subject to the frame's no-network policy.
  const html = source
    .replace(/(<script\b[^>]*>|^|;)[ \t]*import\s+\*\s+as\s+Plot\s+from\s+["']https:\/\/persistent\.oaistatic\.com\/plugins\/visualize\/charts\/\d+\.\d+\.\d+\/plot\.js["'][ \t]*;?/gim, '$1')
    .replace(/(<script\b[^>]*>|^|;)[ \t]*import\s*["']https:\/\/persistent\.oaistatic\.com\/plugins\/visualize\/charts\/\d+\.\d+\.\d+\/controls\.js["'][ \t]*;?/gim, '$1')
  return head +
    libraries.map(lib => lib ? script(lib.default) : '').join('') + script(runtime) +
    '</head><body>' + html + '</body></html>'
}
