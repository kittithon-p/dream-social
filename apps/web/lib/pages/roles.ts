/** System role descriptions are seeded in Thai, so they are translated by key; custom roles keep their own text. */
export function roleDescription(role: { key: string; description: string; is_system: boolean }, system: Record<string, string>): string {
  return role.is_system && Object.hasOwn(system, role.key) ? (system[role.key] ?? role.description) : role.description
}
