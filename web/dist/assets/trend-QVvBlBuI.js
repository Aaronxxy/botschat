var e=`// A shared cursor reads all series at the same sample. Plot.mount handles
// widths, including the transition from an inline message to full screen.
;(() => {
  'use strict'
  const en = document.documentElement.lang === 'en'
  const number = new Intl.NumberFormat(en ? 'en' : 'zh', {maximumSignificantDigits: 8}).format
  const compact = new Intl.NumberFormat(en ? 'en' : 'zh', {notation:'compact', maximumSignificantDigits:3}).format
  const node = (parent, tag, cls, text) => {
    const el = document.createElement(tag)
    if (cls) el.className = cls
    if (text != null) el.textContent = text
    parent.append(el)
    return el
  }
  const clamp = (value, max) => Math.min(max, Math.max(0, value))

  Plot.trend = function trend(host, initial) {
    host.replaceChildren()
    const chart = node(host, 'div', 'viz-trend')
    const plot = node(chart, 'div')
    const empty = node(chart, 'div', 'viz-trend-empty', en ? 'No values available' : '暂无有效数值')
    const guide = node(chart, 'div', 'viz-trend-guide')
    const tip = node(guide, 'div', 'viz-trend-tip')
    const legend = node(host, 'div', 'viz-trend-key')
    const left = 50, right = 22
    let options, mount, index = 0, last, labels, series, mid
    chart.tabIndex = 0
    chart.setAttribute('role', 'slider')
    chart.setAttribute('aria-valuemin', '0')
    guide.hidden = true
    function select(i, visible = true) {
      index = clamp(i,last)
      const reading = [labels[index]]
      const values = []
      tip.replaceChildren()
      node(tip, 'b', '', labels[index])
      for (const item of series) {
        const v = item.values[index]
        if (v != null) values.push(v)
        const row = node(tip, 'div')
        node(row, 'i').style.background = item.color
        node(row, 'span', '', item.label)
        const value = v == null ? '—' : (options.format || number)(v)
        node(row, 'strong', '', value)
        reading.push(item.label + ' ' + value)
      }
      chart.setAttribute('aria-valuenow', index)
      chart.setAttribute('aria-valuetext', reading.join(', '))
      const ratio = last ? index / last : .5
      guide.style.setProperty('--sample', ratio * 100 + '%')
      const high = d3.mean(values) > mid
      tip.style.top = high ? 'auto' : '2%'
      tip.style.bottom = high ? '2%' : 'auto'
      guide.hidden = !visible
    }
    function point(e) {
      const rect = chart.getBoundingClientRect()
      const next = clamp(Math.round((e.clientX - rect.left - left) * last / Math.max(1,rect.width-left-right)),last)
      if (next !== index || guide.hidden) select(next)
    }
    chart.onpointermove = chart.onpointerdown = point
    chart.onpointerleave = e => { if (e.pointerType === 'mouse') guide.hidden = true }
    chart.onfocus = () => { guide.hidden = false }
    chart.onblur = () => { guide.hidden = true }
    chart.onkeydown = e => {
      const keys = {ArrowLeft:index-1, ArrowRight:index+1, ArrowDown:index-1, ArrowUp:index+1, Home:0, End:last}
      if (Object.hasOwn(keys, e.key)) {
        e.preventDefault()
        select(keys[e.key])
      }
    }
    function update(patch) {
      options = {...options, ...patch}
      labels = options.labels
      if (!Array.isArray(labels) || !labels.length || !Array.isArray(options.series) || !options.series.length)
        throw new TypeError('Plot.trend requires labels and series')
      last = labels.length - 1
      legend.replaceChildren()
      series = options.series.map(({label,values,color}, i) => {
        if (!Array.isArray(values) || values.length !== labels.length || values.some(v => v != null && !Number.isFinite(v)))
          throw new TypeError('Provide a number or null for each label')
        color ||= 'var(--viz-series-' + (i%6+1) + ')'
        const entry = node(legend, 'span')
        node(entry, 'i').style.background = color
        entry.append(String(label))
        return {label,values,color}
      })
      chart.setAttribute('aria-label', options.label || (en ? 'Trend by sample' : '逐点查看趋势'))
      chart.setAttribute('aria-valuemax', last)
      const lo = d3.min(series, s => d3.min(s.values)), hi = d3.max(series, s => d3.max(s.values))
      empty.hidden = lo !== undefined
      mid = (lo + hi) / 2
      const steps = Math.min(last, 3)
      const ticks = steps ? d3.range(steps+1).map(i => Math.round(i*last/steps)) : [0]
      const sameYear = labels.every(s => /^\\d{4}-\\d\\d-\\d\\d$/.test(s) && String(s).slice(0,4) === String(labels[0]).slice(0,4))
      const tickFormat = i => {
        const text = String(labels[i])
        if (sameYear) return text.slice(5)
        const chars = Array.from(text)
        if (chars.reduce((n,c) => n + (c.charCodeAt(0) < 128 ? 1 : 2), 0) <= 6) return text
        return chars.slice(0,2).join('') + '…'
      }
      const spec = {
        height:220, marginLeft:left, marginRight:right, marginBottom:30, marginTop:15,
        style:{background:'transparent', fontSize:'11px', fontFamily:'inherit'},
        x:{label:null, domain:last ? [0,last] : [-1,1], ticks, tickSize:0, tickPadding:10, tickFormat},
        y:{label:null, nice:true, ticks:4, grid:true, tickSize:0, tickPadding:8, tickFormat:options.tickFormat || compact},
        marks:series.flatMap(({values,color}) => {
          const xy = {x:(_,i) => i, y:v => v ?? NaN}
          return [
            Plot.lineY(values, {...xy, stroke:color, strokeWidth:2.4}),
            Plot.dot(values, {...xy, r:last > 35 ? 2 : 3.8, fill:color, stroke:'var(--card)', strokeWidth:1.2}),
          ]
        })
      }
      if (mount) mount.update(spec)
      else mount = Plot.mount(plot,spec)
      select(index, !guide.hidden)
      host.removeAttribute('data-visualize-await-ready')
    }
    update(initial)
    return {update, destroy() { mount.destroy(); host.replaceChildren() }}
  }
})()
`;export{e as default};