import type { TreeViewItem } from '../components/ui/tree-view'
import type { KnowledgeArea } from './types'

export interface KnowledgeAreaTreeNode extends TreeViewItem {
  area: KnowledgeArea
  children?: KnowledgeAreaTreeNode[]
}

/**
 * Converte a lista plana do `GET /registry/v1/knowledge-area`
 * (`id`/`parent_id`) na hierarquia que o `TreeView` espera.
 * Órfãos (pai ausente na página) viram raízes; ordenação pt-BR por nome.
 */
export function buildKnowledgeAreaTree(areas: KnowledgeArea[]): KnowledgeAreaTreeNode[] {
  const nodes = new Map<string, KnowledgeAreaTreeNode>()
  for (const area of areas) {
    nodes.set(area.id, { id: area.id, name: area.name, type: 'item', area })
  }
  const roots: KnowledgeAreaTreeNode[] = []
  for (const area of areas) {
    const node = nodes.get(area.id)
    if (!node) continue
    if (area.parent_id && nodes.has(area.parent_id)) {
      const parent = nodes.get(area.parent_id)!
      parent.children ??= []
      parent.children.push(node)
    } else {
      roots.push(node)
    }
  }
  const sortByName = (items: KnowledgeAreaTreeNode[]) => {
    items.sort((a, b) => a.name.localeCompare(b.name, 'pt-BR'))
    items.forEach((item) => {
      if (item.children?.length) {
        item.type = 'folder'
        sortByName(item.children)
      }
    })
  }
  sortByName(roots)
  return roots
}
