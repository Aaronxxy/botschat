var e=`// Optional controls for self-contained chart fragments. Property assignments
// are silent. Each committed user choice fires one bubbling change event.
;(() => {
  'use strict'
  const en = document.documentElement.lang === 'en'
  const el = (tag, cls, label) => {
    const node = document.createElement(tag)
    node.className = cls
    if (label != null) node.textContent = String(label)
    return node
  }
  const notify = node => node.dispatchEvent(new Event('change', { bubbles: true }))

  class Tabs extends HTMLElement {
    #items = []
    #value
    connectedCallback() {
      this.setAttribute('role', 'tablist')
      this.classList.add('nav', 'nav-pills')
    }
    get items() { return this.#items }
    set items(rows) {
      this.#items = rows
      this.replaceChildren(...rows.map(item => {
        const button = el('button', 'nav-link', item.label)
        button.type = 'button'
        button.disabled = !!item.disabled
        button.setAttribute('role', 'tab')
        button.onclick = () => {
          if (this.#value === item.value) return
          this.value = item.value
          notify(this)
        }
        return button
      }))
      this.value = this.#value
    }
    get value() { return this.#value }
    set value(v) {
      const available = this.#items.filter(item => !item.disabled)
      this.#value = available.find(item => item.value === v)?.value ?? available[0]?.value
      for (const [i, button] of [...this.children].entries()) {
        const active = this.#items[i].value === this.#value
        button.classList.toggle('active', active)
        button.setAttribute('aria-selected', String(active))
        button.tabIndex = active ? 0 : -1
      }
    }
  }

  class Filters extends HTMLElement {
    #items = []
    #value = {}
    get items() { return this.#items }
    set items(rows) {
      this.#items = rows
      this.replaceChildren(...rows.map(item => {
        const label = el('label', 'dashboard-dropdown', item.label)
        const select = el('select', 'form-select')
        select.add(new Option(en ? 'All' : '全部', ''))
        item.options.forEach((opt, i) => select.add(new Option(opt.label, String(i))))
        select.onchange = e => {
          e.stopPropagation()
          const next = { ...this.#value }
          if (!select.selectedIndex) delete next[item.id]
          else Object.defineProperty(next, item.id, { value:item.options[select.selectedIndex-1].value, enumerable:true })
          this.value = next
          notify(this)
        }
        label.append(select)
        return label
      }))
      this.value = this.#value
    }
    get value() { return { ...this.#value } }
    set value(v) {
      const entries = []
      const inputs = this.querySelectorAll('select')
      this.#items.forEach(({ id, options }, i) => {
        const index = options.findIndex(opt => opt.value === v?.[id])
        inputs[i].selectedIndex = index + 1
        if (index >= 0) entries.push([id, options[index].value])
      })
      this.#value = Object.fromEntries(entries)
    }
  }

  const iso = timestamp => new Date(timestamp).toISOString().slice(0,10)
  const validDay = date => typeof date === 'string' && /^\\d{4}-\\d\\d-\\d\\d$/.test(date) &&
    Number.isFinite(Date.parse(date)) && iso(Date.parse(date)) === date
  const validRange = v => validDay(v?.start) && validDay(v?.end) && v.start <= v.end
  class Dates extends HTMLElement {
    #bounds
    #value
    #preset
    #select = el('select', 'form-select')
    #start = el('input', 'form-control')
    #end = el('input', 'form-control')
    #apply = el('button', 'btn btn-primary', en ? 'Apply' : '应用')
    connectedCallback() {
      if (this.#select.parentNode) return
      const select = this.#select
      select.setAttribute('aria-label', en ? 'Date range' : '日期范围')
      for (const days of [7,14,30,90]) select.add(new Option(en ? 'Last ' + days + ' days' : '近 ' + days + ' 天', days+'d'))
      select.add(new Option(en ? 'All dates' : '全部日期', 'all'))
      select.add(new Option(en ? 'Custom' : '自定义', 'custom'))
      select.onchange = e => {
        e.stopPropagation()
        if (select.value === 'custom') { this.#paint(true); return }
        this.#preset = select.value
        this.#roll()
        notify(this)
      }
      this.#start.setAttribute('aria-label', en ? 'Start date' : '开始日期')
      this.#end.setAttribute('aria-label', en ? 'End date' : '结束日期')
      for (const input of [this.#start, this.#end]) {
        input.type = 'date'
        input.onchange = e => e.stopPropagation()
        input.oninput = () => this.#validate()
      }
      this.#apply.type = 'button'
      this.#apply.onclick = () => {
        const v = this.#candidate()
        if (!this.#covered(v)) return
        this.value = v
        notify(this)
      }
      this.append(select,this.#start,this.#end,this.#apply)
      this.#roll()
    }
    get bounds() { return this.#bounds ? { ...this.#bounds } : null }
    set bounds(v) {
      this.#bounds = validRange(v) ? { start:v.start, end:v.end } : null
      this.#roll()
    }
    get value() { return this.#value ? { ...this.#value } : null }
    set value(v) {
      if (v == null) {
        this.#preset = undefined
        this.#roll()
      } else if (this.#covered(v)) {
        this.#preset = 'custom'
        this.#value = { start:v.start, end:v.end }
        this.#paint(true)
      }
    }
    #candidate() { return {start:this.#start.value, end:this.#end.value} }
    #covered(v) { return validRange(v) && this.#bounds && v.start >= this.#bounds.start && v.end <= this.#bounds.end }
    #validate() { this.#apply.disabled = !this.#covered(this.#candidate()) }
    #roll() {
      if (this.#preset === 'custom' && this.#covered(this.#value)) { this.#paint(true); return }
      if (!this.#preset || this.#preset === 'custom') {
        const initial = this.getAttribute('default-range')
        this.#preset = /^(7|14|30|90)d$/.test(initial) ? initial : 'all'
      }
      if (this.#bounds) {
        const {start,end} = this.#bounds
        const days = parseInt(this.#preset,10)
        const from = days ? iso(Date.parse(end) - (days - 1)*86400000) : start
        this.#value = {start:from < start ? start : from, end}
      } else this.#value = null
      this.#paint(false)
    }
    #paint(manual) {
      this.#select.disabled = !this.#bounds
      this.#select.value = manual ? 'custom' : this.#preset
      for (const control of [this.#start,this.#end,this.#apply]) control.hidden = !manual
      for (const input of [this.#start,this.#end]) {
        input.min = this.#bounds?.start || ''
        input.max = this.#bounds?.end || ''
      }
      this.#start.value = this.#value?.start || ''
      this.#end.value = this.#value?.end || ''
      this.#validate()
    }
  }

  customElements.define('dash-tabs', Tabs)
  customElements.define('dash-filters', Filters)
  customElements.define('dash-date-range', Dates)

  // Opt-in only. Keep the original rows (including filtered/hidden rows
  // and their event handlers), and leave multi-level headings to the author.
  function sortable(table) {
    if (table.tHead?.rows.length !== 1 || table.tBodies.length !== 1) return
    const body = table.tBodies[0], headers = [...table.tHead.rows[0].cells]
    if (table.querySelector('[rowspan],[colspan]')) return
    const { compare } = new Intl.Collator(document.documentElement.lang, { numeric: true })
    headers.forEach((th, i) => {
      if (!th.matches('th') || th.querySelector('button,input,select,textarea,a')) return
      const button = el('button', '')
      button.type = 'button'
      button.append(...th.childNodes)
      th.append(button)
      button.onclick = () => {
        const asc = th.getAttribute('aria-sort') !== 'ascending'
        for (const header of headers) header.removeAttribute('aria-sort')
        th.setAttribute('aria-sort', asc ? 'ascending' : 'descending')
        const items = Array.from(body.rows, row => {
          const cell = row.cells[i]
          const key = (cell?.dataset.value ?? cell?.textContent ?? '').trim()
          return {row, key: key === '—' ? '' : key}
        })
        const numeric = items.every(item => !item.key || Number.isFinite(Number(item.key)))
        items.sort(({key:a}, {key:b}) => {
          if (!a || !b) return Number(!a) - Number(!b)
          return (asc ? 1 : -1) * (numeric ? Number(a) - Number(b) : compare(a,b))
        })
        for (const item of items) body.append(item.row)
      }
    })
  }
  document.addEventListener('DOMContentLoaded', () => {
    document.querySelectorAll('table[data-sortable]').forEach(sortable)
  }, {once:true})
})()
`;export{e as default};