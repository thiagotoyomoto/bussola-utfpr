import { useMemo, useState, type ReactNode } from 'react'
import { Building2, ChevronsUpDownIcon, FolderOpen, Search } from 'lucide-react'
import { Button } from './ui/button'
import { Popover, PopoverContent, PopoverTrigger } from './ui/popover'
import TreeView, { type TreeViewItem } from './ui/tree-view'
import {
  buildOrganizationalUnitTree,
  isUnitTypeGroupId,
} from '../lib/organizationalUnitTree'
import type { OrganizationalUnit } from '../lib/types'

function unitTreeIcon(item: TreeViewItem): ReactNode {
  if (item.children?.length) {
    return <FolderOpen className="size-4 shrink-0 text-primary/70" aria-hidden="true" />
  }
  return <Building2 className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
}

export interface OrganizationalUnitTreeSelectProps {
  units: OrganizationalUnit[]
  value: string[]
  onChange: (next: string[]) => void
  placeholder?: string
  searchPlaceholder?: string
  emptyLabel?: string
  ariaLabel?: string
  disabled?: boolean
  loading?: boolean
  loadingLabel?: string
  /** Busca controlada pelo pai (servidor): a lista já vem filtrada. */
  searchValue?: string
  onSearchChange?: (value: string) => void
  clearLabel?: string
  describeSelected?: (count: number) => string
}

/**
 * Dropdown de unidades organizacionais agrupadas por tipo.
 * O servidor filtra (`q`) e pagina; o cliente só agrupa o que já carregou.
 * Marcar um tipo marca todas as suas unidades (cascata); ids de
 * agrupamento (`type:*`) nunca vazam para o `value`.
 */
export default function OrganizationalUnitTreeSelect({
  units,
  value,
  onChange,
  placeholder = 'Todas as unidades (nenhum filtro)',
  searchPlaceholder = 'Buscar unidade...',
  emptyLabel = 'Nenhuma unidade para a busca.',
  ariaLabel = 'Filtrar por unidades organizacionais',
  disabled = false,
  loading = false,
  loadingLabel = 'Buscando unidades...',
  searchValue = '',
  onSearchChange,
  clearLabel = 'Desmarcar todas',
  describeSelected = (count) => `${count} unidade${count === 1 ? '' : 's'} selecionada${count === 1 ? '' : 's'}`,
}: OrganizationalUnitTreeSelectProps) {
  const [open, setOpen] = useState(false)
  const tree = useMemo(() => buildOrganizationalUnitTree(units), [units])

  const handleCheckedChange = (next: string[]) => {
    onChange(next.filter((id) => !isUnitTypeGroupId(id)))
  }

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        setOpen(next)
        if (!next) onSearchChange?.('')
      }}
    >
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
        {loading && units.length === 0 ? (
          <p role="status" className="px-1 py-3 text-sm text-muted-foreground">
            {loadingLabel}
          </p>
        ) : (
          <>
            <div className="relative">
              <Search
                className="absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground"
                aria-hidden="true"
              />
              <input
                type="search"
                value={searchValue}
                autoComplete="off"
                placeholder={searchPlaceholder}
                aria-label={searchPlaceholder}
                onChange={(event) => onSearchChange?.(event.target.value)}
                className="h-9 w-full rounded-md border border-input bg-transparent pr-2 pl-8 text-sm outline-none placeholder:text-muted-foreground focus-visible:border-ring"
              />
            </div>
            {/* `key` reseta a expansão a cada abertura, como no TreeSelect. */}
            <TreeView
              key={open ? 'open' : 'closed'}
              data={tree}
              value={value}
              onCheckedChange={handleCheckedChange}
              searchPlaceholder={searchPlaceholder}
              emptyLabel={emptyLabel}
              showSearch={false}
              showExpandAll
              getIcon={unitTreeIcon}
            />
            <div className="flex flex-wrap gap-1.5 pt-1">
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
