import { useMemo, useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import ApiGraphView from './ApiGraphView'
import KnowledgeAreaTreeSelect from './KnowledgeAreaTreeSelect'
import OrganizationalUnitTreeSelect from './OrganizationalUnitTreeSelect'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from './ui/select'
import { API_NODE_LABELS_PT } from '../lib/apiGraph'
import type { SearchGraphFilters } from '../lib/types'
import { PAGE_PATHS } from '../routes'
import { useKnowledgeAreas } from '../hooks/useKnowledgeAreas'
import { useOrganizations } from '../hooks/useOrganizations'
import { useOrganizationalUnits } from '../hooks/useOrganizationalUnits'
import { useSearchGraph } from '../hooks/useSearchGraph'
import { useSearchList } from '../hooks/useSearchList'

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

const PAGE_SIZE = 100
const MAX_REPEATABLE = 20
const MAX_TEXT_FILTER_LENGTH = 200
const MIN_PUBLICATION_YEAR = 1900

function getPublicationYearError(rawMin: string, rawMax: string, currentYear: number): string | null {
  const trimmedMin = rawMin.trim()
  const trimmedMax = rawMax.trim()
  if (!trimmedMin && !trimmedMax) return null
  const min = trimmedMin ? Number(trimmedMin) : null
  const max = trimmedMax ? Number(trimmedMax) : null
  if (trimmedMin && (!Number.isInteger(min) || (min as number) < MIN_PUBLICATION_YEAR || (min as number) > currentYear)) {
    return `Ano mínimo deve ser um inteiro entre ${MIN_PUBLICATION_YEAR} e ${currentYear}.`
  }
  if (trimmedMax && (!Number.isInteger(max) || (max as number) < MIN_PUBLICATION_YEAR || (max as number) > currentYear)) {
    return `Ano máximo deve ser um inteiro entre ${MIN_PUBLICATION_YEAR} e ${currentYear}.`
  }
  if (min !== null && max !== null && (min as number) > (max as number)) {
    return 'Ano mínimo não pode ser maior que o ano máximo.'
  }
  return null
}

function orgLabel(org: { acronym: string; name: string }): string {
  if (org.acronym && org.name && org.acronym !== org.name) return `${org.acronym} — ${org.name}`
  return org.name || org.acronym || 'Sem nome'
}

export default function SearchGraphPanel() {
  /** Organização única e obrigatória (dropdown). */
  const [draftOrgId, setDraftOrgId] = useState<string | null>(null)
  /** Unidades opcionais e múltiplas (dropdown) da organização selecionada. */
  const [draftUnitIds, setDraftUnitIds] = useState<string[]>([])
  /** Busca textual das unidades (servidor, com debounce no hook). */
  const [unitSearch, setUnitSearch] = useState('')
  const [draftAvailable, setDraftAvailable] = useState<boolean | null>(null)
  const [draftKnowledgeIds, setDraftKnowledgeIds] = useState<string[]>([])
  const [draftProfessorName, setDraftProfessorName] = useState('')
  const [draftThemeTitle, setDraftThemeTitle] = useState('')
  const [draftPublicationTitle, setDraftPublicationTitle] = useState('')
  const [draftPublicationYearMin, setDraftPublicationYearMin] = useState('')
  const [draftPublicationYearMax, setDraftPublicationYearMax] = useState('')

  const [appliedFilters, setAppliedFilters] = useState<SearchGraphFilters>(EMPTY_FILTERS)
  const [page, setPage] = useState(1)
  const [appliedPageSize] = useState<number>(PAGE_SIZE)
  const [reloadToken, setReloadToken] = useState(0)

  const { organizations, loading: orgsLoading, error: orgsError, reload: reloadOrgs } = useOrganizations()
  const {
    units,
    loading: unitsLoading,
    error: unitsError,
  } = useOrganizationalUnits(draftOrgId ? [draftOrgId] : [], unitSearch)
  const {
    areas: knowledgeOptions,
    loading: knowledgeLoading,
    error: knowledgeSearchError,
  } = useKnowledgeAreas({ query: '' })

  const graphEnabled = appliedFilters.organizationIds.length > 0
  const { nodes, edges, metadata, loading, error } = useSearchGraph({
    filters: appliedFilters,
    page,
    pageSize: appliedPageSize,
    reloadToken,
    enabled: graphEnabled,
  })
  const {
    professors: listProfessors,
    metadata: listMetadata,
    loading: listLoading,
    error: listError,
  } = useSearchList({
    filters: appliedFilters,
    page,
    pageSize: appliedPageSize,
    reloadToken,
    enabled: graphEnabled,
  })

  const handleSelectOrg = (organizationId: string | null) => {
    setDraftOrgId(organizationId)
    // Unidades pertencem à organização; trocar de organização limpa a seleção e a busca.
    setDraftUnitIds([])
    setUnitSearch('')
  }

  const handleKnowledgeChange = (next: string[]) => {
    setDraftKnowledgeIds(next)
  }

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!draftOrgId) {
      return
    }
    if (draftUnitIds.length > MAX_REPEATABLE) {
      return
    }
    if (publicationYearError) {
      return
    }
    // Trocar filtro reseta para a página 1. O token garante que todo clique
    // em Buscar dispara uma requisição, mesmo sem mudança nos filtros.
    setAppliedFilters({
      knowledgeAreaIds: [...draftKnowledgeIds],
      organizationIds: draftOrgId ? [draftOrgId] : [],
      organizationalUnitIds: [...draftUnitIds],
      available: draftAvailable,
      publicationTitle: draftPublicationTitle.trim(),
      publicationYearMin: draftPublicationYearMin.trim(),
      publicationYearMax: draftPublicationYearMax.trim(),
      professorName: draftProfessorName.trim(),
      themeTitle: draftThemeTitle.trim(),
    })
    setPage(1)
    setReloadToken((token) => token + 1)
  }

  const handleClear = () => {
    setDraftOrgId(null)
    setDraftUnitIds([])
    setUnitSearch('')
    setDraftAvailable(null)
    setDraftKnowledgeIds([])
    setDraftProfessorName('')
    setDraftThemeTitle('')
    setDraftPublicationTitle('')
    setDraftPublicationYearMin('')
    setDraftPublicationYearMax('')
    setAppliedFilters(EMPTY_FILTERS)
    setPage(1)
    setReloadToken((token) => token + 1)
  }

  const totalPages = useMemo(() => {
    const size = metadata.page_size > 0 ? metadata.page_size : appliedPageSize
    return Math.max(1, Math.ceil(metadata.total / size))
  }, [metadata.page_size, metadata.total, appliedPageSize])

  const currentPage = metadata.page || page
  const overLimit = draftUnitIds.length > MAX_REPEATABLE
  const currentYear = new Date().getFullYear()
  const publicationYearError = getPublicationYearError(
    draftPublicationYearMin,
    draftPublicationYearMax,
    currentYear,
  )
  const canSearch = draftOrgId !== null && !overLimit && !publicationYearError
  const navigate = useNavigate()

  return (
    <section className="api-search-panel" aria-label="Busca e grafo da API">
      <div className="api-search-panel__layout">
      <form className="api-search-filters" onSubmit={handleSubmit} aria-label="Filtros da busca no grafo">
        <div className="api-search-field api-search-field--inline">
          <label htmlFor="api-organization">
            Organização <span aria-hidden="true">*</span>
            <span className="visually-hidden">(obrigatória)</span>
          </label>
          {orgsLoading && (
            <p role="status" className="api-search-hint">
              Carregando organizações...
            </p>
          )}
          {orgsError && !orgsLoading && (
            <p role="alert" className="api-search-error">
              {orgsError.message}{' '}
              <button type="button" onClick={reloadOrgs}>
                Tentar novamente
              </button>
            </p>
          )}
          {!orgsLoading && !orgsError && organizations.length === 0 && (
            <p className="api-search-hint">Nenhuma organização encontrada.</p>
          )}
          {!orgsLoading && !orgsError && organizations.length > 0 && (
            <Select
              name="api-organization"
              required
              value={draftOrgId ?? ''}
              onValueChange={(value) => handleSelectOrg(value === '' ? null : value)}
            >
              <SelectTrigger id="api-organization" className="api-search-select w-full">
                <SelectValue placeholder="Selecione uma organização">
                  {(value: string | null) => {
                    const selected = organizations.find((org) => org.id === value)
                    return selected ? `${orgLabel(selected)} · ${selected.kind}` : 'Selecione uma organização'
                  }}
                </SelectValue>
              </SelectTrigger>
              <SelectContent>
                {organizations.map((org) => (
                  <SelectItem key={org.id} value={org.id}>
                    {orgLabel(org)} · {org.kind}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          )}
        </div>

        <fieldset className="api-search-field">
          <legend>Unidades organizacionais</legend>
          {!draftOrgId && (
            <p className="api-search-hint">
              Selecione uma organização para carregar suas unidades.
            </p>
          )}
          {draftOrgId && unitsLoading && units.length === 0 && unitSearch.trim() === '' && (
            <p role="status" className="api-search-hint">
              Carregando unidades da organização selecionada...
            </p>
          )}
          {draftOrgId && unitsError && !unitsLoading && (
            <p role="alert" className="api-search-error">
              {unitsError.message} (resultados parciais podem estar listados abaixo).
            </p>
          )}
          {draftOrgId && !unitsLoading && !unitsError && units.length === 0 && unitSearch.trim() === '' && (
            <p className="api-search-hint">
              Nenhuma unidade encontrada para a organização selecionada.
            </p>
          )}
          {draftOrgId && (units.length > 0 || unitSearch.trim() !== '') && (
            <OrganizationalUnitTreeSelect
              units={units}
              value={draftUnitIds}
              onChange={setDraftUnitIds}
              placeholder="Todas as unidades (nenhum filtro)"
              searchPlaceholder="Buscar unidade..."
              emptyLabel="Nenhuma unidade para a busca."
              searchValue={unitSearch}
              onSearchChange={setUnitSearch}
              loading={unitsLoading}
              loadingLabel="Buscando unidades..."
            />
          )}
        </fieldset>

        <fieldset className="api-search-field api-search-group">
          <legend>Docente</legend>
          <div className="api-search-subfield">
            <span className="api-search-subfield__label">Áreas de conhecimento</span>
            <KnowledgeAreaTreeSelect
              areas={knowledgeOptions}
              value={draftKnowledgeIds}
              onChange={handleKnowledgeChange}
              placeholder="Todas as áreas (nenhum filtro)"
              searchPlaceholder="Buscar área por nome..."
              emptyLabel="Nenhuma área encontrada."
              ariaLabel="Áreas de conhecimento"
              loading={knowledgeLoading}
            />
            {!knowledgeLoading && knowledgeSearchError && (
              <p role="alert" className="api-search-error">
                {knowledgeSearchError.message}
              </p>
            )}
          </div>

          <div className="api-search-subfield">
            <label htmlFor="api-professor-name">Nome</label>
            <input
              id="api-professor-name"
              name="professor-name"
              type="search"
              autoComplete="off"
              placeholder="Ex.: Maria Silva"
              maxLength={MAX_TEXT_FILTER_LENGTH}
              value={draftProfessorName}
              onChange={(event) => setDraftProfessorName(event.target.value)}
            />
          </div>
        </fieldset>

        <fieldset className="api-search-field api-search-group">
          <legend>Orientação de TCC</legend>
          <div className="api-search-subfield">
            <span className="api-search-subfield__label" id="api-available-label">
              Disponibilidade
            </span>
            <div className="api-search-radio-group" role="radiogroup" aria-labelledby="api-available-label">
              <label>
                <input
                  type="radio"
                  name="api-available"
                  checked={draftAvailable === null}
                  onChange={() => setDraftAvailable(null)}
                />
                Todos
              </label>
              <label>
                <input
                  type="radio"
                  name="api-available"
                  checked={draftAvailable === true}
                  onChange={() => setDraftAvailable(true)}
                />
                Disponível
              </label>
              <label>
                <input
                  type="radio"
                  name="api-available"
                  checked={draftAvailable === false}
                  onChange={() => setDraftAvailable(false)}
                />
                Indisponível
              </label>
            </div>
          </div>

          <div className="api-search-subfield">
            <label htmlFor="api-theme-title">Título do tema</label>
            <input
              id="api-theme-title"
              name="theme-title"
              type="search"
              autoComplete="off"
              placeholder="Ex.: busca semântica"
              maxLength={MAX_TEXT_FILTER_LENGTH}
              value={draftThemeTitle}
              onChange={(event) => setDraftThemeTitle(event.target.value)}
            />
          </div>
        </fieldset>

        <fieldset className="api-search-field api-search-group">
          <legend>Publicações</legend>
          <div className="api-search-subfield">
            <label htmlFor="api-publication-title">Título</label>
            <input
              id="api-publication-title"
              name="publication-title"
              type="search"
              autoComplete="off"
              placeholder="Ex.: dados abertos"
              maxLength={MAX_TEXT_FILTER_LENGTH}
              value={draftPublicationTitle}
              onChange={(event) => setDraftPublicationTitle(event.target.value)}
            />
          </div>
          <div className="api-search-subfield">
            <span className="api-search-subfield__label" id="api-publication-year-label">
              Ano de publicação
            </span>
            <div
              className="api-search-year-range"
              role="group"
              aria-labelledby="api-publication-year-label"
            >
              <div className="api-search-subfield">
                <label htmlFor="api-publication-year-min">Mínimo</label>
                <input
                  id="api-publication-year-min"
                  name="publication-year-min"
                  type="number"
                  inputMode="numeric"
                  autoComplete="off"
                  placeholder="Ex.: 2020"
                  min={MIN_PUBLICATION_YEAR}
                  max={currentYear}
                  value={draftPublicationYearMin}
                  onChange={(event) => setDraftPublicationYearMin(event.target.value)}
                />
              </div>
              <div className="api-search-subfield">
                <label htmlFor="api-publication-year-max">Máximo</label>
                <input
                  id="api-publication-year-max"
                  name="publication-year-max"
                  type="number"
                  inputMode="numeric"
                  autoComplete="off"
                  placeholder={`Ex.: ${currentYear}`}
                  min={MIN_PUBLICATION_YEAR}
                  max={currentYear}
                  value={draftPublicationYearMax}
                  onChange={(event) => setDraftPublicationYearMax(event.target.value)}
                />
              </div>
            </div>
            <p className="api-search-hint">
              Vazio = sem limite. Só o mínimo usa o ano atual ({currentYear}) como máximo.
            </p>
            {publicationYearError && (
              <p role="alert" className="api-search-error">
                {publicationYearError}
              </p>
            )}
          </div>
        </fieldset>

        <div className="api-search-actions">
          <button className="api-search-submit" type="submit" disabled={!canSearch}>
            Buscar
          </button>
          <button className="api-search-clear" type="button" onClick={handleClear}>
            Limpar
          </button>
          {!draftOrgId && (
            <p role="alert" className="api-search-error">
              Selecione uma organização para buscar.
            </p>
          )}
          {overLimit && (
            <p role="alert" className="api-search-error">
              Máximo de {MAX_REPEATABLE} unidades organizacionais.
            </p>
          )}
        </div>
      </form>

      <div className="api-search-results" aria-live="polite">
        {!graphEnabled && (
          <p className="graph-empty-state">
            Selecione uma organização (obrigatória) e clique em Buscar para carregar o grafo.
          </p>
        )}
        {graphEnabled && loading && (
          <p role="status" className="api-search-status">
            Carregando grafo da API...
          </p>
        )}

        {!loading && error && graphEnabled && (
          <div role="alert" className="api-search-error-box">
            <p>
              <strong>{error.status === 400 ? 'Parâmetros inválidos.' : 'Falha ao carregar o grafo.'}</strong>{' '}
              {error.status === 400 && error.backendMessage
                ? error.backendMessage
                : error.message}
            </p>
            {error.status !== null && error.status !== 400 && (
              <p className="api-search-hint">
                Status HTTP {error.status}. Verifique os filtros ou tente novamente.
              </p>
            )}
            <button type="button" onClick={() => setReloadToken((token) => token + 1)}>
              Tentar novamente
            </button>
          </div>
        )}

        {!loading && !error && graphEnabled && (
          <>
            {nodes.length === 0 ? (
              <p className="graph-empty-state">
                Nenhum nó retornado para os filtros atuais. Ajuste os filtros e clique em Buscar.
              </p>
            ) : (
              <>
                <ApiGraphView nodes={nodes} edges={edges} />
                {edges.length === 0 && (
                  <p className="api-search-hint">O grafo não possui arestas para exibir.</p>
                )}
                <section className="api-search-result-list" aria-labelledby="api-result-list-title">
                  <div className="api-search-result-list__heading">
                    <h2 id="api-result-list-title">Docentes encontrados</h2>
                    <span>{listLoading ? '...' : `${listMetadata.total} resultados`}</span>
                  </div>
                  {listLoading ? (
                    <p role="status" className="api-search-status">
                      Carregando docentes...
                    </p>
                  ) : listError ? (
                    <div role="alert" className="api-search-error-box">
                      <p>
                        <strong>Falha ao carregar a lista de docentes.</strong> {listError.message}
                      </p>
                      <button type="button" onClick={() => setReloadToken((token) => token + 1)}>
                        Tentar novamente
                      </button>
                    </div>
                  ) : listProfessors.length === 0 ? (
                    <p className="graph-empty-state">
                      Nenhum docente retornado para os filtros atuais.
                    </p>
                  ) : (
                    <ul className="api-result-list">
                      {listProfessors.map((professor) => {
                        const themes = professor.themes ?? []
                        const knowledgeAreas = professor.knowledge_areas ?? []
                        const availability =
                          professor.available === true
                            ? 'available'
                            : professor.available === false
                              ? 'unavailable'
                              : null
                        const placement = (professor.organizations ?? [])
                          .map((org) =>
                            org.name && org.institution_name && org.name !== org.institution_name
                              ? `${org.name} · ${org.institution_name}`
                              : org.name || org.institution_name || '',
                          )
                          .filter(Boolean)
                          .join(' · ')
                        return (
                          <li key={professor.id}>
                            <article
                              className={`api-result-card${themes.length > 0 ? ' api-result-card--with-themes' : ''}${knowledgeAreas.length > 0 ? ' api-result-card--with-areas' : ''}`}
                            >
                              <div className="api-result-card__main">
                                <div className="api-result-card__header">
                                  <span className="api-result-card__type">
                                    {API_NODE_LABELS_PT.professor}
                                  </span>
                                  <span
                                    className={`api-result-card__availability api-result-card__availability--${availability ?? 'unknown'}`}
                                  >
                                    {availability === 'available'
                                      ? 'Disponível para TCC'
                                      : availability === 'unavailable'
                                        ? 'Indisponível para TCC'
                                        : 'Disponibilidade não informada'}
                                  </span>
                                </div>
                                <h3>{professor.name || professor.id}</h3>
                                {placement && <p className="api-result-card__meta">{placement}</p>}
                                <button
                                  type="button"
                                  className="teacher-profile-link"
                                  onClick={() =>
                                    navigate(PAGE_PATHS['perfil-docente'], {
                                      state: { teacherId: professor.id },
                                    })
                                  }
                                >
                                  Ver perfil
                                </button>
                              </div>
                              {themes.length > 0 && (
                                <div className="api-result-card__themes">
                                  <h4>Temas de TCC</h4>
                                  <ul>
                                    {themes.map((theme) => (
                                      <li key={theme.id}>{theme.title}</li>
                                    ))}
                                  </ul>
                                </div>
                              )}
                              {knowledgeAreas.length > 0 && (
                                <div className="api-result-card__areas">
                                  <h4>Áreas de conhecimento</h4>
                                  <ul>
                                    {knowledgeAreas.map((area) => (
                                      <li key={area.id}>{area.name}</li>
                                    ))}
                                  </ul>
                                </div>
                              )}
                            </article>
                          </li>
                        )
                      })}
                    </ul>
                  )}
                </section>
              </>
            )}

            <nav className="api-search-pagination" aria-label="Paginação do grafo">
              <button
                type="button"
                disabled={currentPage <= 1 || loading}
                onClick={() => setPage((previous) => Math.max(1, previous - 1))}
              >
                Página anterior
              </button>
              <span aria-live="polite">
                Página {currentPage} de {totalPages} · {metadata.total} no total
              </span>
              <button
                type="button"
                disabled={currentPage >= totalPages || loading}
                onClick={() => setPage((previous) => previous + 1)}
              >
                Próxima página
              </button>
            </nav>
          </>
        )}
      </div>
      </div>
    </section>
  )
}
