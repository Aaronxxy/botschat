import { h } from 'preact'
import { useState } from 'preact/hooks'
import {
  Activity, ArrowRight, ArrowUpRight, BadgeCheck, Calculator, Calendar, ChartColumn, ChartLine, Check,
  ChevronDown, ChevronRight, CircleAlert, CircleHelp, CirclePlus, Clock, Coins, Cookie, Copy,
  Database, DollarSign, FileText, Filter, Globe, Info, Layers, MapPin, Minus, Plus, RotateCcw,
  Search, Settings2, ShieldCheck, SlidersHorizontal, Target, TrendingDown, TrendingUp, Users, X,
} from 'lucide'
import { clamp, finite, format, labelOf, present, tr } from './shared.js'

const icons = {
  Activity, ArrowRight, ArrowUpRight, BadgeCheck, Calculator, Calendar, ChartColumn, ChartLine, Check,
  ChevronDown, ChevronRight, CircleAlert, CircleHelp, CirclePlus, Clock, Coins, Cookie, Copy,
  Database, DollarSign, FileText, Filter, Globe, Info, Layers, MapPin, Minus, Plus, RotateCcw,
  Search, Settings2, ShieldCheck, SlidersHorizontal, Target, TrendingDown, TrendingUp, Users, X,
}

export function Icon({ name, size = 18 }) {
  const key = String(name).replace(/(^|-)([a-z])/g, (_, dash, letter) => letter.toUpperCase())
  const paths = Object.hasOwn(icons, key) && icons[key]
  if (!paths) return null
  return <svg aria-hidden="true" width={size} height={size} viewBox="0 0 24 24" fill="none"
    stroke="currentColor" strokeWidth="1.85" strokeLinecap="round" strokeLinejoin="round">
    {paths.map(([tag, attributes], i) => h(tag, { ...attributes, key: i }))}
  </svg>
}

export const Stack = ({ gap, children }) => <div class="ui-stack" style={{ gap }}>{children}</div>
export const Row = ({ gap, between, children }) =>
  <div class="ui-row" style={{ gap, justifyContent: between ? 'space-between' : undefined }}>{children}</div>
export function Grid({ min = 124, columns, gap, children }) {
  // A column request is a ceiling. Never compress an item below its useful width.
  const width = clamp(Number(min) || 124, 60, 800)
  const count = clamp(Math.floor(columns || 12), 1, 12)
  return <div class="ui-grid" style={{ '--ui-min': width + 'px', '--ui-cols': count,
    '--ui-gap': finite(gap) ? gap + 'px' : gap }}>{children}</div>
}
export const Divider = () => <hr class="ui-divider" />
export function Card({ title, subtitle, icon, children, tone }) {
  return <section class="ui-card" data-tone={tone}>
    {title && <Heading title={title} subtitle={subtitle} icon={icon} small />}
    {children}
  </section>
}
export function Heading({ icon, title, subtitle, children, aside, small }) {
  const name = title ?? children
  return <header class="ui-heading">
    {icon && <Icon name={icon} size={small ? 18 : 23} />}
    <div>{small ? <h3>{name}</h3> : <h2>{name}</h2>}{subtitle && <p>{subtitle}</p>}</div>
    {aside}
  </header>
}
export function Text({ tone, size, bold, children }) {
  return <p class="ui-text" data-tone={tone} data-size={size}>{bold ? <strong>{children}</strong> : children}</p>
}
export const Badge = ({ tone, children }) => <span class="ui-badge" data-tone={tone}>{children}</span>
export const Note = ({ tone = 'muted', children, icon = 'info' }) =>
  <aside class="ui-note" data-tone={tone}><Icon name={icon} size={16} /><div>{children}</div></aside>
export function Metric({ label, value, prefix, unit, hint, tone, digits }) {
  const result = finite(value) ? format(value, digits) : labelOf(value)
  const count = [prefix, result, unit].filter(present).join('').length
  return <div class="ui-metric">
    <span>{label}</span>
    <strong style={{ '--ui-digits': Math.max(count, 5) }} data-tone={tone}>
      {result !== '—' && prefix}{result}{result !== '—' && unit && <small>{unit}</small>}
    </strong>
    {present(hint) && <span>{hint}</span>}
  </div>
}
export const Fact = ({ label, value, children, tone }) =>
  <div class="ui-fact"><span>{label}</span><strong data-tone={tone}>{labelOf(value ?? children)}</strong></div>
export function Progress({ label, value, max = 100, tone, hint }) {
  const known = finite(value) && finite(max) && max > 0
  const shown = known ? clamp(value / max, 0, 1) * 100 : null
  return <div class="ui-progress">
    <Fact label={label} value={hint ?? (known ? format(shown, 0) + '%' : '—')} />
    <progress data-tone={tone} aria-label={label} value={shown ?? undefined} max={100} />
  </div>
}
export const Details = ({ title, children, open }) =>
  <details class="ui-details" open={open}><summary>{title}<Icon name="chevron-down" size={16} /></summary>
    <Stack>{children}</Stack>
  </details>
export const Image = ({ src, alt = '', caption }) =>
  <figure class="ui-image">
    {/^data:image\/(png|jpeg|gif|webp|avif|svg\+xml)[;,]/i.test(src)
      ? <img src={src} alt={alt} /> : <Note>{alt || tr('需要内嵌图片', 'Embed an image to display it')}</Note>}
    {caption && <figcaption>{caption}</figcaption>}
  </figure>

export function Button({ variant = 'primary', icon, children, full, ...props }) {
  return <button type="button" class="ui-button" data-style={variant} data-full={full || undefined} {...props}>
    {icon && <Icon name={icon} size={16} />}{children}
  </button>
}

// Only a user gesture can offer a draft. The host still requires review.
export function FollowUp({ prompt, title, children, ...props }) {
  const [error, fail] = useState(false)
  return <div class="ui-action">
    <Button icon="arrow-up-right" variant="secondary" {...props} onClick={async () => {
      try {
        await window.openai.sendFollowUpMessage({ prompt, title })
        fail(false)
      } catch { fail(true) }
    }}>{children || tr('继续追问', 'Ask a follow-up')}</Button>
    {error && <span role="alert">{tr('请点击按钮并提供 1 到 4000 字的追问', 'Click to offer a question of 1–4000 characters')}</span>}
  </div>
}
