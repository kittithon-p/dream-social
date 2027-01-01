/** System roles come from the database in English, so their name and description are translated by key. */
export function roleDescription(role: { key: string; description: string; is_system: boolean }, system: Record<string, string>): string {
  return role.is_system && Object.hasOwn(system, role.key) ? (system[role.key] ?? role.description) : role.description
}

/** A role's name in the interface language; custom roles keep the name their author gave them, whatever it is. */
export function roleName(role: { key: string; name: string }, names: Record<string, string>): string {
  // A custom role has its own key, and so is never translated.
  return Object.hasOwn(names, role.key) ? (names[role.key] ?? role.name) : role.name
}
