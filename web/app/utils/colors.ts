import type { ID } from './types'

// Project dots and avatars share one palette (indigo, teal, amber, violet, ...), as in the design.
export const PALETTE = ['#4f46e5', '#0f766e', '#b45309', '#6d28d9', '#be185d', '#0369a1', '#15803d', '#a16207']

/** A project's colour is its position in the user's project list, so the first four match the design. */
export function projectColor(id: ID | null | undefined, order: ID[]): string {
  const i = id ? order.indexOf(id) : -1
  return PALETTE[(i < 0 ? hash(id ?? '') : i) % PALETTE.length]!
}

/** A person's colour is their join order in the project (owner first), so a project's
 *  avatars are always distinct. Without a member list: you are indigo, others hash. */
export function personColor(id: ID | null | undefined, members?: { user_id: ID }[], meId?: ID): string {
  if (!id) return PALETTE[0]!
  const i = members ? members.findIndex((m) => m.user_id === id) : -1
  if (i >= 0) return PALETTE[i % PALETTE.length]!
  if (id === meId) return PALETTE[0]!
  return PALETTE[1 + (hash(id) % (PALETTE.length - 1))]!
}

function hash(s: string): number {
  let h = 0
  for (let i = 0; i < s.length; i++) h = (h * 31 + s.charCodeAt(i)) >>> 0
  return h
}
