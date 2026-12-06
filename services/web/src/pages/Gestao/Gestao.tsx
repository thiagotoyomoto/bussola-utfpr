import { useMemo, useState, type FormEvent } from 'react'
import './Gestao.css'
import type { NavigateToPage } from '../../types'
import type { SearchGraphFilters } from '../../lib/types'
import { useOrganizations } from '../../hooks/useOrganizations'
import { useOrganizationalUnits } from '../../hooks/useOrganizationalUnits'
import { useSearchList } from '../../hooks/useSearchList'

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
    enabled: !organizationsLoading && !unitsLoading && departmentUnitIds.length > 0,
  })
  const normalizedQuery = query.trim().toLocaleLowerCase('pt-BR')
  const filteredProfessors = professors.filter((professor) => {
    const matchesName = professor.name.toLocaleLowerCase('pt-BR').includes(normalizedQuery)
    const matchesAvailability =
      availability === 'todas' ||
      (availability === 'sim' && professor.available === true) ||
      (availability === 'nao' && professor.available === false)
    return matchesName && matchesAvailability
  })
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
            <p className="management-stat__value">{loading ? '…' : `${availabilityRate ?? '—'}${availabilityRate === null ? '' : '%'}`}</p>
            <p className="management-stat__description">
              {loading ? 'Carregando indicadores...' : `${availableCount} de ${professors.length} docentes com disponibilidade informada.`}
            </p>
          </article>
          <article className="management-stat">
            <div className="management-stat__heading"><h2>Docentes cadastrados</h2></div>
            <p className="management-stat__value">{loading ? '…' : totalCount}</p>
            <p className="management-stat__description">Docentes do departamento no painel.</p>
          </article>
          <article className="management-stat">
            <div className="management-stat__heading"><h2>Temas ofertados</h2></div>
            <p className="management-stat__value">{loading ? '…' : topicCount}</p>
            <p className="management-stat__description">Quantidade de temas de TCC cadastrados pelos docentes.</p>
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
        <p className="sr-only" role="status" aria-live="polite">
          {filteredProfessors.length}{' '}
          {filteredProfessors.length === 1 ? 'docente encontrado' : 'docentes encontrados'}.
        </p>

        {loading && (
          <p className="teacher-table__state" role="status" aria-live="polite" aria-busy="true">
            Carregando docentes...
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
        {!loading && !loadError && !noDepartmentUnit && (
          <div
            className="teacher-table-wrapper"
            role="region"
            aria-label="Docentes, temas ofertados e disponibilidade"
            tabIndex={0}
          >
            <table className="teacher-table">
              <caption className="visually-hidden">
                Temas ofertados e disponibilidade de cada docente. A API atual não fornece a data da última atualização.
              </caption>
              <thead>
                <tr>
                  <th scope="col">Docente</th>
                  <th scope="col">Temas ofertados</th>
                  <th scope="col">Disponibilidade</th>
                  <th scope="col">Última atualização</th>
                  <th scope="col">Ações</th>
                </tr>
              </thead>
              <tbody>
                {filteredProfessors.map((professor) => {
                  const activeTopics = professor.themes?.filter((theme) => theme.active !== false).length ?? 0
                  const available = professor.available === true
                  const unavailable = professor.available === false
                  return (
                    <tr key={professor.id}>
                      <th scope="row">{professor.name}</th>
                      <td>{activeTopics}</td>
                      <td>
                        <span className={`vacancy-badge${unavailable ? ' vacancy-badge--muted' : ''}`}>
                          {available ? 'Sim' : unavailable ? 'Não' : 'Não informado'}
                        </span>
                      </td>
                      <td aria-label="Data não fornecida pela API">—</td>
                      <td>
                        <div className="teacher-actions">
                          <button
                            type="button"
                            aria-label={`Ver perfil de ${professor.name}`}
                            onClick={() =>
                              onNavigate('perfil-docente', { teacherId: professor.id })
                            }
                          >
                            Ver perfil
                          </button>
                        </div>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
            {filteredProfessors.length === 0 && (
              <p className="teacher-table__empty">
                {professors.length === 0
                  ? 'Nenhum docente cadastrado neste departamento.'
                  : 'Nenhum docente corresponde aos filtros selecionados.'}
              </p>
            )}
          </div>
        )}
      </section>
    </main>
  )
}

export default Gestao
