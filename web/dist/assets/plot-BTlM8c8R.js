var e=`// Browser-only adapter for the locally bundled Observable Plot UMD build.
// A mount owns its host. Controls outside the host survive redraws.
;(() => {
  'use strict'
  const colors = Array.from({length:6}, (_,i) => 'var(--viz-series-' + (i+1) + ')')
  const categorical = v => typeof v === 'string' || typeof v === 'boolean'

  function series(mark) {
    if (mark?.visualSeries) return mark.visualSeries
    if (!Array.isArray(mark?.data)) return
    // Avoid changing the indexing of parallel arrays or transformed scales.
    const accessor = mark.channels?.fill?.value ?? mark.channels?.stroke?.value
    if (typeof accessor !== 'string' && typeof accessor !== 'function') return
    const values = Plot.valueof(mark.data, accessor)
    if (!values?.length || !values.every(categorical)) return
    return {
      values,
      visible: hidden => Object.assign(Object.create(mark), {
        data:mark.data.filter((_,i) => !hidden.has(values[i])),
      }),
    }
  }

  function prepare(options) {
    const marks = (options.marks || []).flat(Infinity).filter(Boolean)
    const defaults = Object.assign({}, ...marks.map(m => m.visualDefaults))
    const rows = marks.map(series)
    const names = new Set()
    for (const row of rows) if (row) for (const v of row.values) names.add(v)
    const color = { ...defaults.color, ...options.color }
    const domain = Array.from(color.domain || names)
    const discrete = names.size && domain.every(categorical) && !color.scheme &&
      (!color.type || ['ordinal','categorical'].includes(color.type))
    const interactive = discrete && color.legend !== false && domain.length > 1 &&
      (options.toggleSeries ?? (domain.length >= 6 && color.legend))
    if (discrete) {
      color.domain = domain
      color.range ||= colors
    }
    if (interactive) color.legend = false
    const plot = { ...defaults, ...options, color, marks }
    delete plot.toggleSeries
    return { plot, rows, domain, interactive }
  }

  Plot.mount = function mount(host, initial) {
    if (!host || !host.replaceChildren) throw new TypeError('Plot.mount requires an element')
    let options = initial, width = 0, scheduled = 0, prepared = prepare(options)
    let hidden = new Set()
    const draw = (focusIndex = -1) => {
      width = host.clientWidth
      const { plot, rows, domain, interactive } = prepared
      const marks = interactive && hidden.size
        ? plot.marks.map((mark,i) => rows[i] ? rows[i].visible(hidden) : mark)
        : plot.marks
      const chart = Plot.plot({ width:Math.max(100,width), ...plot, marks })
      if (interactive) {
        const legend = document.createElement('div')
        legend.className = 'viz-row viz-legend'
        const scale = chart.scale?.('color')
        domain.forEach((name,i) => {
          const button = document.createElement('button')
          button.className = 'btn btn-ghost'
          button.type = 'button'
          button.setAttribute('aria-pressed', String(!hidden.has(name)))
          const swatch = document.createElement('span')
          swatch.style.background = scale?.apply(name) || plot.color.range[i % plot.color.range.length]
          button.append(swatch, String(name))
          button.onclick = e => {
            if (e.shiftKey && domain.length > 2) {
              hidden = hidden.size === domain.length-1 && !hidden.has(name)
                ? new Set() : new Set(domain.filter(v => v !== name))
            } else if (hidden.has(name)) hidden.delete(name)
            else if (hidden.size < domain.length - 1) hidden.add(name)
            draw(i)
          }
          legend.append(button)
        })
        host.replaceChildren(legend,chart)
        legend.children[focusIndex]?.focus({preventScroll:true})
      } else host.replaceChildren(chart)
      host.removeAttribute('data-visualize-await-ready')
    }
    const watch = new ResizeObserver(() => {
      if (width !== host.clientWidth && !scheduled) scheduled = requestAnimationFrame(() => {
        scheduled = 0
        if (host.clientWidth && width !== host.clientWidth) draw()
      })
    })
    watch.observe(host)
    draw()
    return {
      update(patch) {
        options = { ...options, ...patch }
        prepared = prepare(options)
        hidden = new Set(prepared.domain.filter(v => hidden.has(v)))
        if (hidden.size === prepared.domain.length) hidden.clear()
        draw()
      },
      destroy() {
        watch.disconnect()
        cancelAnimationFrame(scheduled)
        host.replaceChildren()
      },
    }
  }
})()
`;export{e as default};