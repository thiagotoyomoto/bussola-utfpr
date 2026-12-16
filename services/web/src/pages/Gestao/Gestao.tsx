import { useCallback, useMemo, useState, type FormEvent } from 'react'
import './Gestao.css'
import type { NavigateToPage } from '../../types'
import type { SearchGraphFilters, SearchListProfessor } from '../../lib/types'
import { ApiError, fetchJson } from '../../lib/api'
import { useOrganizations } from '../../hooks/useOrganizations'
import { useOrganizationalUnits } from '../../hooks/useOrganizationalUnits'
import { useSearchList } from '../../hooks/useSearchList'
import { ConfirmDeleteDialog } from '../../components/ConfirmDeleteDialog'
import { Skeleton } from '../../components/ui/skeleton'
import { createTeacherColumns } from './columns'
import { DataTable } from './data-table'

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

function Gestao({ onNavigate }: { onNavigate: NavigateToPage }) {
  const [query, setQuery] = useState('')
  const [availability, setAvailability] = useState('todas')
  const [reloadToken, setReloadToken] = useState(0)
  const [professorToRemove, setProfessorToRemove] = useState<SearchListProfessor | null>(null)
  const [removingProfessorId, setRemovingProfessorId] = useState<string | null>(null)
  const [removeError, setRemoveError] = useState<string | null>(null)
  const [removeStatus, setRemoveStatus] = useState('')
  const { organizations, loading: organizationsLoading, error: organizationsError } = useOrganizations()
  const {
    units,
    loading: unitsLoading,
    error: unitsError,
  } = useOrganizationalUnits(organizations.map((organization) => organization.id))
  const departmentUnitIds = useMemo(
    () => units.filter(isDainfUnit).map((unit) => unit.id),
    [units],
  )
  const listFilters = useMemo(
    () => ({ ...EMPTY_FILTERS, organizationalUnitIds: departmentUnitIds }),
    [departmentUnitIds],
  )
  const {
    professors,
    metadata,
    loading: professorsLoading,
    error: professorsError,
  } = useSearchList({
    filters: listFilters,
    page: 1,
    pageSize: 100,
    reloadToken,
    enabled: !organizationsLoading && !unitsLoading && departmentUnitIds.length > 0,
  })
  const normalizedQuery = query.trim().toLocaleLowerCase('pt-BR')
  const filteredProfessors = useMemo(
    () =>
      professors.filter((professor) => {
        const matchesName = professor.name.toLocaleLowerCase('pt-BR').includes(normalizedQuery)
        const matchesAvailability =
          availability === 'todas' ||
          (availability === 'sim' && professor.available === true) ||
          (availability === 'nao' && professor.available === false)
        return matchesName && matchesAvailability
      }),
    [professors, normalizedQuery, availability],
  )
  const handleRemoveProfessor = useCallback((professor: SearchListProfessor) => {
    setRemoveError(null)
    setRemoveStatus('')
    setProfessorToRemove(professor)
  }, [])
  const handleConfirmRemoveProfessor = useCallback(async () => {
    if (!professorToRemove || removingProfessorId !== null) return
    const professor = professorToRemove
    setRemovingProfessorId(professor.id)
    setRemoveError(null)
    setRemoveStatus('')
    try {
      await fetchJson<unknown>(`/registry/v1/professor/${encodeURIComponent(professor.id)}`, {
        method: 'DELETE',
        credentials: 'include',
      })
      setRemoveStatus(`${professor.name} foi removido com sucesso.`)
      setProfessorToRemove(null)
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
  const availableCount = professors.filter((professor) => professor.available === true).length
  const topicCount = professors.reduce(
    (total, professor) => total + (professor.themes?.filter((theme) => theme.active !== false).length ?? 0),
    0,
  )
  const totalCount = metadata.total
  const availabilityRate =
    totalCount > 0 && professors.length > 0
      ? Math.round((availableCount / professors.length) * 100)
      : null
  const loading = organizationsLoading || unitsLoading || professorsLoading
  const loadError = organizationsError ?? unitsError ?? professorsError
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
            onClick={() => onNavigate('gestao-docentes')}
          >
            Adicionar / remover docentes
          </button>
        </header>

        <div
          className="management-stats"
          role="group"
          aria-label="Indicadores do departamento DAINF"
          aria-busy={loading}
        >
          <article className="management-stat">
            <div className="management-stat__heading"><h2>Taxa de disponibilidade</h2></div>
            <div className="management-stat__value">
              {loading ? (
                <div className="flex h-[3.75rem] items-center" aria-hidden="true">
                  <Skeleton className="h-10 w-20" />
                </div>
              ) : (
                `${availabilityRate ?? '—'}${availabilityRate === null ? '' : '%'}`
              )}
            </div>
            <div className="management-stat__description">
              {loading ? (
                <div className="flex h-12 flex-col justify-center gap-2" aria-hidden="true">
                  <Skeleton className="h-4 w-full max-w-60" />
                  <Skeleton className="h-4 w-2/3 max-w-40" />
                </div>
              ) : (
                `${availableCount} de ${professors.length} docentes com disponibilidade informada.`
              )}
            </div>
          </article>
          <article className="management-stat">
            <div className="management-stat__heading"><h2>Docentes cadastrados</h2></div>
            <div className="management-stat__value">
              {loading ? (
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
              {loading ? (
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
          onSubmit={(event: FormEvent<HTMLFormElement>) => event.preventDefault()}
        >
          <label className="management-search" htmlFor="management-search">
            <span className="visually-hidden">Buscar docente</span>
            <input
              id="management-search"
              type="search"
              name="q"
              placeholder="Buscar por docente..."
              value={query}
              onChange={(event) => setQuery(event.target.value)}
            />
          </label>
          <label className="visually-hidden" htmlFor="availability-filter">
            Filtrar por disponibilidade para orientação
          </label>
          <select
            id="availability-filter"
            name="disponibilidade"
            value={availability}
            onChange={(event) => setAvailability(event.target.value)}
          >
            <option value="todas">Disponibilidade: Todas</option>
            <option value="sim">Disponível: Sim</option>
            <option value="nao">Disponível: Não</option>
          </select>
        </form>
        <p
          className="sr-only"
          role="status"
          aria-live="polite"
          aria-label={loading ? 'Carregando docentes...' : undefined}
        >
          {loading
            ? null
            : `${filteredProfessors.length} ${filteredProfessors.length === 1 ? 'docente encontrado' : 'docentes encontrados'}.`}
        </p>
        {removeStatus && (
          <p className="teacher-table__state" role="status" aria-live="polite">
            {removeStatus}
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
            data={filteredProfessors}
            loading={loading}
            caption="Temas ofertados e disponibilidade de cada docente. A API atual não fornece a data da última atualização."
            emptyMessage={
              professors.length === 0
                ? 'Nenhum docente cadastrado neste departamento.'
                : 'Nenhum docente corresponde aos filtros selecionados.'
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
      </section>
    </main>
  )
}

export default Gestao
