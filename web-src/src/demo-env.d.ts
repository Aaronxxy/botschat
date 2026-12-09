// v1.5.0: true only in the static demo build (VITE_DEMO=1). vite.config.ts defines it as a literal,
// so in a normal build every `if (__PICHAT_DEMO__)` branch, the demo module and its data are dropped.
declare const __PICHAT_DEMO__: boolean
