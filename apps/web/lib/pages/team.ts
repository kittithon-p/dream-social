/** The second line of the message after a change of a member or a role: only when invitations were really cancelled. */
export function invitationNote(cancelled: number | undefined, sentence: string): { description: string } | undefined {
  return cancelled ? { description: sentence } : undefined
}
