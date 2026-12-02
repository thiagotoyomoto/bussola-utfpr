import type { TreeViewItem } from '../components/ui/tree-view'
import type { OrganizationalUnit } from './types'

export interface OrganizationalUnitTreeNode extends TreeViewItem {
  unit?: OrganizationalUnit
  children?: OrganizationalUnitTreeNode[]
}

/** Prefixo dos nós de agrupamento (tipos) — nunca colide com id de unidade. */
export const UNIT_TYPE_GROUP_PREFIX = 'type:'

export function unitTypeGroupId(typeId: string): string {
  return `${UNIT_TYPE_GROUP_PREFIX}${typeId}`
}

export function isUnitTypeGroupId(id: string): boolean {
  return id.startsWith(UNIT_TYPE_GROUP_PREFIX)
}

/**
 * Agrupa as unidades carregadas pelo tipo (`unit.type`), como pastas:
 * cada tipo vira um nó de agrupamento e as unidades, folhas.
 * Órfãos (tipo ausente) caem em "Outras"; tipos e unidades ordenados pt-BR.
 */
export function buildOrganizationalUnitTree(units: OrganizationalUnit[]): OrganizationalUnitTreeNode[] {
  const groups = new Map<string, OrganizationalUnitTreeNode>()
  for (const unit of units) {
    const typeId = unit.type?.id ?? 'unknown'
    const typeName = unit.type?.name?.trim() ? unit.type.name : 'Outras'
    let group = groups.get(typeId)
    if (!group) {
      group = { id: unitTypeGroupId(typeId), name: typeName, type: 'folder' }
      groups.set(typeId, group)
    }
    group.children ??= []
    group.children.push({
      id: unit.id,
      name: unit.name || unit.acronym || 'Sem nome',
      type: 'item',
      hint: unit.acronym || undefined,
      unit,
    })
  }
  const roots = [...groups.values()]
  roots.sort((a, b) => a.name.localeCompare(b.name, 'pt-BR'))
  for (const group of roots) {
    group.children?.sort((a, b) => a.name.localeCompare(b.name, 'pt-BR'))
  }
  return roots
}
