// English versions of the interface text, keyed by the Chinese text in t('…') calls.
// One file per area. A key may appear in more than one file only with the same English
// (checked by src/lib/i18n-coverage.test.mjs).
import { agents } from './agents.ts'
import { chat } from './chat.ts'
import { common } from './common.ts'
import { settings } from './settings.ts'
import { tasks } from './tasks.ts'
import { swarm } from './swarm.ts'
import { workstream } from './workstream.ts'

export const parts: Record<string, Record<string, string>> = { common, agents, settings, chat, tasks, workstream, swarm }

export const en: Record<string, string> = Object.assign({}, ...Object.values(parts))
