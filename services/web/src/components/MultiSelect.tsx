import { useMemo, useRef, useState } from 'react'
import { ChevronsUpDownIcon } from 'lucide-react'
import { Button } from './ui/button'
import { Checkbox } from './ui/checkbox'
import { Popover, PopoverContent, PopoverTrigger } from './ui/popover'

export interface MultiSelectOption {
  id: string
  /** Texto principal (nome completo, sem truncar). */
  label: string
  /** Texto auxiliar (ex.: trecho do UUID). */
  hint?: string
  /** Tooltip do item (ex.: UUID completo). */
  title?: string
}

interface MultiSelectProps {
  options: MultiSelectOption[]
  value: string[]
  onChange: (next: string[]) => void
  /** Texto do gatilho quando nada está selecionado (permite vazio). */
  placeholder?: string
  searchPlaceholder?: string
  emptyLabel?: string
  selectAllLabel?: string
  clearLabel?: string
  /** Esconde o botão "Selecionar todas" (ex.: lista paginada no servidor). */
  showSelectAll?: boolean
  disabled?: boolean
  id?: string
  ariaLabel?: string
  /** Classe extra aplicada ao botão do gatilho. */
  triggerClassName?: string
  /** Texto do gatilho quando há seleção (default: "N unidades selecionadas"). */
  describeSelected?: (count: number) => string
  /**
   * Busca controlada pelo pai (ex.: autocomplete no servidor).
   * Quando `onSearchChange` é informado, a lista não é filtrada
   * localmente: `options` já vêm filtradas.
   */
  searchValue?: string
  onSearchChange?: (value: string) => void
  loading?: boolean
  loadingLabel?: string
  /**
   * Scroll infinito: com `hasMore`, rolar até o fim da lista chama
   * `onReachEnd`. `loadingMore` mantém os itens e mostra o indicador.
   */
  hasMore?: boolean
  onReachEnd?: () => void
  loadingMore?: boolean
  loadingMoreLabel?: string
  footerLabel?: string | null
}

function selectedLabel(count: number): string {
  return `${count} unidade${count === 1 ? '' : 's'} selecionada${count === 1 ? '' : 's'}`
}

/**
 * Multi-select com `popover` + `checkbox` do shadcn.
 * Permite nenhum valor selecionado (gatilho mostra o `placeholder`).
 */
export default function MultiSelect({
  options,
  value,
  onChange,
  placeholder = 'Todas as unidades (nenhum filtro)',
  searchPlaceholder = 'Buscar...',
  emptyLabel = 'Nenhum resultado para a busca.',
  selectAllLabel = 'Selecionar todas',
  clearLabel = 'Desmarcar todas',
  showSelectAll = true,
  disabled = false,
  id,
  ariaLabel,
  triggerClassName,
  describeSelected = selectedLabel,
  searchValue,
  onSearchChange,
  loading = false,
  loadingLabel = 'Carregando...',
  hasMore = false,
  onReachEnd,
  loadingMore = false,
  loadingMoreLabel = 'Carregando mais...',
  footerLabel = null,
}: MultiSelectProps) {
  const [open, setOpen] = useState(false)
  const [internalQuery, setInternalQuery] = useState('')
  const listRef = useRef<HTMLUListElement>(null)
  const controlledSearch = onSearchChange !== undefined
  const query = controlledSearch ? (searchValue ?? '') : internalQuery
  const setQuery = (next: string) => {
    if (!controlledSearch) setInternalQuery(next)
    onSearchChange?.(next)
  }

  const selected = useMemo(() => new Set(value), [value])

  const filtered = useMemo(() => {
    if (controlledSearch) return options
    const normalized = query.trim().toLocaleLowerCase('pt-BR')
    if (!normalized) return options
    return options.filter((option) =>
      `${option.label} ${option.hint ?? ''}`.toLocaleLowerCase('pt-BR').includes(normalized),
    )
  }, [options, query, controlledSearch])

  const toggle = (id: string, checked: boolean) => {
    if (checked) {
      if (!selected.has(id)) onChange([...value, id])
    } else {
      onChange(value.filter((item) => item !== id))
    }
  }

  const handleListScroll = () => {
    const list = listRef.current
    if (!list || !onReachEnd || !hasMore || loading || loadingMore) return
    if (list.scrollHeight - list.scrollTop - list.clientHeight < 96) {
      onReachEnd()
    }
  }

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        setOpen(next)
        if (!next) setQuery('')
      }}
    >
      <PopoverTrigger
        render={
          <Button
            id={id}
            type="button"
            variant="outline"
            disabled={disabled}
            aria-label={ariaLabel}
            className={`w-full justify-between font-normal${triggerClassName ? ` ${triggerClassName}` : ''}`}
          />
        }
      >
        <span className={value.length === 0 ? 'text-muted-foreground' : undefined}>
          {value.length === 0 ? placeholder : describeSelected(value.length)}
        </span>
        <ChevronsUpDownIcon className="size-4 shrink-0 opacity-50" aria-hidden="true" />
      </PopoverTrigger>
      <PopoverContent align="start" className="w-(--anchor-width) p-2">
        <input
          type="search"
          value={query}
          autoComplete="off"
          placeholder={searchPlaceholder}
          aria-label={searchPlaceholder}
          onChange={(event) => setQuery(event.target.value)}
          className="h-9 w-full rounded-md border border-input bg-transparent px-2.5 text-sm outline-none placeholder:text-muted-foreground focus-visible:border-ring"
        />
        <div className="flex flex-wrap gap-1.5 pt-1">
          {showSelectAll && (
            <Button type="button" variant="ghost" size="sm" onClick={() => onChange(options.map((option) => option.id))}>
              {selectAllLabel}
            </Button>
          )}
          <Button type="button" variant="ghost" size="sm" onClick={() => onChange([])}>
            {clearLabel}
          </Button>
        </div>
        {loading ? (
          <p role="status" className="px-1 py-3 text-sm text-muted-foreground">{loadingLabel}</p>
        ) : filtered.length === 0 && !loadingMore ? (
          <p className="px-1 py-3 text-sm text-muted-foreground">{emptyLabel}</p>
        ) : (
          <ul ref={listRef} onScroll={handleListScroll} className="grid max-h-64 gap-0.5 overflow-auto py-1">
            {filtered.map((option) => {
              const checked = selected.has(option.id)
              return (
                <li key={option.id}>
                  <div
                    onClick={() => toggle(option.id, !checked)}
                    title={option.title}
                    className="flex cursor-pointer items-start gap-2 rounded-md px-1.5 py-1.5 text-sm hover:bg-muted"
                  >
                    <Checkbox
                      checked={checked}
                      onCheckedChange={(next) => toggle(option.id, next === true)}
                      onClick={(event) => event.stopPropagation()}
                      aria-label={option.label}
                      className="mt-0.5"
                    />
                    <span className="min-w-0">
                      <strong className="font-medium">{option.label}</strong>{' '}
                      {option.hint && (
                        <small className="text-muted-foreground">
                          <code>{option.hint}</code>
                        </small>
                      )}
                    </span>
                  </div>
                </li>
              )
            })}
          </ul>
        )}
        {loadingMore && (
          <p role="status" className="px-1 py-2 text-sm text-muted-foreground">{loadingMoreLabel}</p>
        )}
        {!loading && footerLabel && filtered.length > 0 && (
          <p className="px-1 pt-1 text-xs text-muted-foreground">{footerLabel}</p>
        )}
      </PopoverContent>
    </Popover>
  )
}
