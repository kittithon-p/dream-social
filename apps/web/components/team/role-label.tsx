import { Glyph } from '@/components/common/glyph'
import { roleIcon } from '@/lib/icons/map'

export function RoleGlyph({ roleKey }: { roleKey: string }) {
  return <Glyph icon={roleIcon(roleKey)} className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
}

export function RoleLabel({ roleKey, name }: { roleKey: string; name: string }) {
  return (
    <span className="inline-flex items-center gap-1.5">
      <Glyph icon={roleIcon(roleKey)} className="size-3.5 shrink-0 text-muted-foreground" />
      <bdi>{name}</bdi>
    </span>
  )
}
