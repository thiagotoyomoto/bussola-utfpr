import { useMemo, type ReactNode } from 'react'
import { BookOpenText, Folder, FolderOpen, LibraryBig } from 'lucide-react'
import TreeSelect from './ui/tree-select'
import type { TreeViewItem } from './ui/tree-view'
import { buildKnowledgeAreaTree } from '../lib/knowledgeAreaTree'
import type { KnowledgeArea } from '../lib/types'

function knowledgeAreaIcon(item: TreeViewItem, depth: number): ReactNode {
  const hasChildren = !!item.children?.length
  if (depth === 0) {
    return <LibraryBig className="size-4 shrink-0 text-primary/80" aria-hidden="true" />
  }
  if (hasChildren) {
    return <FolderOpen className="size-4 shrink-0 text-primary/70" aria-hidden="true" />
  }
  if (item.type === 'folder') {
    return <Folder className="size-4 shrink-0 text-primary/70" aria-hidden="true" />
  }
  return <BookOpenText className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
}

export interface KnowledgeAreaTreeSelectProps {
  areas: KnowledgeArea[]
  value: string[]
  onChange: (next: string[]) => void
  placeholder?: string
  searchPlaceholder?: string
  emptyLabel?: string
  ariaLabel?: string
  disabled?: boolean
  loading?: boolean
  loadingLabel?: string
  describeSelected?: (count: number) => string
  selectAllLabel?: string
  clearLabel?: string
}

/**
 * Select das áreas de conhecimento sobre o `TreeSelect` genérico.
 * A busca é local (a árvore já contém todas as páginas) e o check é em
 * cascata: marcar um nó marca todos os descendentes.
 */
export default function KnowledgeAreaTreeSelect({
  areas,
  value,
  onChange,
  placeholder = 'Todas as áreas (nenhum filtro)',
  searchPlaceholder = 'Buscar área por nome...',
  emptyLabel = 'Nenhuma área encontrada.',
  ariaLabel = 'Filtrar por áreas de conhecimento',
  disabled = false,
  loading = false,
  loadingLabel = 'Buscando áreas em GET /registry/v1/knowledge-area...',
  describeSelected = (count) => `${count} área${count === 1 ? '' : 's'} selecionada${count === 1 ? '' : 's'}`,
  selectAllLabel = 'Selecionar todas',
  clearLabel = 'Desmarcar todas',
}: KnowledgeAreaTreeSelectProps) {
  const tree = useMemo(() => buildKnowledgeAreaTree(areas), [areas])

  return (
    <TreeSelect
      data={tree}
      value={value}
      onChange={onChange}
      placeholder={placeholder}
      searchPlaceholder={searchPlaceholder}
      emptyLabel={emptyLabel}
      ariaLabel={ariaLabel}
      disabled={disabled}
      loading={loading}
      loadingLabel={loadingLabel}
      describeSelected={describeSelected}
      selectAllLabel={selectAllLabel}
      clearLabel={clearLabel}
      getIcon={knowledgeAreaIcon}
    />
  )
}
