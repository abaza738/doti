import { z } from 'zod'

// Zod would try eval for speed, which the content policy blocks and Firefox reports.
z.config({ jitless: true })

// Mirrors the Go validation: trimmed text, 1000 chars for text, 100 for
// names and titles, 30 per tag and 10 tags per item.

const text = (max: number) => z.string().trim().min(1, 'Required').max(max, `Must be ${max} characters or fewer`)
const optionalText = (max: number) =>
  z.string().trim().max(max, `Must be ${max} characters or fewer`).transform(v => v || null).nullable().optional()
const day = z.string().regex(/^\d{4}-\d{2}-\d{2}$/, 'Required')
const optionalDay = z.union([day, z.literal(''), z.null()]).optional().transform(v => v || null)
const uuid = z.string().uuid('Required')

export const tagsSchema = z
  .array(z.string().trim().max(30, 'Each tag must be 30 characters or fewer'))
  .transform(tags => [...new Map(tags.filter(Boolean).map(t => [t.toLowerCase(), t])).values()])
  .refine(tags => tags.length <= 10, 'Use 10 tags or fewer')

export const entrySchema = z.object({
  date: day,
  text: text(1000),
  tags: tagsSchema.default([]),
  personIds: z.array(uuid).max(20, 'Use 20 people or fewer').default([]),
  notes: optionalText(5000),
  goalId: uuid.nullable().optional(),
  estimateMin: z.number().int('Use 1 to 1440').min(1, 'Use 1 to 1440').max(1440, 'Use 1 to 1440').nullable().optional(),
})

export const personSchema = z.object({
  name: text(100),
  role: optionalText(100),
  notes: optionalText(1000),
})

export const sources = ['Slack', 'Email', '1:1', 'Meeting', 'Code review', 'Other'] as const

export const commitmentSchema = z.object({
  personId: z.string().min(1, 'Required'),
  text: text(1000),
  direction: z.enum(['i_owe', 'they_owe']),
  dueDate: optionalDay,
  source: z.union([z.enum(sources), z.literal(''), z.null()]).optional().transform(v => v || null),
})

export const goalSchema = z.object({
  title: text(100),
  description: optionalText(1000),
  targetDate: optionalDay,
})

export const checkinSchema = z.object({ text: text(1000) })

export const winSchema = z.object({
  text: text(1000),
  impact: optionalText(1000),
  goalId: z.union([uuid, z.literal(''), z.null()]).optional().transform(v => v || null),
  date: day,
  tags: tagsSchema.default([]),
})

export const settingsSchema = z.object({
  displayName: optionalText(100),
  timeZone: z.string().min(1, 'Required'),
  weekStart: z.number().int().min(0).max(6),
  reviewDay: z.number().int().min(0).max(6),
  reviewReminderTime: z.string().regex(/^\d{2}:\d{2}$/, 'Use HH:MM'),
  digestTime: z.string().regex(/^\d{2}:\d{2}$/, 'Use HH:MM'),
})

export const deleteAccountSchema = z.object({
  confirm: z.string().refine(v => v.trim().toLowerCase() === 'delete my data', 'Type "delete my data" to confirm'),
})

/** Zod issues as { field: message }, the same shape the API returns. */
export function fieldErrors(error: z.ZodError): Record<string, string> {
  const out: Record<string, string> = {}
  for (const issue of error.issues) {
    const key = String(issue.path[0] ?? 'form')
    out[key] ??= issue.message
  }
  return out
}

/** Parse with a schema: data, or field errors. */
export function check<T extends z.ZodTypeAny>(schema: T, value: unknown):
  { ok: true; data: z.output<T> } | { ok: false; errors: Record<string, string> } {
  const r = schema.safeParse(value)
  return r.success ? { ok: true, data: r.data } : { ok: false, errors: fieldErrors(r.error) }
}
