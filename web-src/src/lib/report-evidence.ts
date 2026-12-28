// An explicit final appendix, never an automatic summary or a sentence filter.
// Keep ambiguous Markdown (including examples inside code) fully visible.
export function reportEvidence(text: string) {
  const match = /\r?\n[ \t]*\r?\n## (核查依据|Technical evidence)[ \t]*\r?\n/i.exec(text)
  if (!match) return null
  const summary = text.slice(0, match.index)
  const evidence = text.slice(match.index + match[0].length)
  if (!summary.trim() || !evidence.trim() || /^ {0,3}(?:```|~~~)/m.test(summary) ||
      /^ {0,3}#{1,2}(?:\s|$)/m.test(evidence)) return null
  return { summary, title: match[1], evidence }
}
