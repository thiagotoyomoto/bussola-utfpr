import { useMemo, useRef, useState, type ReactNode } from 'react'
import { ChevronRight, File, Folder, Search } from 'lucide-react'
import { cn } from 'cn'
import { Button } from './button'
import { Checkbox } from './checkbox'

/**
 * Implementação inspirada em
 * https://github.com/neigebaie/shadcn-ui-tree-view
 *
 * Mecânicas copiadas do original:
 * - `TreeViewItem` com `id/name/type/children`.
 * - `buildItemMap` (id -> nó) para lookup O(1).
 * - `getCheckState` bottom-up: pai checked se todos os filhos checked,
 *   indeterminate se ao menos um filho checked/indeterminate.
 * - Busca que preserva a hierarquia (`filterTree`) + auto-expansão dos
 *   ancestrais dos matches (`searchExpandedIds`).
 * - Expandir/recolher por nó (`expandedIds`), expandir tudo / recolher tudo
 *   via coleta de ids de pastas (`getAllFolderIds`).
 * - Linha com chevron, ícone via `iconMap[type]` ou `getIcon(item, depth)`
 *   e badge com contagem de marcados quando a pasta está recolhida.
 *
 * Simplificações para uso em dropdown (sem deps extras):
 * - Sem framer-motion, context-menu ou hover-card (usa `title` nativo com o
 *   caminho `A → B → C`, como o `getItemPath` do original).
 * - Sem drag-select: a seleção aqui é o checkbox em cascata (marcar o pai
 *   marca todos os descendentes, como o bulk check do original).
 */

export interface TreeViewItem {
  id: string
  name: string
  /** Chave para `iconMap` (ex.: "folder" | "item"). Opcional. */
  type?: string
  /** Texto auxiliar com menos contraste (ex.: sigla). Opcional. */
  hint?: string
  children?: TreeViewItem[]
}

export type TreeCheckState = 'checked' | 'unchecked' | 'indeterminate'

export interface TreeViewIconMap {
  [key: string]: ReactNode | undefined
}

export interface TreeViewProps {
  data: TreeViewItem[]
  /** Ids marcados (controlado). Cascata inclui pais + folhas. */
  value?: string[]
  /** Lista completa após toggle em cascata. */
  onCheckedChange?: (next: string[]) => void
  /** Compatível com o original: `(item, checked) => void`. */
  onCheckChange?: (item: TreeViewItem, checked: boolean) => void
  showCheckboxes?: boolean
  showExpandAll?: boolean
  /** Exibe o campo de busca local (default true). Com busca no servidor, esconda e controle por fora. */
  showSearch?: boolean
  /** Chamado ao rolar até o fim da lista (scroll infinito). O pai decide se busca mais. */
  onReachEnd?: () => void
  searchPlaceholder?: string
  emptyLabel?: string
  className?: string
  iconMap?: TreeViewIconMap
  getIcon?: (item: TreeViewItem, depth: number) => ReactNode
}

export function buildItemMap(items: TreeViewItem[]): Map<string, TreeViewItem> {
  const map = new Map<string, TreeViewItem>()
  const walk = (item: TreeViewItem) => {
    map.set(item.id, item)
    item.children?.forEach(walk)
  }
  items.forEach(walk)
  return map
}

export function flattenTreeIds(items: TreeViewItem[]): string[] {
  const ids: string[] = []
  const walk = (item: TreeViewItem) => {
    ids.push(item.id)
    item.children?.forEach(walk)
  }
  items.forEach(walk)
  return ids
}

function collectDescendantIds(item: TreeViewItem): string[] {
  const ids = [item.id]
  item.children?.forEach((child) => {
    ids.push(...collectDescendantIds(child))
  })
  return ids
}

/** Estado bottom-up a partir do Set de marcados (igual ao original). */
export function getCheckState(item: TreeViewItem, checked: Set<string>): TreeCheckState {
  if (!item.children || item.children.length === 0) {
    return checked.has(item.id) ? 'checked' : 'unchecked'
  }
  let checkedCount = 0
  let indeterminateCount = 0
  for (const child of item.children) {
    const state = getCheckState(child, checked)
    if (state === 'checked') checkedCount += 1
    if (state === 'indeterminate') indeterminateCount += 1
  }
  if (checkedCount === item.children.length) return 'checked'
  if (checkedCount > 0 || indeterminateCount > 0) return 'indeterminate'
  return 'unchecked'
}

function countCheckedDescendants(item: TreeViewItem, checked: Set<string>): number {
  let count = 0
  const walk = (node: TreeViewItem) => {
    node.children?.forEach((child) => {
      if (checked.has(child.id)) count += 1
      walk(child)
    })
  }
  walk(item)
  return count
}

function getAllFolderIds(items: TreeViewItem[]): string[] {
  let ids: string[] = []
  for (const item of items) {
    if (item.children?.length) {
      ids.push(item.id)
      ids = [...ids, ...getAllFolderIds(item.children)]
    }
  }
  return ids
}

function buildParentMap(items: TreeViewItem[]): Map<string, TreeViewItem | null> {
  const parents = new Map<string, TreeViewItem | null>()
  const walk = (item: TreeViewItem, parent: TreeViewItem | null) => {
    parents.set(item.id, parent)
    item.children?.forEach((child) => walk(child, item))
  }
  items.forEach((item) => walk(item, null))
  return parents
}

function getItemPath(item: TreeViewItem, parentMap: Map<string, TreeViewItem | null>): string {
  const parts = [item.name]
  let current = parentMap.get(item.id) ?? null
  while (current) {
    parts.unshift(current.name)
    current = parentMap.get(current.id) ?? null
  }
  return parts.join(' → ')
}

const defaultIconMap: TreeViewIconMap = {
  folder: <Folder className="size-4 shrink-0 text-primary/80" aria-hidden="true" />,
  item: <File className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />,
}

export default function TreeView({
  data,
  value = [],
  onCheckedChange,
  onCheckChange,
  showCheckboxes = true,
  showExpandAll = true,
  showSearch = true,
  onReachEnd,
  searchPlaceholder = 'Buscar...',
  emptyLabel = 'Nenhum resultado para a busca.',
  className,
  iconMap = defaultIconMap,
  getIcon,
}: TreeViewProps) {
  const [searchQuery, setSearchQuery] = useState('')
  const [expandedIds, setExpandedIds] = useState<Set<string>>(new Set())
  const scrollRef = useRef<HTMLDivElement>(null)

  const checkedSet = useMemo(() => new Set(value), [value])
  const parentMap = useMemo(() => buildParentMap(data), [data])

  const { filteredData, searchExpandedIds } = useMemo(() => {
    const query = searchQuery.trim().toLocaleLowerCase('pt-BR')
    if (!query) return { filteredData: data, searchExpandedIds: new Set<string>() }
    const expanded = new Set<string>()
    const matches = (item: TreeViewItem): boolean => {
      if (item.name.toLocaleLowerCase('pt-BR').includes(query)) return true
      return item.children?.some(matches) ?? false
    }
    const filterTree = (items: TreeViewItem[]): TreeViewItem[] => {
      const out: TreeViewItem[] = []
      for (const item of items) {
        if (!item.children?.length) {
          if (matches(item)) out.push(item)
          continue
        }
        const filteredChildren = filterTree(item.children)
        if (filteredChildren.length > 0 || item.name.toLocaleLowerCase('pt-BR').includes(query)) {
          expanded.add(item.id)
          out.push({ ...item, children: filteredChildren })
        }
      }
      return out
    }
    return { filteredData: filterTree(data), searchExpandedIds: expanded }
  }, [data, searchQuery])

  const effectiveExpanded = useMemo(() => {
    if (!searchQuery.trim()) return expandedIds
    return new Set([...expandedIds, ...searchExpandedIds])
  }, [expandedIds, searchExpandedIds, searchQuery])

  const handleToggleExpand = (id: string, open: boolean) => {
    setExpandedIds((prev) => {
      const next = new Set(prev)
      if (open) next.add(id)
      else next.delete(id)
      return next
    })
  }

  const handleToggleCheck = (item: TreeViewItem, checked: boolean) => {
    const ids = collectDescendantIds(item)
    const next = new Set(checkedSet)
    if (checked) {
      ids.forEach((id) => next.add(id))
    } else {
      ids.forEach((id) => next.delete(id))
    }
    onCheckedChange?.([...next])
    onCheckChange?.(item, checked)
  }

  const handleScroll = () => {
    const container = scrollRef.current
    if (!container || !onReachEnd) return
    if (container.scrollHeight - container.scrollTop - container.clientHeight < 96) {
      onReachEnd()
    }
  }

  const renderIcon = (item: TreeViewItem, depth: number): ReactNode => {
    if (getIcon) return getIcon(item, depth)
    if (item.type && iconMap[item.type]) return iconMap[item.type]
    return item.children?.length ? (iconMap.folder ?? defaultIconMap.folder) : (iconMap.item ?? defaultIconMap.item)
  }

  const renderNodes = (items: TreeViewItem[], depth: number): ReactNode => (
    <ul
      role={depth === 0 ? 'tree' : 'group'}
      aria-label={depth === 0 ? 'Árvore' : undefined}
      className="m-0 list-none p-0"
    >
      {items.map((item) => {
        const hasChildren = !!item.children?.length
        const expanded = effectiveExpanded.has(item.id)
        const checkState = getCheckState(item, checkedSet)
        const collapsedCheckedCount =
          hasChildren && !expanded ? countCheckedDescendants(item, checkedSet) : 0
        return (
          <li
            key={item.id}
            role="treeitem"
            aria-expanded={hasChildren ? expanded : undefined}
            aria-selected={checkState !== 'unchecked'}
          >
            <div
              title={getItemPath(item, parentMap)}
              onClick={() => {
                if (showCheckboxes) handleToggleCheck(item, checkState !== 'checked')
              }}
              className={cn(
                'flex min-h-8 cursor-pointer items-center gap-1.5 rounded-md px-1 py-1 text-sm select-none hover:bg-muted',
                checkState === 'checked' && 'bg-muted/60',
              )}
              style={{ paddingLeft: `${depth * 1.25 + 0.25}rem` }}
            >
              {hasChildren ? (
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-xs"
                  aria-label={expanded ? `Recolher ${item.name}` : `Expandir ${item.name}`}
                  aria-expanded={expanded}
                  onClick={(event) => {
                    event.stopPropagation()
                    handleToggleExpand(item.id, !expanded)
                  }}
                  className="shrink-0"
                >
                  <ChevronRight
                    className={cn('size-3.5 transition-transform', expanded && 'rotate-90')}
                    aria-hidden="true"
                  />
                </Button>
              ) : (
                <span className="size-6 shrink-0" aria-hidden="true" />
              )}
              {showCheckboxes && (
                <Checkbox
                  checked={checkState === 'checked'}
                  indeterminate={checkState === 'indeterminate'}
                  onCheckedChange={(next) => handleToggleCheck(item, next === true)}
                  onClick={(event) => event.stopPropagation()}
                  aria-label={item.name}
                  className="shrink-0"
                />
              )}
              <span className="flex shrink-0 items-center" aria-hidden="true">
                {renderIcon(item, depth)}
              </span>
              <span className="min-w-0 flex-1 truncate font-medium">{item.name}</span>
              {item.hint && (
                <small className="shrink-0 text-muted-foreground">
                  <code>{item.hint}</code>
                </small>
              )}
              {hasChildren && !expanded && collapsedCheckedCount > 0 && (
                <span className="mr-1 shrink-0 rounded-full bg-secondary px-2 py-0.5 text-xs font-semibold text-secondary-foreground">
                  {collapsedCheckedCount} selecionado{collapsedCheckedCount === 1 ? '' : 's'}
                </span>
              )}
            </div>
            {hasChildren && expanded && renderNodes(item.children!, depth + 1)}
          </li>
        )
      })}
    </ul>
  )

  return (
    <div className={cn('flex flex-col gap-2', className)}>
      {(showSearch || showExpandAll) && (
        <div className="flex items-center gap-2">
          {showSearch && (
            <div className="relative flex-1">
              <Search
                className="absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground"
                aria-hidden="true"
              />
              <input
                type="search"
                value={searchQuery}
                autoComplete="off"
                placeholder={searchPlaceholder}
                aria-label={searchPlaceholder}
                onChange={(event) => setSearchQuery(event.target.value)}
                className="h-9 w-full rounded-md border border-input bg-transparent pr-2 pl-8 text-sm outline-none placeholder:text-muted-foreground focus-visible:border-ring"
              />
            </div>
          )}
          {showExpandAll && (
            <div className="flex shrink-0 gap-1">
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => setExpandedIds(new Set(getAllFolderIds(data)))}
              >
                Expandir
              </Button>
              <Button type="button" variant="ghost" size="sm" onClick={() => setExpandedIds(new Set())}>
                Recolher
              </Button>
            </div>
          )}
        </div>
      )}
      {filteredData.length === 0 ? (
        <p className="px-1 py-3 text-sm text-muted-foreground">{emptyLabel}</p>
      ) : (
        <div ref={scrollRef} onScroll={handleScroll} className="max-h-64 overflow-auto py-1">{renderNodes(filteredData, 0)}</div>
      )}
    </div>
  )
}
