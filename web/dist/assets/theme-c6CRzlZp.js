var e=`/* Defaults are shared by every composition, including native elements.
   Sizing follows the message column, never the width of the host window. */
#ui-root {
  --gap: clamp(12px, 3.3vw, 16px);
  --small-gap: clamp(8px, 2.2vw, 14px);
  --ui-blue: #2564cd;
  --ui-tint: color-mix(in srgb, var(--blue) 9%, var(--card));
  --ui-shadow: 0 1px 4px #121a2b13, 0 0 0 1px #121a2b09;
  color: var(--foreground);
  background: var(--card);
  border: 1px solid var(--border);
  border-radius: 18px;
  padding: clamp(12px, 4.5vw, 20px);
  display: grid;
  gap: var(--gap);
  grid-template-columns: minmax(0, 1fr);
  line-height: 1.5;
  font-variant-numeric: tabular-nums;
  -webkit-font-smoothing: antialiased;
}
@media (prefers-color-scheme: dark) {
  #ui-root { --ui-blue: #8dbaff; --ui-shadow: 0 1px 4px #0004, 0 0 0 1px #ffffff12 }
}
#ui-root * { min-width: 0 }
#ui-root :where(h2, h3, p, figure, hr) { margin: 0 }
#ui-root h2 { font-size: clamp(1.14rem, 4.65vw, 1.45rem); line-height: 1.32; font-weight: 660; letter-spacing: -.02em }
#ui-root h3 { font-size: 1.04rem; line-height: 1.4; font-weight: 620 }
#ui-root [data-tone=positive], #ui-root [data-tone=success] { color: var(--green) }
#ui-root [data-tone=negative], #ui-root [data-tone=danger] { color: var(--red) }
#ui-root [data-tone=muted] { color: var(--muted-foreground) }
#ui-root [data-tone=accent], #ui-root [data-tone=info] { color: var(--ui-blue) }
#ui-root [data-tone=warning] { color: var(--orange) }
#ui-root button { touch-action: manipulation; -webkit-tap-highlight-color: transparent }
#ui-root button:not(:disabled):active { opacity: .73 }
#ui-root button > svg, .ui-heading > svg, .ui-note > svg { flex-shrink: 0 }
#ui-root button:focus-visible { outline-offset: 1px }

.ui-stack, .ui-card { display: grid; grid-template-columns: minmax(0, 1fr); align-content: start; gap: var(--gap) }
.ui-row { display: flex; align-items: center; flex-wrap: wrap; gap: var(--small-gap) }
.ui-row > * { max-width: 100% }
.ui-row > .ui-field { flex: 1 1 130px }
.ui-grid {
  --ui-gap: var(--small-gap);
  --basis: calc((100% + var(--ui-gap)) / var(--ui-cols) - var(--ui-gap) - .1px);
  display: grid;
  gap: var(--ui-gap);
  grid-template-columns: repeat(auto-fit, minmax(min(100%, max(var(--ui-min), var(--basis))), 1fr));
}
.ui-card { padding: var(--gap); border: 1px solid var(--border); border-radius: 14px; gap: var(--small-gap) }
#ui-root > .ui-card:only-child { padding: 0; border: 0; gap: var(--gap) }
.ui-card[data-tone=subtle] { background: var(--muted); border-color: transparent }
.ui-heading { display: flex; gap: .65rem; align-items: center; flex-wrap: wrap }
.ui-heading > div:first-of-type { flex: 1 1 min(96px, 55%) }
.ui-heading p, .ui-image figcaption { text-wrap: pretty; margin: .2rem 0 0; color: var(--muted-foreground); font-size: .92rem }
.ui-text { white-space: pre-line }
.ui-text[data-size=small] { font-size: .89rem }
.ui-text[data-size=large] { font-size: 1.15rem }
.ui-badge { display: inline-flex; align-items: center; font-size: .84rem; font-weight: 560; padding: .22em .67em; border-radius: 99px; background: var(--muted) }
.ui-badge[data-tone], .ui-note { background: color-mix(in srgb, currentColor 8%, var(--card)) }
.ui-note { display: flex; align-items: flex-start; gap: 8px; font-size: .93rem; padding: .75em .85em; border-radius: 11px }
.ui-note > svg { margin-top: .15em }
.ui-metric { display: grid; align-content: start; container-type: inline-size; gap: .22rem }
.ui-row > .ui-metric { flex: 1 1 110px }
.ui-metric span, .ui-fact > span { color: var(--muted-foreground); font-size: .94rem }
.ui-metric strong { font-size: 1.65rem; font-size: clamp(1rem, calc(152cqi / var(--ui-digits)), 2rem); font-weight: 640; line-height: 1.24; letter-spacing: -.035em }
.ui-metric small { font-weight: 500; font-size: .65em; margin-left: .3em; letter-spacing: 0 }
.ui-fact, .ui-toggle { display: flex; align-items: baseline; flex-wrap: wrap; column-gap: .8em; row-gap: .15em; justify-content: space-between }
.ui-fact strong { font-weight: 580; text-align: end; margin-inline-start: auto }
.ui-image img { width: 100%; height: auto; display: block; border-radius: 12px }
.ui-progress { display: grid; gap: 7px }
.ui-progress progress { width: 100%; height: 7px; overflow: hidden; border: none; border-radius: 99px; background: var(--muted); color: var(--ui-blue); appearance: none }
.ui-progress progress::-moz-progress-bar { background: currentColor; border-radius: inherit }
.ui-progress progress::-webkit-progress-bar { background: var(--muted) }
.ui-progress progress::-webkit-progress-value { background: currentColor; border-radius: inherit }
.ui-details { border-top: 1px solid var(--border); padding-top: .45rem }
.ui-details summary { display: flex; list-style: none; align-items: center; justify-content: space-between; min-height: 42px; cursor: pointer; font-weight: 550; gap: 8px }
.ui-details summary::-webkit-details-marker { display: none }
.ui-details[open] summary { margin-bottom: .5rem }
.ui-details[open] summary > svg { transform: rotate(180deg) }

.ui-button, .ui-segments button {
  display: inline-flex; align-items: center; justify-content: center; gap: .42em;
  min-height: 39px; border-radius: 11px; padding: .55em 1em;
  font-size: .97rem; line-height: 1.4; font-weight: 570; white-space: normal;
  border: 1px solid transparent; background: var(--primary); color: var(--primary-foreground);
}
.ui-button[data-full] { width: 100% }
.ui-button[data-style=secondary] { background: var(--card); color: var(--foreground); border-color: var(--input) }
.ui-button[data-style=ghost] { background: transparent; color: var(--ui-blue) }
.ui-button[data-style=soft] { background: var(--ui-tint); color: var(--ui-blue) }
.ui-action [role=alert] { display: block; font-size: .9rem; color: var(--red) }
.ui-field { display: grid; align-content: start; gap: .5rem; font-size: .94rem; color: var(--muted-foreground) }
.ui-field > span { display: flex; align-items: baseline; gap: .6rem; justify-content: space-between; flex-wrap: wrap }
.ui-field output { font-size: 1.08rem; color: var(--foreground); font-weight: 600 }
.ui-input {
  display: flex; align-items: center; gap: .5em; padding: .55em .8em;
  border-radius: 11px; background: var(--card); border: 1px solid var(--input);
  width: 100%; min-height: 42px; font-size: 1rem; color: var(--foreground); text-overflow: ellipsis;
}
.ui-input:focus-within { border-color: var(--ui-blue); box-shadow: 0 0 0 3px var(--ui-tint) }
.ui-input input { width: 100%; padding: 0; border: none; background: transparent; outline: none }
.ui-input span { flex-shrink: 0; color: var(--muted-foreground) }
.ui-slider { gap: 0 }
.ui-slider input {
  margin: 0; width: 100%; height: 32px; appearance: none;
  background: linear-gradient(to right, var(--ui-blue) var(--ui-fill), var(--accent) var(--ui-fill)) left center/100% 5px no-repeat;
}
.ui-slider input::-webkit-slider-thumb { appearance: none; width: 19px; height: 19px; border: 2px solid var(--card); border-radius: 50%; background: var(--ui-blue); box-shadow: var(--ui-shadow) }
.ui-slider input::-moz-range-thumb { width: 16px; height: 16px; border: 2px solid var(--card); border-radius: 50%; background: var(--ui-blue); box-shadow: var(--ui-shadow) }
.ui-toggle { align-items: center; min-height: 38px }
.ui-toggle input { flex-shrink: 0; appearance: none; width: 39px; height: 24px; border-radius: 14px; background: var(--input); padding: 3px; margin: 0 }
.ui-toggle input::after { display: block; content: ""; border-radius: 50%; width: 18px; height: 18px; background: white; box-shadow: var(--ui-shadow) }
.ui-toggle input:checked { background: #2473dd }
.ui-toggle input:checked::after { transform: translateX(15px) }
.ui-segments { display: flex; flex-wrap: wrap; padding: 3px; gap: 2px; border-radius: 12px; background: var(--muted) }
.ui-segments button { background: transparent; color: var(--muted-foreground); padding: .44em .56em; border-radius: 9px; min-height: 32px; flex: 1 1 auto; font-size: .9rem }
.ui-segments button[aria-pressed=true] { color: var(--foreground); background: var(--card); box-shadow: var(--ui-shadow) }
@media (pointer: coarse) {
  .ui-field input, .ui-field select, input.ui-input { font-size: 16px }
  .ui-button, .ui-segments button, .ui-slider input, .ui-toggle { min-height: 44px }
  .ui-toggle input { min-height: 24px }
}
@media (hover: hover) {
  .ui-button:not(:disabled):hover, .ui-segments button[aria-pressed=false]:not(:disabled):hover { filter: brightness(.94) }
  .ui-segments button[aria-pressed=false]:hover { color: var(--foreground) }
}

.ui-table { overflow-x: auto; scrollbar-width: thin }
.ui-table table { width: 100%; border-collapse: collapse; font-size: .92rem; line-height: 1.4; white-space: nowrap }
.ui-table caption { text-align: left; font-size: 1rem; font-weight: 620; margin-bottom: .25rem }
.ui-table th { color: var(--muted-foreground); font-weight: 500 }
.ui-table button, .ui-more { background: none; border: none; color: inherit; padding: .5em 0; min-height: 38px; text-align: inherit }
.ui-table th span { margin-left: .35em; font-size: .9em }
.ui-table [aria-sort] { color: var(--ui-blue) }
.ui-table th, .ui-table td { padding: 0 .6em; border-bottom: 1px solid var(--border); height: 2.9em }
.ui-table :is(th, td):first-child { padding-left: 0; position: sticky; left: 0; background: var(--card); max-width: 33vw; white-space: normal }
.ui-table :is(th, td):last-child { padding-right: 0 }
.ui-table tbody tr:last-child td { border-bottom: 0 }
.ui-more { width: 100%; color: var(--ui-blue); text-align: center; font-size: .92rem }
.ui-chart small { display: block; font-size: .85rem; color: var(--muted-foreground); overflow-wrap: anywhere }
.ui-chart svg { cursor: crosshair; display: block; overflow: visible; touch-action: pan-y; user-select: none; -webkit-user-select: none }
.ui-chart svg text { font: 11px system-ui, sans-serif; fill: var(--muted-foreground) }
.ui-chart figcaption, .ui-chart figcaption span { display: flex; flex-wrap: wrap; align-items: center }
.ui-chart figcaption { padding-top: .65rem; gap: .35rem 1rem; font-size: .9rem }
.ui-chart figcaption b, .ui-chart figcaption strong { font-weight: 600; color: var(--foreground) }
.ui-chart figcaption span { gap: .33em; color: var(--muted-foreground) }
.ui-chart figcaption i { background: var(--ui-blue); width: .65em; height: .65em; border-radius: 50% }


/* The graticule is a neutral scale reference. No network tiles or synthetic streets. */
.ui-map-plane {
  position: relative;
  overflow: hidden;
  border: 1px solid var(--border);
  border-radius: 14px;
  background-color: color-mix(in srgb, var(--blue) 4%, var(--card));
  background-image:
    linear-gradient(90deg, color-mix(in srgb, var(--blue) 6%, transparent) 1px, transparent 1px),
    linear-gradient(color-mix(in srgb, var(--blue) 6%, transparent) 1px, transparent 1px);
  background-position: center;
  background-size: 28px 28px;
}
.ui-map-plane > svg { display: block; user-select: none; -webkit-user-select: none }
.ui-map-plane > svg:focus-visible { outline-offset: -2px }
.ui-map-feature { cursor: pointer }
.ui-map-feature:hover > path { fill-opacity: .42 }
.ui-map-tools { display: flex; align-items: center; justify-content: space-between; padding: 0 6px 6px 10px; gap: 4px; flex-wrap: wrap }
.ui-map-buttons {
  display: flex; margin-left: auto; border-radius: 11px;
  background: var(--card); box-shadow: var(--ui-shadow);
}
.ui-map-buttons button {
  display: grid; place-items: center; border: none; border-radius: 10px;
  width: 36px; height: 36px; padding: 0; background: none;
}
.ui-map-buttons button:not(:disabled):hover { background: var(--ui-tint) }
.ui-map-buttons button:disabled { color: var(--muted-foreground); opacity: .5 }
.ui-map-north, .ui-map-scale {
  display: grid; justify-items: center; pointer-events: none;
  font-size: .78rem; font-weight: 600; letter-spacing: .02em;
}
.ui-map-north { position: absolute; top: 6px; left: 6px }
.ui-map-scale { text-shadow: 0 0 4px var(--card) }
.ui-map-scale i { display: block; height: 5px; border: solid currentColor; border-width: 0 1.5px 1.5px }
.ui-map figcaption { display: grid; grid-template-columns: minmax(0, 1fr); gap: 7px; margin-top: 9px }
.ui-map-key, .ui-map-info { display: flex; gap: 8px; align-items: center; color: var(--muted-foreground); font-size: .91rem }
.ui-map-key i { width: 11px; height: 11px; border-radius: 4px }
.ui-map-key select { flex: 1; border: none; background-color: var(--card); font-size: 1rem; font-weight: 600; color: var(--foreground); min-height: 34px }
.ui-map-info { justify-content: space-between; gap: 3px 10px; font-size: .8rem; flex-wrap: wrap }
@media (pointer: coarse) {
  .ui-map-buttons button { width: 42px; height: 42px }
  .ui-map-key select { font-size: 16px; min-height: 44px }
}

.ui-donut { display: flex; flex-wrap: wrap; gap: var(--small-gap); align-items: center; justify-content: center }
#ui-root .ui-donut-ring { width: min(42%, 168px); min-width: min(100%, 120px); position: relative }
.ui-donut svg { display: block; width: 100% }
.ui-donut circle { cursor: pointer }
.ui-donut-ring strong {
  position: absolute; inset: 0; display: grid; place-items: center; font-size: clamp(1rem, 4vw, 1.32rem);
  letter-spacing: -.035em; pointer-events: none;
}
.ui-donut figcaption { display: grid; gap: 2px; flex: 1 1 185px }
.ui-donut button {
  width: 100%; min-height: 40px; border: 0; border-radius: 10px; padding: .5em .65em;
  display: flex; align-items: center; text-align: start; gap: 8px; color: var(--foreground); background: transparent;
}
.ui-donut button[aria-pressed=true] { background: var(--muted) }
.ui-donut button i { width: .72em; height: .72em; border-radius: 4px; flex: none }
.ui-donut b { font-weight: 590; margin-inline-start: auto; text-align: right }
@media (pointer: coarse) { .ui-donut button { min-height: 44px } }

/* Inline failures take the place of the affected component only. */
.ui-issue {
  color: var(--foreground);
  background: color-mix(in srgb, var(--orange) 7%, var(--card));
  border: 1px solid color-mix(in srgb, var(--orange) 26%, var(--border));
  border-radius: 12px;
  padding: 10px 12px 5px;
  overflow-wrap: anywhere;
  font-size: .9rem;
}
.ui-grid:has(> .ui-issue) {
  grid-template-columns: repeat(auto-fit, minmax(min(100%, max(218px, var(--ui-min), var(--basis))), 1fr));
}
.ui-row > .ui-issue { flex: 1 1 218px }
.ui-issue strong { display: block; margin-bottom: 2px }
.ui-issue > div { display: flex; align-items: flex-start; gap: 7px }
.ui-issue [role=status] > svg { flex: none; color: var(--orange); margin-top: 2px }
.ui-issue summary { color: var(--muted-foreground); cursor: pointer; padding: 8px 0 5px; font-size: .93em }
.ui-issue-actions { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0 6px }
.ui-issue code { font-size: .93em; white-space: normal; color: var(--muted-foreground) }
.ui-issue .ui-button { padding: 5px 0; font-size: inherit; white-space: nowrap; min-height: 36px }
@media (pointer: coarse) {
  .ui-issue .ui-button { min-height: 44px }
}
`;export{e as default};