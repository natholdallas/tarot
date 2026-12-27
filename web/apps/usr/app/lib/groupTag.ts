import type { ComposerTranslation } from 'vue-i18n'

function roleLabelKey(role: string): string {
  if (role === 'owner') return 'group.role.owner'
  if (role === 'admin') return 'group.role.admin'
  return 'group.role.member'
}

export function groupTagLabel(t: ComposerTranslation, role: string, tag?: string | null): string {
  const label = (tag ?? '').trim()
  if (label) return label
  return t(roleLabelKey(role))
}

export function groupTagClass(role: string): string {
  if (role === 'owner') return 'group-tag group-tag-owner'
  if (role === 'admin') return 'group-tag group-tag-admin'
  return 'group-tag group-tag-member'
}
