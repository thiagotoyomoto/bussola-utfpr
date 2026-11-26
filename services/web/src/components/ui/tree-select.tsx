import { useMemo, useState } from 'react'
import { ChevronsUpDownIcon } from 'lucide-react'
import { Button } from './button'
import { Popover, PopoverContent, PopoverTrigger } from './popover'
import TreeView, { flattenTreeIds, type TreeViewIconMap, type TreeViewItem } from './tree-view'
import type { ReactNode } from 'react'

export interface TreeSelectProps {
  data: TreeViewItem[]
  value: string[]
  onChange: (next: string[]) => void
  /** Texto do gatilho quando nada está selecionado (permite vazio). */
  placeholder?: string
  searchPlaceholder?: string
  emptyLabel?: string
  selectAllLabel?: string
  clearLabel?: string
  disabled?: boolean
  ariaLabel?: string
  loading?: boolean
  loadingLabel?: string
  /** Texto do gatilho quando há seleção (default: "N selecionadas"). */
  describeSelected?: (count: number) => string
  showExpandAll?: boolean
  iconMap?: TreeViewIconMap
  getIcon?: (item: TreeViewItem, depth: number) => ReactNode
}

function defaultDescribeSelected(count: number): string {
  return `${count} selecionada${count === 1 ? '' : 's'}`
}

/**
 * Dropdown genérico com árvore + checkboxes (Popover + TreeView).
 * Espelha a API do `MultiSelect` para troca direta nos filtros.
 */
export default function TreeSelect({
  data,
  value,
  onChange,
  placeholder = 'Nenhum filtro',
  searchPlaceholder = 'Buscar...',
  emptyLabel = 'Nenhum resultado para a busca.',
  selectAllLabel = 'Selecionar todas',
  clearLabel = 'Desmarcar todas',
  disabled = false,
  ariaLabel,
  loading = false,
  loadingLabel = 'Carregando...',
  describeSelected = defaultDescribeSelected,
  showExpandAll = true,
  iconMap,
  getIcon,
}: TreeSelectProps) {
  const [open, setOpen] = useState(false)

  const allIds = useMemo(() => flattenTreeIds(data), [data])

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        render={
          <Button
            type="button"
            variant="outline"
            disabled={disabled}
            aria-label={ariaLabel}
            className="w-full justify-between font-normal"
          />
        }
      >
        <span className={value.length === 0 ? 'text-muted-foreground' : undefined}>
          {value.length === 0 ? placeholder : describeSelected(value.length)}
        </span>
        <ChevronsUpDownIcon className="size-4 shrink-0 opacity-50" aria-hidden="true" />
      </PopoverTrigger>
      <PopoverContent align="start" className="w-(--anchor-width) p-2">
        {loading ? (
          <p role="status" className="px-1 py-3 text-sm text-muted-foreground">
            {loadingLabel}
          </p>
        ) : (
          <>
            {/* `key` reseta a busca/expansão a cada abertura, como o MultiSelect faz com a query. */}
            <TreeView
              key={open ? 'open' : 'closed'}
              data={data}
              value={value}
              onCheckedChange={onChange}
              searchPlaceholder={searchPlaceholder}
              emptyLabel={emptyLabel}
              showExpandAll={showExpandAll}
              iconMap={iconMap}
              getIcon={getIcon}
            />
            <div className="flex flex-wrap gap-1.5 pt-1">
              <Button type="button" variant="ghost" size="sm" onClick={() => onChange(allIds)}>
                {selectAllLabel}
              </Button>
              <Button type="button" variant="ghost" size="sm" onClick={() => onChange([])}>
                {clearLabel}
              </Button>
            </div>
          </>
        )}
      </PopoverContent>
    </Popover>
  )
}
