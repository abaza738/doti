import type { Commitment, Goal, LogEntry, Win } from '~/types'

/** Wins grouped by goal (in goal order), unlinked last.
 * "- <text>. Impact: <impact> (<YYYY-MM-DD>)", Impact omitted when empty. */
export function winsAsText(wins: Win[], goals: Pick<Goal, 'id' | 'title'>[]): string {
  return groupWins(wins, goals)
    .map(g => [g.title, ...g.wins.map(winLine)].join('\n'))
    .join('\n\n')
}

export function winLine(w: Win): string {
  const text = w.text.replace(/[.\s]+$/, '')
  return `- ${text}.${w.impact ? ` Impact: ${w.impact}` : ''} (${w.date})`
}

export function winsAsMarkdown(wins: Win[], goals: Pick<Goal, 'id' | 'title'>[]): string {
  return groupWins(wins, goals)
    .map(g => [`## ${g.title}`, '', ...g.wins.map(winLine)].join('\n'))
    .join('\n\n') + '\n'
}

export function groupWins(wins: Win[], goals: Pick<Goal, 'id' | 'title'>[]) {
  const groups = goals
    .map(g => ({ id: g.id as string | null, title: g.title, wins: wins.filter(w => w.goalId === g.id) }))
    .filter(g => g.wins.length > 0)
  const known = new Set(goals.map(g => g.id))
  const rest = wins.filter(w => !w.goalId || !known.has(w.goalId))
  if (rest.length) groups.push({ id: null, title: 'Not linked to a goal', wins: rest })
  return groups
}

export function oneOnOneText(p: {
  name: string
  date: string
  iOwe: Pick<Commitment, 'text' | 'dueDate'>[]
  theyOwe: Pick<Commitment, 'text' | 'dueDate'>[]
  entries: Pick<LogEntry, 'date' | 'text'>[]
}): string {
  const lines = [`1:1 with ${p.name}, ${p.date}`, 'I owe:']
  for (const c of p.iOwe) lines.push(`- ${c.text}${c.dueDate ? ` (due ${c.dueDate})` : ''}`)
  lines.push(`Waiting on ${p.name}:`)
  for (const c of p.theyOwe) lines.push(`- ${c.text}${c.dueDate ? ` (due ${c.dueDate})` : ''}`)
  lines.push('Recent work together:')
  for (const e of p.entries) lines.push(`- ${e.date}: ${e.text}`)
  return lines.join('\n')
}

export function nudgeText(name: string, text: string): string {
  return `Hi ${name}, checking in on ${text.replace(/[.\s]+$/, '')}. Any update?`
}
