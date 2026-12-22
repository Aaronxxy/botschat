var e=`// Optional marks for common Visualize chart fragments. Custom shapes use
// Plot's public render function and D3's geometry; no remote scripts.
;(() => {
  'use strict'
  const en = document.documentElement.lang === 'en'
  const tr = (zh, us) => en ? us : zh
  const color = i => 'var(--viz-series-' + (i % 6 + 1) + ')'
  const read = (row,key,i) => typeof key === 'function' ? key(row,i) : row[key]
  const entries = (data,x = 'name',y = 'value') => Array.isArray(data)
    ? data.map((row,i) => [String(read(row,x,i)),read(row,y,i)])
    : Object.entries(data)
  const finite = v => {
    if (!Number.isFinite(v)) throw new TypeError('Expected a finite number')
    return v
  }
  const amount = v => {
    if (finite(v) < 0) throw new RangeError('Negative amount')
    return v
  }
  const fmt = new Intl.NumberFormat(en ? 'en-US' : 'zh-CN',{maximumFractionDigits:4}).format
  const percent = (n,d) => d ? d3.format('.1%')(n/d) : '—'
  const group = () => d3.create('svg:g').attr('font-size',12).attr('font-family','inherit').attr('fill','currentColor')
  const label = (g,str,x,y,align='start',limit=Infinity) => {
    const text = g.append('text').attr('x',x).attr('y',y).attr('dy','.35em').attr('text-anchor',align)
    const max = Math.max(2,Math.floor(limit / (/[^\\u0000-\\u007f]/.test(str) ? 12 : 7)))
    const chars = Array.from(String(str))
    text.text(chars.length > max ? chars.slice(0,max-1).join('') + '…' : str)
    return text
  }
  const tip = (mark,text) => mark.attr('data-tooltip',text).attr('aria-label',text).attr('role','img')
  const custom = (height,render) => {
    const draw = (_,scales,channels,dims) => {
      const {width,height,marginLeft:l,marginRight:r,marginTop:t,marginBottom:b} = dims
      const g = group().attr('transform','translate(' + l + ',' + t + ')')
      render(g,Math.max(1,width-l-r),Math.max(1,height-t-b),scales)
      return g.node()
    }
    draw.visualDefaults = {height,margin:6}
    return draw
  }

  Plot.pie = (data,o={}) => {
    const rows = d3.rollups(entries(data,o.category,o.value),v => d3.sum(v,d=>amount(d[1])),d=>d[0])
    const names = rows.map(d=>d[0]), format = o.format || fmt
    const inner = o.innerRadius ?? .64, start = o.startAngle ?? 90, sweep = o.sweep ?? -360
    if (inner < 0 || inner >= 1 || !sweep || Math.abs(sweep)>360 || !rows.some(d=>d[1]>0)) throw new RangeError('Invalid pie')
    const palette = o.palette || rows.map((_,i)=>color(i))
    function make(hidden) {
      const chosen = rows.filter(d=>!hidden.has(d[0]))
      const total = d3.sum(chosen,d=>d[1])
      const mark = custom(Math.max(274,142+rows.length*21),(g,w,h,scales) => {
        if (!total) return
        const side = w >= 390
        const maxW = side ? w*.56 : w
        const maxH = side ? h : h-chosen.length*21-12
        const r = Math.max(1, Math.min(maxW,maxH)/2-3)
        const arc = d3.arc().innerRadius(r*inner).outerRadius(r)
        const slices = d3.pie().value(d=>d[1]).sort(null)
          .startAngle((90-start)*Math.PI/180).endAngle((90-start-sweep)*Math.PI/180)(chosen)
        const x = maxW/2, y = maxH/2
        const chart = g.append('g').attr('transform','translate('+x+','+y+')')
        if (inner) label(chart,o.center ?? format(total),0,0,'middle',r*inner*2).attr('font-size',16).attr('font-weight',600)
        slices.forEach((slice,i)=>{
          const [name,n] = slice.data, paint = scales.color?.(name) || palette[names.indexOf(name)%palette.length]
          const desc = name + ' · ' + format(n) + ' · ' + percent(n,total)
          tip(chart.append('path').attr('d',arc(slice)).attr('fill',paint),desc)
          const lx = side ? maxW+10 : 5, ly = (side ? (h-(chosen.length-1)*21)/2 : maxH+19)+i*21
          const key = tip(g.append('g'),desc)
          key.append('rect').attr('x',lx).attr('y',ly-5).attr('width',10).attr('height',10).attr('rx',2).attr('fill',paint)
          label(key,name,lx+16,ly,'start',w-lx-80)
          label(key,percent(n,total),w-4,ly,'end')
        })
      })
      mark.visualDefaults.color = {domain:names,range:palette,legend:undefined}
      mark.visualSeries = {values:names,visible:make}
      return mark
    }
    return make(new Set())
  }

  Plot.funnel = (data,o={}) => {
    const rows = entries(data,o.category,o.value)
    const max = d3.max(rows,d=>d[1] == null ? undefined : amount(d[1]))
    if (max === undefined) throw new Error('No measured stage')
    const first = rows.find(d=>d[1] != null)[1]
    return custom(Math.max(100,rows.length*48+16),(g,w,h)=>{
      const step = h/rows.length, center = w/2, usable = w-Math.min(210,w*.57)
      rows.forEach(([name,n],i)=>{
        const y = step*(i+.5)
        label(g,name,0,y,'start',(w-usable)/2-5)
        label(g,n == null ? '—' : fmt(n),w,y,'end',(w-usable)/2-5)
        if (n == null) return
        const prev = rows[i-1]?.[1], width = usable*n/(max||1)
        let detail = name + ' · ' + fmt(n) + ' · ' + percent(n,first)
        if (prev != null) detail += tr(' · 上一步转化率 ',' · Conversion ') + percent(n,prev) + ' (' + (n>prev?'+':'') + fmt(n-prev) + ')'
        const bar = tip(g.append('rect'),detail)
        bar.attr('x',center-width/2).attr('width',width).attr('y',y-step*.4).attr('height',step*.8)
          .attr('rx',3).attr('fill',color(0)).attr('opacity',1-i/rows.length*.5)
      })
    })
  }

  Plot.sankey = (data,o={}) => {
    const stages = o.stages || ['source','target']
    if (stages.length < 2 || new Set(stages).size !== stages.length) throw new Error('Use distinct flow stages')
    const matrix = !Array.isArray(data)
    const rows = matrix ? Object.entries(data.series).flatMap(([source,counts]) =>
      data.labels.map((target,i) => ({source,target,value:counts[i]}))) : data
    const layers = stages.map(()=>new Map())
    let total = 0
    rows.forEach((row,i)=>{
      const n = amount(read(row,o.value || 'value',i))
      if (!n) return
      total += n
      let prev
      stages.forEach((key,j)=>{
        const value = read(row,key,i)
        if (value == null || value==='') throw new Error('Missing flow label')
        const name = String(value), layer = layers[j]
        if (!layer.has(name)) layer.set(name,{name,n:0,targets:new Map(),paint:color(layer.size)})
        const node = layer.get(name)
        node.n += n
        if (prev) prev.targets.set(node,(prev.targets.get(node)||0)+n)
        prev = node
      })
    })
    if (!total) throw new Error('No positive flows')
    const count = d3.max(layers,d=>d.size)
    const ribbon = o.linkStyle === 'ribbon' || (matrix && !o.linkStyle)
    return custom(Math.max(220,count*48+22),(g,w,h)=>{
      const gap = Math.min(20,h/(count*2)), unit = (h-(count-1)*gap)/total
      const step = Math.max(1,(w-10)/(layers.length-1))
      layers.forEach((layer,i)=>{
        let y = (count-layer.size)*gap/2
        for (const node of layer.values()) {
          Object.assign(node,{x:step*i,y,inY:y,outY:y})
          y += node.n*unit+gap
        }
      })
      for (const layer of layers) for (const node of layer.values()) {
        for (const [next,n] of node.targets) {
          const x = node.x+10, right = next.x, mid = (x+right)/2, dy = n*unit
          const y = node.outY+(ribbon?0:dy/2), end = next.inY+(ribbon?0:dy/2)
          let path = 'M'+x+','+y+'C'+[mid,y,mid,end,right,end]
          if (ribbon) path += 'v'+dy+'C'+[mid,end+dy,mid,y+dy,x,y+dy]+'Z'
          const edge = g.append('path').attr('d',path).attr('opacity',.34)
          if (ribbon) edge.attr('fill',node.paint)
          else edge.attr('fill','none').attr('stroke',node.paint).attr('stroke-width',dy)
          tip(edge,node.name+' → '+next.name+' · '+fmt(n)+' · '+percent(n,node.n))
          node.outY += dy
          next.inY += dy
        }
      }
      layers.forEach((layer,i)=>{
        for (const node of layer.values()) {
          const y = node.y, size = node.n*unit
          const wrap = tip(g.append('g'),node.name+' · '+fmt(node.n)+' · '+percent(node.n,total))
          wrap.append('rect').attr('x',node.x).attr('y',y).attr('height',size).attr('width',10).attr('rx',2).attr('fill',node.paint)
          const right = i===layers.length-1
          const text = node.name + (step>200 ? ' ' + fmt(node.n) : '')
          label(wrap,text,node.x+(right?-6:16),Math.min(h-7,Math.max(7,y+size/2)),right?'end':'start',step*.5-12)
        }
      })
    })
  }

  Plot.box = (data,o={}) => {
    const {x='name',y,whiskers='tukey',color:paint=color(0),label:axis,tip:inspect=true,title,...style} = o
    const stats = [], outliers = []
    if (Array.isArray(data) && !y) {
      for (const [i,d] of data.entries()) {
        const values = [d.minimum,d.lowerQuartile,d.median,d.upperQuartile,d.maximum].map(finite)
        if (values.some((v,j)=>j && v < values[j-1])) throw new Error('Invalid quartiles')
        stats.push({...d,name:String(read(d,x,i))})
      }
    } else {
      const sets = Array.isArray(data)
        ? d3.rollups(entries(data,x,y), rows=>rows.map(r=>r[1]),r=>r[0]) : Object.entries(data)
      for (const [name,raw] of sets) {
        const nums = raw.map(finite).sort(d3.ascending)
        if (!nums.length) continue
        const q = p => d3.quantileSorted(nums,p)
        const [lowerQuartile,median,upperQuartile] = [.25,.5,.75].map(q)
        const fence = 1.5*(upperQuartile-lowerQuartile)
        let minimum = nums[0], maximum = nums.at(-1)
        if (whiskers === 'tukey') {
          minimum = nums.find(n=>n >= lowerQuartile-fence)
          maximum = nums.findLast(n=>n <= upperQuartile+fence)
        } else if (whiskers?.percentiles) {
          const [low,high] = whiskers.percentiles
          if (!(low >= 0 && low <= 25 && high >= 75 && high <= 100)) throw new Error('Invalid whiskers')
          minimum = q(low/100)
          maximum = q(high/100)
        }
        for (const n of nums) if (n < minimum || n > maximum) outliers.push({name,n})
        stats.push({name,minimum,lowerQuartile,median,upperQuartile,maximum})
      }
    }
    const desc = d => d.name + '\\n' + tr('中位数 ','Median ') + fmt(d.median) + '\\n' +
      tr('四分位数 ','Quartiles ') + fmt(d.lowerQuartile) + ' – ' + fmt(d.upperQuartile) + '\\n' +
      tr('须线 ','Whiskers ') + fmt(d.minimum) + ' – ' + fmt(d.maximum)
    const base = {x:'name',stroke:paint}
    const body = Plot.barY(stats,{...base,y1:'lowerQuartile',y2:'upperQuartile',fill:paint,fillOpacity:.18,
      tip:inspect,title:title??desc,...style})
    body.visualDefaults = {y:{label:axis??null},x:{label:null,domain:stats.map(d=>d.name)}}
    return Plot.marks(Plot.ruleX(stats,{...base,y1:'minimum',y2:'maximum'}),body,
      ['minimum','maximum','median'].map(k => Plot.tickY(stats,{...base,y:k,strokeWidth:k==='median'?2:1})),
      Plot.dot(outliers,{...base,y:'n',r:3,tip:inspect}))
  }

  Plot.waterfall = (data,o={}) => {
    const {x,y,beginning=0,ending,focus,tip:inspect=true,title,...style} = o
    let total = finite(beginning)
    const first = tr('期初','Beginning'), last = tr('期末','Ending')
    const rows = [{name:first,from:0,to:total,delta:total,paint:color(0)}]
    for (const [name,delta] of entries(data,x,y)) {
      const from = total
      total += finite(delta)
      rows.push({name,from,to:total,delta,paint:delta<0?'var(--red)':'var(--green)'})
    }
    total = finite(ending ?? total)
    rows.push({name:last,from:0,to:total,delta:total,paint:color(0)})
    const domain = rows.map(d=>d.name)
    if (new Set(domain).size !== domain.length) throw new Error('Waterfall labels must be unique')
    const [lo,hi] = d3.extent(rows,d=>d.to)
    const crop = lo*hi>0 && hi>lo && (focus ?? (hi-lo < .25*Math.max(Math.abs(lo),Math.abs(hi))))
    const pad = (hi-lo)*.12
    const start = crop ? (lo>0 ? Math.max(0,lo-pad) : Math.min(0,hi+pad)) : 0
    rows[0].from = rows.at(-1).from = start
    const bars = Plot.barY(rows,{x:'name',y1:'from',y2:'to',fill:'paint',tip:inspect,
      title:title??(d => d.name + ' · ' + fmt(d.delta) + (d.name===first || d.name===last ? '' : ' → ' + fmt(d.to))),...style})
    bars.visualDefaults = {x:{domain,label:null},y:{label:null},color:{type:'identity'},
      ariaDescription:crop ? tr('纵轴省略零点','Vertical scale excludes zero') : undefined}
    return bars
  }
})()
`;export{e as default};