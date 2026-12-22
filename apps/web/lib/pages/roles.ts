/** System roles come from the database in English, so their name and description are translated by key. */
export function roleDescription(role: { key: string; description: string; is_system: boolean }, system: Record<string, string>): string {
  return role.is_system && Object.hasOwn(system, role.key) ? (system[role.key] ?? role.description) : role.description
}

/** Seeded names, for responses that carry a role's name but not its key. */
const SYSTEM_ROLE_KEYS: Record<string, string> = {
  Owner: 'owner',
  Admin: 'admin',
  Manager: 'manager',
  Editor: 'editor',
  'Content Creator': 'content_creator',
  Reviewer: 'reviewer',
  Analyst: 'analyst',
  Viewer: 'viewer',
  'AI Agent': 'ai_agent',
}

/** A role's name in the interface language; custom roles keep the name their author gave them. */
export function roleName(role: { key?: string; name: string }, names: Record<string, string>): string {
  const key = role.key ?? SYSTEM_ROLE_KEYS[role.name]
  // A custom role has its own key, and so is never translated.
  return key && Object.hasOwn(names, key) ? (names[key] ?? role.name) : role.name
}
