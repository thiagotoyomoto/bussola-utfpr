import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { createColumnHelper } from '@tanstack/react-table'
import { useLocation } from 'react-router-dom'
import './PainelDocente.css'
import type { NavigateToPage, NavigationState } from '../../types'
import type {
  AcademicTerm,
  RegistryAvailability,
  RegistryPublication,
  SearchGraphFilters,
} from '../../lib/types'
import {
  ApiError,
  buildAcademicTermListPath,
  buildProfessorAvailabilityPath,
  fetchJson,
} from '../../lib/api'
import {
  findCurrentAvailability,
  selectCurrentAcademicTerm,
  targetAvailabilityStatus,
} from '../../lib/availability'
import { DataTable } from '../../components/data-table'
import type { DataTableFeatures } from '../../components/data-table-features'
import { Toast } from '../../components/Toast'
import { useLinkedProfessor } from '../../hooks/useLinkedProfessor'
import { useProfessorPublications } from '../../hooks/useProfessorPublications'
import { useProfessorThemes } from '../../hooks/useProfessorThemes'
import { useSearchList } from '../../hooks/useSearchList'

const publicationColumnHelper = createColumnHelper<DataTableFeatures, RegistryPublication>()

const publicationColumns = publicationColumnHelper.columns([
  publicationColumnHelper.accessor('title', {
    header: 'Nome',
    cell: ({ getValue }) => (
      <span className="font-semibold text-foreground">{getValue()}</span>
    ),
  }),
  publicationColumnHelper.accessor('category', {
    header: 'Tipo de publicação',
    cell: ({ getValue }) => getValue() || '—',
  }),
  publicationColumnHelper.accessor('year', {
    header: 'Ano',
    cell: ({ getValue }) => getValue() ?? '—',
  }),
  publicationColumnHelper.display({
    id: 'doi',
    header: 'DOI',
    cell: ({ row }) => (
      row.original.doi ? (
        <a
          className="font-semibold text-[#321e4b] underline"
          href={row.original.doi}
          target="_blank"
          rel="noreferrer"
        >
          Acessar DOI
        </a>
      ) : (
        <span className="text-muted-foreground">—</span>
      )
    ),
  }),
])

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

interface AvailabilityOverride {
  professorId: string
  id: string
  academicTermId: string
  status: string
  available: boolean
}

interface ToastState {
  id: number
  variant: 'success' | 'error'
  message: string
}

function PainelDocente({ onNavigate }: { onNavigate: NavigateToPage }) {
  const location = useLocation()
  const routeState: NavigationState | null =
    typeof location.state === 'object' && location.state !== null
      ? (location.state as NavigationState)
      : null
  const notice = routeState?.notice ?? ''
  const {
    professor: linkedProfessor,
    loading: linkedLoading,
    error: linkedError,
    reload: reloadLinkedProfessor,
  } = useLinkedProfessor()
  const [searchReloadToken, setSearchReloadToken] = useState(0)
  const [publicationNameFilter, setPublicationNameFilter] = useState('')
  const [appliedPublicationNameFilter, setAppliedPublicationNameFilter] = useState('')
  const [publicationTypeFilter, setPublicationTypeFilter] = useState('')
  const [publicationYearFilter, setPublicationYearFilter] = useState('')
  const [publicationPage, setPublicationPage] = useState(1)
  const [publicationPageSize, setPublicationPageSize] = useState(10)
  const [availabilityOverride, setAvailabilityOverride] = useState<AvailabilityOverride | null>(null)
  const [availabilitySaving, setAvailabilitySaving] = useState(false)
  const [toast, setToast] = useState<ToastState | null>(null)
  const toastSequence = useRef(0)
  const closeToast = useCallback(() => setToast(null), [])
  const showToast = (variant: ToastState['variant'], message: string) => {
    toastSequence.current += 1
    setToast({ id: toastSequence.current, variant, message })
  }

  const filters = useMemo<SearchGraphFilters>(
    () => ({
      ...EMPTY_FILTERS,
      professorId: linkedProfessor?.id ?? '',
    }),
    [linkedProfessor?.id],
  )
  const {
    professors,
    loading: searchLoading,
    error: searchError,
  } = useSearchList({
    filters,
    page: 1,
    pageSize: 100,
    reloadToken: searchReloadToken,
    enabled: Boolean(linkedProfessor?.id),
  })

  const loading = linkedLoading || (Boolean(linkedProfessor?.id) && searchLoading)
  const error = linkedError ?? searchError
  const selectedTeacher = linkedProfessor
    ? professors.find((professor) => professor.id === linkedProfessor.id)
    : undefined

  const {
    themes,
    loading: themesLoading,
    error: themesError,
    reload: reloadThemes,
  } = useProfessorThemes({
    professorId: selectedTeacher?.id ?? '',
    enabled: Boolean(selectedTeacher?.id),
  })
  const topics = themes.filter((topic) => topic.active !== false)

  const currentOverride =
    selectedTeacher && availabilityOverride?.professorId === selectedTeacher.id
      ? availabilityOverride
      : null
  const linkedCurrentAvailability = findCurrentAvailability(linkedProfessor?.availability ?? [])
  const linkedDisplayAvailability =
    selectedTeacher?.availability && linkedProfessor
      ? linkedProfessor.availability.find(
          (item) => item.academic_term?.id === selectedTeacher.availability?.academic_term_id,
        ) ?? null
      : null
  const baseAvailable = linkedDisplayAvailability
    ? linkedDisplayAvailability.status === 'available'
    : selectedTeacher?.available !== null && selectedTeacher?.available !== undefined
      ? selectedTeacher.available
      : linkedCurrentAvailability
        ? linkedCurrentAvailability.status === 'available'
        : null
  const currentAvailable = currentOverride ? currentOverride.available : baseAvailable

  const handleAvailabilityChange = async () => {
    if (!selectedTeacher || !linkedProfessor || availabilitySaving) return
    const targetStatus = targetAvailabilityStatus(currentAvailable)
    setAvailabilitySaving(true)
    try {
      const recordId =
        currentOverride?.id ||
        linkedDisplayAvailability?.id ||
        selectedTeacher.availability?.id ||
        linkedCurrentAvailability?.id ||
        ''
      let response: RegistryAvailability
      if (recordId) {
        response = await fetchJson<RegistryAvailability>(
          buildProfessorAvailabilityPath(selectedTeacher.id, recordId),
          {
            method: 'PATCH',
            headers: { 'Content-Type': 'application/json' },
            credentials: 'include',
            body: JSON.stringify({ status: targetStatus }),
          },
        )
      } else {
        const organizationId =
          selectedTeacher.organizations.find(
            (organization) => organization.id === linkedProfessor.organizational_unit_id,
          )?.institution_id ||
          selectedTeacher.organizations.find((organization) => organization.institution_id)
            ?.institution_id ||
          ''
        if (!organizationId) {
          throw new Error(
            'Não foi possível identificar a organização do docente para registrar a disponibilidade.',
          )
        }
        const terms = await fetchJson<AcademicTerm[] | null>(
          buildAcademicTermListPath(organizationId),
          { credentials: 'include' },
        )
        const term = selectCurrentAcademicTerm(Array.isArray(terms) ? terms : [])
        if (!term) {
          throw new Error('Nenhum período letivo disponível para registrar a disponibilidade.')
        }
        const termRecord = (linkedProfessor.availability ?? []).find(
          (item) => item.academic_term?.id === term.id,
        )
        if (termRecord) {
          response = await fetchJson<RegistryAvailability>(
            buildProfessorAvailabilityPath(selectedTeacher.id, termRecord.id),
            {
              method: 'PATCH',
              headers: { 'Content-Type': 'application/json' },
              credentials: 'include',
              body: JSON.stringify({ status: targetStatus }),
            },
          )
        } else {
          response = await fetchJson<RegistryAvailability>(
            buildProfessorAvailabilityPath(selectedTeacher.id),
            {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              credentials: 'include',
              body: JSON.stringify({
                academic_term_id: term.id,
                status: targetStatus,
                theme_ids: topics.map((topic) => topic.id),
              }),
            },
          )
        }
      }
      const responseStatus = response?.status ?? targetStatus
      const updatedAvailable = responseStatus === 'available'
      setAvailabilityOverride({
        professorId: selectedTeacher.id,
        id: response?.id ?? recordId,
        academicTermId:
          response?.academic_term?.id ?? selectedTeacher.availability?.academic_term_id ?? '',
        status: responseStatus,
        available: updatedAvailable,
      })
      showToast(
        'success',
        updatedAvailable
          ? 'Disponibilidade atualizada para disponível.'
          : 'Disponibilidade atualizada para indisponível.',
      )
    } catch (requestError: unknown) {
      showToast(
        'error',
        requestError instanceof ApiError
          ? requestError.message
          : requestError instanceof Error
            ? requestError.message
            : 'Não foi possível alterar a disponibilidade. Tente novamente.',
      )
    } finally {
      setAvailabilitySaving(false)
    }
  }

  const {
    publications,
    metadata: publicationMetadata,
    totalPublications,
    filterOptions: publicationFilterOptions,
    loading: publicationsLoading,
    error: publicationsError,
    reload: reloadPublications,
  } = useProfessorPublications({
    professorId: selectedTeacher?.id ?? '',
    query: appliedPublicationNameFilter,
    category: publicationTypeFilter,
    year: publicationYearFilter,
    page: publicationPage,
    pageSize: publicationPageSize,
    enabled: Boolean(selectedTeacher?.id),
  })

  useEffect(() => {
    const timeoutId = window.setTimeout(() => {
      setAppliedPublicationNameFilter(publicationNameFilter.trim())
      setPublicationPage(1)
    }, 300)
    return () => window.clearTimeout(timeoutId)
  }, [publicationNameFilter])

  const publicationTypes = publicationFilterOptions.categories
  const publicationYears = publicationFilterOptions.years
  const hasPublicationFilters =
    appliedPublicationNameFilter !== '' || publicationTypeFilter !== '' || publicationYearFilter !== ''

  const clearPublicationFilters = () => {
    setPublicationNameFilter('')
    setAppliedPublicationNameFilter('')
    setPublicationTypeFilter('')
    setPublicationYearFilter('')
    setPublicationPage(1)
  }

  const handleRetry = () => {
    reloadLinkedProfessor()
    setSearchReloadToken((token) => token + 1)
  }

  return (
    <main className="docentes-dashboard" id="main-content" tabIndex={-1}>
      <nav className="dashboard-breadcrumb" aria-label="Trilha de navegação">
        <button type="button" onClick={() => onNavigate('sobre')}>Início</button>
        <span aria-hidden="true">›</span>
        <span aria-current="page">Perfil</span>
      </nav>

      <header className="docentes-heading">
        <div>
          <h1 id="dashboard-title">Perfil</h1>
          <p>Consulte sua disponibilidade e temas de orientação cadastrados.</p>
        </div>
      </header>

      {notice && (
        <p className="dashboard-notice" role="status">
          {notice}
        </p>
      )}

      {loading && (
        <p className="dashboard-load-state" role="status" aria-live="polite" aria-busy="true">
          Carregando dados do docente...
        </p>
      )}
      {error && !loading && (
        <div className="dashboard-load-error" role="alert">
          <p>{error.message}</p>
          <button type="button" onClick={handleRetry}>
            Tentar novamente
          </button>
        </div>
      )}
      {!loading && !error && !linkedProfessor && (
        <p className="dashboard-load-state" role="status">
          Seu usuário não está vinculado a um cadastro docente.
        </p>
      )}
      {!loading && !error && linkedProfessor && !selectedTeacher && (
        <p className="dashboard-load-state" role="status">
          Não foi possível localizar os dados do docente vinculado.
        </p>
      )}

      {!loading && !error && selectedTeacher && (
        <div className="docentes-layout">
          <div className="docentes-top-row">
            <section className="dashboard-card availability-card" aria-label="Disponibilidade para orientação de TCC">
              <div className="dashboard-card__heading">
                <div className="availability-identity">
                  <span className="availability-avatar" aria-hidden="true">
                    {selectedTeacher.name
                      .trim()
                      .split(/\s+/)
                      .slice(0, 2)
                      .map((part) => part[0])
                      .join('')
                      .toLocaleUpperCase('pt-BR')}
                  </span>
                  <div>
                    <h2>{selectedTeacher.name}</h2>
                    <div className="availability-badges" aria-live="polite">
                      <span className="availability-badge availability-badge--type">Docente</span>
                      <span
                        className={`availability-badge availability-badge--${
                          currentAvailable === true
                            ? 'available'
                            : currentAvailable === false
                              ? 'unavailable'
                              : 'unknown'
                        }`}
                      >
                        {currentAvailable === true
                          ? 'Disponível para TCC'
                          : currentAvailable === false
                            ? 'Indisponível para TCC'
                            : 'Disponibilidade não informada'}
                      </span>
                    </div>
                  </div>
                </div>
                <button
                  className="dashboard-button dashboard-button--primary"
                  type="button"
                  onClick={handleAvailabilityChange}
                  disabled={availabilitySaving}
                  aria-busy={availabilitySaving}
                >
                  Alterar disponibilidade
                </button>
              </div>
            </section>

            <section
              className="dashboard-card knowledge-areas-card"
              aria-labelledby="knowledge-areas-title"
            >
              <div className="dashboard-card__heading">
                <div>
                  <h2 id="knowledge-areas-title">Áreas de conhecimento</h2>
                </div>
              </div>
              {selectedTeacher.knowledge_areas && selectedTeacher.knowledge_areas.length > 0 ? (
                <ul className="knowledge-areas-list">
                  {selectedTeacher.knowledge_areas.map((area) => (
                    <li key={area.id}>{area.name}</li>
                  ))}
                </ul>
              ) : (
                <p className="dashboard-empty-state">Nenhuma área de conhecimento informada.</p>
              )}
            </section>
          </div>

            <section className="dashboard-card topics-card" aria-labelledby="topics-title">
              <div className="dashboard-card__heading">
                <div>
                  <h2 id="topics-title">Temas de TCC</h2>
                  <p>
                    {themesLoading
                      ? 'Carregando temas...'
                      : `${topics.length} temas ativos cadastrados.`}
                  </p>
                </div>
                <button
                  className="dashboard-button dashboard-button--primary"
                  type="button"
                  onClick={() =>
                    onNavigate('cadastrar-tema', { teacherId: selectedTeacher.id })
                  }
                >
                  Adicionar tema
                </button>
              </div>
              {themesError && !themesLoading ? (
                <div className="dashboard-load-error" role="alert">
                  <p>{themesError.message}</p>
                  <button type="button" onClick={reloadThemes}>
                    Tentar novamente
                  </button>
                </div>
              ) : themesLoading && topics.length === 0 ? (
                <p className="dashboard-empty-state" role="status" aria-busy="true">
                  Carregando temas do docente...
                </p>
              ) : topics.length > 0 ? (
                <ul className="topic-list" aria-label={`Temas ativos de ${selectedTeacher.name}`}>
                  {topics.map((topic) => (
                    <li className="topic-item" key={topic.id}>
                      <div className="topic-item__details">
                        <h3>{topic.title}</h3>
                        <p>{topic.description || 'Descrição não informada.'}</p>
                      </div>
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="dashboard-empty-state">Nenhum tema ativo informado para este docente.</p>
              )}
            </section>

            <section className="dashboard-card publications-card" aria-labelledby="publications-title">
              <div className="dashboard-card__heading">
                <div>
                  <h2 id="publications-title">Publicações</h2>
                  <p>
                    {hasPublicationFilters
                      ? `${publicationMetadata.total} de ${totalPublications} ${
                          totalPublications === 1 ? 'publicação' : 'publicações'
                        }`
                      : `${totalPublications} ${
                          totalPublications === 1 ? 'publicação cadastrada' : 'publicações cadastradas'
                        }.`}
                  </p>
                </div>
              </div>
              {(totalPublications > 0 || hasPublicationFilters) && (
                <div className="publication-filters" role="search" aria-label="Filtrar publicações">
                  <div className="publication-filter publication-filter--name">
                    <label htmlFor="publication-name-filter">Nome</label>
                    <input
                      id="publication-name-filter"
                      type="search"
                      autoComplete="off"
                      placeholder="Buscar pelo título"
                      value={publicationNameFilter}
                      onChange={(event) => setPublicationNameFilter(event.target.value)}
                    />
                  </div>
                  <div className="publication-filter">
                    <label htmlFor="publication-type-filter">Tipo de publicação</label>
                    <select
                      id="publication-type-filter"
                      value={publicationTypeFilter}
                      onChange={(event) => {
                        setPublicationTypeFilter(event.target.value)
                        setPublicationPage(1)
                      }}
                    >
                      <option value="">Todos os tipos</option>
                      {publicationTypes.map((type) => (
                        <option key={type} value={type}>{type}</option>
                      ))}
                    </select>
                  </div>
                  <div className="publication-filter publication-filter--year">
                    <label htmlFor="publication-year-filter">Ano</label>
                    <select
                      id="publication-year-filter"
                      value={publicationYearFilter}
                      onChange={(event) => {
                        setPublicationYearFilter(event.target.value)
                        setPublicationPage(1)
                      }}
                    >
                      <option value="">Todos os anos</option>
                      {publicationYears.map((year) => (
                        <option key={year} value={String(year)}>{year}</option>
                      ))}
                    </select>
                  </div>
                  {hasPublicationFilters && (
                    <button
                      className="publication-filter-clear"
                      type="button"
                      onClick={clearPublicationFilters}
                    >
                      Limpar filtros
                    </button>
                  )}
                </div>
              )}
              {publicationsError && !publicationsLoading ? (
                <div className="dashboard-load-error" role="alert">
                  <p>{publicationsError.message}</p>
                  <button type="button" onClick={reloadPublications}>
                    Tentar novamente
                  </button>
                </div>
              ) : totalPublications === 0 && !publicationsLoading ? (
                <p className="dashboard-empty-state">Nenhuma publicação informada para este docente.</p>
              ) : (
                <DataTable
                  columns={publicationColumns}
                  data={publications}
                  loading={publicationsLoading}
                  caption={`Publicações de ${selectedTeacher.name}`}
                  emptyMessage="Nenhuma publicação encontrada para os filtros selecionados."
                  regionLabel={`Publicações de ${selectedTeacher.name}`}
                  itemLabel={{
                    singular: 'publicação',
                    plural: 'publicações',
                    empty: 'Nenhuma publicação para exibir.',
                  }}
                  serverPagination={{
                    page: publicationPage,
                    pageSize: publicationPageSize,
                    total: publicationMetadata.total,
                    onPageChange: setPublicationPage,
                    onPageSizeChange: (nextPageSize) => {
                      setPublicationPageSize(nextPageSize)
                      setPublicationPage(1)
                    },
                  }}
                />
              )}
            </section>
        </div>
      )}

      {toast && (
        <Toast
          key={toast.id}
          variant={toast.variant}
          message={toast.message}
          onDismiss={closeToast}
        />
      )}
    </main>
  )
}

export default PainelDocente
