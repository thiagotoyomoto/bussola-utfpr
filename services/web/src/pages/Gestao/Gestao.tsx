import { useCallback, useMemo, useState, type FormEvent } from 'react'
import { Search } from 'lucide-react'
import './Gestao.css'
import type { NavigateToPage } from '../../types'
import type {
  SearchGraphFilters,
  SearchListProfessor,
  SearchListSortField,
  SearchListSortOrder,
} from '../../lib/types'
import { ApiError, fetchJson } from '../../lib/api'
import { useOrganizations } from '../../hooks/useOrganizations'
import { useOrganizationalUnits } from '../../hooks/useOrganizationalUnits'
import { useSearchList } from '../../hooks/useSearchList'
import { AddTeachersDialog } from '../../components/AddTeachersDialog'
import { ConfirmDeleteDialog } from '../../components/ConfirmDeleteDialog'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '../../components/ui/select'
import { Skeleton } from '../../components/ui/skeleton'
import { createTeacherColumns } from './columns'
import { DataTable } from '../../components/data-table'

const EMPTY_FILTERS: SearchGraphFilters = {
  knowledgeAreaIds: [],
  organizationIds: [],
  organizationalUnitIds: [],
  available: null,
  publicationTitle: '',
  publicationYearMin: '',
  publicationYearMax: '',
  professorName: '',
  themeTitle: '',
}

function isDainfUnit(unit: { acronym: string; name: string }): boolean {
  return `${unit.acronym} ${unit.name}`.toLocaleLowerCase('pt-BR').includes('dainf')
}

interface GestaoFilterValues {
  query: string
  availability: string
  themeCountMin: string
  themeCountMax: string
  sortField: SearchListSortField
  sortOrder: SearchListSortOrder
}

const INITIAL_APPLIED_FILTERS: GestaoFilterValues = {
  query: '',
  availability: 'todas',
  themeCountMin: '',
  themeCountMax: '',
  sortField: 'name',
  sortOrder: 'asc',
}

function Gestao({ onNavigate }: { onNavigate: NavigateToPage }) {
  const [query, setQuery] = useState('')
  const [availability, setAvailability] = useState('todas')
  const [themeCountMin, setThemeCountMin] = useState('')
  const [themeCountMax, setThemeCountMax] = useState('')
  const [sortField, setSortField] = useState<SearchListSortField>('name')
  const [sortOrder, setSortOrder] = useState<SearchListSortOrder>('asc')
  const [appliedFilters, setAppliedFilters] = useState<GestaoFilterValues>(INITIAL_APPLIED_FILTERS)
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const [reloadToken, setReloadToken] = useState(0)
  const [addDialogOpen, setAddDialogOpen] = useState(false)
  const [professorToRemove, setProfessorToRemove] = useState<SearchListProfessor | null>(null)
  const [removingProfessorId, setRemovingProfessorId] = useState<string | null>(null)
  const [removeError, setRemoveError] = useState<string | null>(null)
  const [status, setStatus] = useState('')
  const { organizations, loading: organizationsLoading, error: organizationsError } = useOrganizations()
  const {
    units,
    loading: unitsLoading,
    error: unitsError,
  } = useOrganizationalUnits(organizations.map((organization) => organization.id))
  const departmentUnits = useMemo(() => units.filter(isDainfUnit), [units])
  const departmentUnitIds = useMemo(
    () => departmentUnits.map((unit) => unit.id),
    [departmentUnits],
  )
  const summaryFilters = useMemo(
    () => ({ ...EMPTY_FILTERS, organizationalUnitIds: departmentUnitIds }),
    [departmentUnitIds],
  )
  const listFilters = useMemo(
    () => ({
      ...EMPTY_FILTERS,
      organizationalUnitIds: departmentUnitIds,
      professorName: appliedFilters.query,
      available:
        appliedFilters.availability === 'sim'
          ? true
          : appliedFilters.availability === 'nao'
            ? false
            : null,
      themeCountMin: appliedFilters.themeCountMin,
      themeCountMax: appliedFilters.themeCountMax,
    }),
    [departmentUnitIds, appliedFilters],
  )
  const listEnabled = !organizationsLoading && !unitsLoading && departmentUnitIds.length > 0
  const {
    professors,
    metadata,
    loading: professorsLoading,
    error: professorsError,
  } = useSearchList({
    filters: listFilters,
    page,
    pageSize,
    sort: appliedFilters.sortField,
    order: appliedFilters.sortOrder,
    reloadToken,
    enabled: listEnabled,
  })
  const {
    professors: summaryProfessors,
    metadata: summaryMetadata,
    loading: summaryLoading,
    error: summaryError,
  } = useSearchList({
    filters: summaryFilters,
    page: 1,
    pageSize: 100,
    reloadToken,
    enabled: listEnabled,
  })
  const hasActiveFilters =
    appliedFilters.query !== '' ||
    appliedFilters.availability !== 'todas' ||
    appliedFilters.themeCountMin !== '' ||
    appliedFilters.themeCountMax !== ''

  const handleSearch = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setAppliedFilters({
      query: query.trim(),
      availability,
      themeCountMin: themeCountMin.trim(),
      themeCountMax: themeCountMax.trim(),
      sortField,
      sortOrder,
    })
    setPage(1)
    setReloadToken((token) => token + 1)
  }
  const handleTeachersAdded = useCallback((message: string) => {
    setStatus(message)
    setRemoveError(null)
    setPage(1)
    setReloadToken((token) => token + 1)
  }, [])
  const handleRemoveProfessor = useCallback((professor: SearchListProfessor) => {
    setRemoveError(null)
    setStatus('')
    setProfessorToRemove(professor)
  }, [])
  const handleConfirmRemoveProfessor = useCallback(async () => {
    if (!professorToRemove || removingProfessorId !== null) return
    const professor = professorToRemove
    setRemovingProfessorId(professor.id)
    setRemoveError(null)
    setStatus('')
    try {
      await fetchJson<unknown>(`/registry/v1/professor/${encodeURIComponent(professor.id)}`, {
        method: 'DELETE',
        credentials: 'include',
      })
      setStatus(`${professor.name} foi removido com sucesso.`)
      setProfessorToRemove(null)
      setPage(1)
      setReloadToken((token) => token + 1)
    } catch (error) {
      setRemoveError(
        error instanceof ApiError
          ? error.message
          : 'Não foi possível remover o docente. Tente novamente.',
      )
      setProfessorToRemove(null)
    } finally {
      setRemovingProfessorId(null)
    }
  }, [professorToRemove, removingProfessorId])
  const columns = useMemo(
    () =>
      createTeacherColumns({
        onNavigate,
        onRemove: handleRemoveProfessor,
        removingProfessorId,
      }),
    [onNavigate, handleRemoveProfessor, removingProfessorId],
  )
  const availableCount = summaryProfessors.filter((professor) => professor.available === true).length
  const topicCount = summaryProfessors.reduce(
    (total, professor) => total + (professor.themes?.filter((theme) => theme.active !== false).length ?? 0),
    0,
  )
  const totalCount = summaryMetadata.total
  const availabilityRate =
    summaryMetadata.total > 0 && summaryProfessors.length > 0
      ? Math.round((availableCount / summaryProfessors.length) * 100)
      : null
  const loading = organizationsLoading || unitsLoading || professorsLoading
  const statsLoading = organizationsLoading || unitsLoading || summaryLoading
  const loadError = organizationsError ?? unitsError ?? professorsError ?? summaryError
  const noDepartmentUnit = !loading && !loadError && departmentUnitIds.length === 0

  return (
    <main className="gestao-dashboard" id="main-content" tabIndex={-1}>
      <section className="management-panel" aria-labelledby="management-title">
        <header className="management-heading">
          <div className="management-heading__identity">
            <img src="/bussola.png" alt="" aria-hidden="true" />
            <div>
              <h1 id="management-title">Gestão de orientação</h1>
              <p>Indicadores dos docentes do departamento DAINF.</p>
            </div>
          </div>
          <button
            className="report-button"
            type="button"
            onClick={() => setAddDialogOpen(true)}
          >
            Adicionar docente(s)
          </button>
        </header>

        <div
          className="management-stats"
          role="group"
          aria-label="Indicadores do departamento DAINF"
          aria-busy={statsLoading}
        >
          <article className="management-stat">
            <div className="management-stat__heading"><h2>Taxa de disponibilidade</h2></div>
            <div className="management-stat__value">
              {statsLoading ? (
                <div className="flex h-[3.75rem] items-center" aria-hidden="true">
                  <Skeleton className="h-10 w-20" />
                </div>
              ) : (
                `${availabilityRate ?? '—'}${availabilityRate === null ? '' : '%'}`
              )}
            </div>
            <div className="management-stat__description">
              {statsLoading ? (
                <div className="flex h-12 flex-col justify-center gap-2" aria-hidden="true">
                  <Skeleton className="h-4 w-full max-w-60" />
                  <Skeleton className="h-4 w-2/3 max-w-40" />
                </div>
              ) : (
                `${availableCount} de ${summaryProfessors.length} docentes com disponibilidade informada.`
              )}
            </div>
          </article>
          <article className="management-stat">
            <div className="management-stat__heading"><h2>Docentes cadastrados</h2></div>
            <div className="management-stat__value">
              {statsLoading ? (
                <div className="flex h-[3.75rem] items-center" aria-hidden="true">
                  <Skeleton className="h-10 w-12" />
                </div>
              ) : (
                totalCount
              )}
            </div>
            <div className="management-stat__description">Docentes do departamento no painel.</div>
          </article>
          <article className="management-stat">
            <div className="management-stat__heading"><h2>Temas ofertados</h2></div>
            <div className="management-stat__value">
              {statsLoading ? (
                <div className="flex h-[3.75rem] items-center" aria-hidden="true">
                  <Skeleton className="h-10 w-12" />
                </div>
              ) : (
                topicCount
              )}
            </div>
            <div className="management-stat__description">Quantidade de temas de TCC cadastrados pelos docentes.</div>
          </article>
        </div>

        <form
          className="management-filters"
          role="search"
          onSubmit={handleSearch}
        >
          <div className="management-filter-field management-filter-field--search">
            <label className="management-filter-label" htmlFor="management-search">
              Buscar docente
            </label>
            <div className="management-search">
              <input
                id="management-search"
                type="search"
                name="q"
                placeholder="Digite o nome do docente..."
                value={query}
                onChange={(event) => setQuery(event.target.value)}
              />
            </div>
          </div>
          <div className="management-filter-field">
            <label className="management-filter-label" htmlFor="availability-filter">
              Disponibilidade
            </label>
            <Select
              name="disponibilidade"
              value={availability}
              onValueChange={(value) => {
                if (value !== null) setAvailability(value)
              }}
            >
              <SelectTrigger id="availability-filter" className="management-select">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="todas">Todas</SelectItem>
                <SelectItem value="sim">Sim</SelectItem>
                <SelectItem value="nao">Não</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <fieldset className="management-filter-group">
            <legend className="management-filter-label">Temas</legend>
            <div className="management-filter-group__fields">
              <div className="management-filter-field">
                <label className="management-filter-label" htmlFor="theme-count-min">
                  Min
                </label>
                <input
                  id="theme-count-min"
                  className="management-number"
                  type="number"
                  name="theme_count_min"
                  min={0}
                  step={1}
                  inputMode="numeric"
                  placeholder="0"
                  value={themeCountMin}
                  onChange={(event) => setThemeCountMin(event.target.value)}
                />
              </div>
              <div className="management-filter-field">
                <label className="management-filter-label" htmlFor="theme-count-max">
                  Max
                </label>
                <input
                  id="theme-count-max"
                  className="management-number"
                  type="number"
                  name="theme_count_max"
                  min={0}
                  step={1}
                  inputMode="numeric"
                  placeholder="0"
                  value={themeCountMax}
                  onChange={(event) => setThemeCountMax(event.target.value)}
                />
              </div>
            </div>
          </fieldset>
          <div className="management-filter-field">
            <label className="management-filter-label" htmlFor="sort-field">
              Ordenar por
            </label>
            <Select
              name="sort"
              value={sortField}
              onValueChange={(value) => {
                if (value !== null) setSortField(value as SearchListSortField)
              }}
            >
              <SelectTrigger id="sort-field" className="management-select">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="name">Nome</SelectItem>
                <SelectItem value="theme_count">Temas ofertados</SelectItem>
                <SelectItem value="availability">Disponibilidade</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div className="management-filter-field">
            <label className="management-filter-label" htmlFor="sort-order">
              Ordem
            </label>
            <Select
              name="order"
              value={sortOrder}
              onValueChange={(value) => {
                if (value !== null) setSortOrder(value as SearchListSortOrder)
              }}
            >
              <SelectTrigger id="sort-order" className="management-select">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="asc">Crescente</SelectItem>
                <SelectItem value="desc">Decrescente</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <button
            type="submit"
            className="management-search-button"
            aria-label="Buscar docentes"
            title="Buscar docentes"
          >
            <Search aria-hidden="true" />
          </button>
        </form>
        <p
          className="sr-only"
          role="status"
          aria-live="polite"
          aria-label={loading ? 'Carregando docentes...' : undefined}
        >
          {loading
            ? null
            : `${metadata.total} ${metadata.total === 1 ? 'docente encontrado' : 'docentes encontrados'}.`}
        </p>
        {status && (
          <p className="teacher-table__state" role="status" aria-live="polite">
            {status}
          </p>
        )}
        {removeError && (
          <p className="teacher-table__state" role="alert">
            {removeError}
          </p>
        )}

        {loadError && !loading && (
          <p className="teacher-table__state" role="alert">{loadError.message}</p>
        )}
        {noDepartmentUnit && (
          <p className="teacher-table__state" role="status">
            A API não retornou uma unidade organizacional do DAINF.
          </p>
        )}
        {!loadError && !noDepartmentUnit && (
          <DataTable
            columns={columns}
            data={professors}
            loading={loading}
            regionLabel="Docentes, temas ofertados e disponibilidade"
            itemLabel={{
              singular: 'docente',
              plural: 'docentes',
              empty: 'Nenhum docente para exibir.',
            }}
            serverPagination={{
              page,
              pageSize,
              total: metadata.total,
              onPageChange: setPage,
              onPageSizeChange: (nextPageSize) => {
                setPageSize(nextPageSize)
                setPage(1)
              },
            }}
            caption="Temas ofertados e disponibilidade de cada docente. A API atual não fornece a data da última atualização."
            emptyMessage={
              hasActiveFilters
                ? 'Nenhum docente corresponde aos filtros selecionados.'
                : 'Nenhum docente cadastrado neste departamento.'
            }
          />
        )}
        <ConfirmDeleteDialog
          open={professorToRemove !== null}
          onOpenChange={(open) => {
            if (!open) setProfessorToRemove(null)
          }}
          professorName={professorToRemove?.name ?? ''}
          loading={removingProfessorId !== null}
          onConfirm={handleConfirmRemoveProfessor}
        />
        <AddTeachersDialog
          open={addDialogOpen}
          onOpenChange={setAddDialogOpen}
          units={departmentUnits}
          unitsLoading={organizationsLoading || unitsLoading}
          unitsError={organizationsError?.message ?? unitsError?.message ?? null}
          onAdded={handleTeachersAdded}
        />
      </section>
    </main>
  )
}

export default Gestao
