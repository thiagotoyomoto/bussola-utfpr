import { useCallback, useId, useMemo, useRef, useState } from 'react'
import { createColumnHelper } from '@tanstack/react-table'
import { Eye, FilterX, LoaderCircle, Pencil, Search, Send, Trash2 } from 'lucide-react'
import { useLocation } from 'react-router-dom'
import './PainelDocente.css'
import type { NavigateToPage, NavigationState, UserProfile } from '../../types'
import type {
  AcademicTerm,
  RegistryAvailability,
  RegistryPublication,
  RegistryTheme,
  SearchGraphFilters,
} from '../../lib/types'
import {
  ApiError,
  buildAcademicTermListPath,
  buildProfessorAvailabilityPath,
  buildProfessorThemePath,
  fetchJson,
} from '../../lib/api'
import {
  findCurrentAvailability,
  selectCurrentAcademicTerm,
  targetAvailabilityStatus,
} from '../../lib/availability'
import { DataTable } from '../../components/data-table'
import type { DataTableFeatures } from '../../components/data-table-features'
import MultiSelect from '../../components/MultiSelect'
import { Toast } from '../../components/Toast'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '../../components/ui/alert-dialog'
import { Button } from '../../components/ui/button'
import { Input } from '../../components/ui/input'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '../../components/ui/tooltip'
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

const topicColumnHelper = createColumnHelper<DataTableFeatures, RegistryTheme>()

interface CreateTopicColumnsOptions {
  onView: (topic: RegistryTheme) => void
  onEdit: (topic: RegistryTheme) => void
  onDelete: (topic: RegistryTheme) => void
  onApply: (topic: RegistryTheme) => void
  deletingThemeId: string | null
  mode: 'manage' | 'apply'
}

function createTopicColumns({
  onView,
  onEdit,
  onDelete,
  onApply,
  deletingThemeId,
  mode,
}: CreateTopicColumnsOptions) {
  return topicColumnHelper.columns([
    topicColumnHelper.accessor('title', {
      header: 'Tema',
      cell: ({ getValue, row }) => (
        <button
          type="button"
          className="topic-title-link font-semibold text-foreground"
          onClick={() => onView(row.original)}
        >
          {getValue()}
        </button>
      ),
    }),
    topicColumnHelper.accessor('description', {
      header: 'Descrição',
      cell: ({ getValue }) => {
        const description = getValue()
        return (
          <span
            className={
              description
                ? 'topic-table__text text-foreground'
                : 'topic-table__text text-muted-foreground'
            }
          >
            {description || 'Descrição não informada.'}
          </span>
        )
      },
    }),
    topicColumnHelper.display({
      id: 'actions',
      header: 'Ações',
      cell: ({ row }) => {
        if (mode === 'apply') {
          return (
            <div className="flex flex-nowrap items-center justify-end gap-2">
              <Tooltip>
                <TooltipTrigger
                  render={
                    <Button
                      type="button"
                      variant="outline"
                      size="icon-sm"
                      aria-label={`Visualizar tema ${row.original.title}`}
                      onClick={() => onView(row.original)}
                    />
                  }
                >
                  <Eye aria-hidden="true" />
                </TooltipTrigger>
                <TooltipContent>Visualizar tema</TooltipContent>
              </Tooltip>
              <Tooltip>
                <TooltipTrigger
                  render={
                    <Button
                      type="button"
                      variant="outline"
                      size="icon-sm"
                      className="border-[#321e4b] bg-[#ffd54f] text-[#321e4b] hover:bg-[#ffd54f]/85"
                      aria-label={`Enviar candidatura para o tema ${row.original.title}`}
                      onClick={() => onApply(row.original)}
                    />
                  }
                >
                  <Send aria-hidden="true" />
                </TooltipTrigger>
                <TooltipContent>Enviar candidatura</TooltipContent>
              </Tooltip>
            </div>
          )
        }
        const isDeleting = deletingThemeId === row.original.id
        return (
          <div className="flex flex-nowrap items-center justify-end gap-2">
            <Tooltip>
              <TooltipTrigger
                render={
                  <Button
                    type="button"
                    variant="outline"
                    size="icon-sm"
                    aria-label={`Editar tema ${row.original.title}`}
                    disabled={deletingThemeId !== null}
                    onClick={() => onEdit(row.original)}
                  />
                }
              >
                <Pencil aria-hidden="true" />
              </TooltipTrigger>
              <TooltipContent>Editar tema</TooltipContent>
            </Tooltip>
            <Tooltip>
              <TooltipTrigger
                render={
                  <Button
                    type="button"
                    variant="destructive"
                    size="icon-sm"
                    aria-label={`Deletar tema ${row.original.title}`}
                    disabled={deletingThemeId !== null}
                    onClick={() => onDelete(row.original)}
                  />
                }
              >
                {isDeleting ? (
                  <LoaderCircle className="animate-spin" aria-hidden="true" />
                ) : (
                  <Trash2 aria-hidden="true" />
                )}
              </TooltipTrigger>
              <TooltipContent>
                {isDeleting ? 'Deletando tema...' : 'Deletar tema'}
              </TooltipContent>
            </Tooltip>
          </div>
        )
      },
    }),
  ])
}

const DELETE_CONFIRMATION_WORD = 'deletar'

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

function PainelDocente({
  profile,
  onNavigate,
}: {
  profile: UserProfile
  onNavigate: NavigateToPage
}) {
  const isStudent = profile === 'student'
  const location = useLocation()
  const routeState: NavigationState | null =
    typeof location.state === 'object' && location.state !== null
      ? (location.state as NavigationState)
      : null
  const notice = routeState?.notice ?? ''
  const routeTeacherId = routeState?.teacherId ?? ''
  const isTeacherProfilePage = isStudent || Boolean(routeTeacherId)
  const {
    professor: linkedProfessor,
    loading: linkedLoading,
    error: linkedError,
    reload: reloadLinkedProfessor,
  } = useLinkedProfessor({ enabled: !isTeacherProfilePage })
  const [selectedTeacherId, setSelectedTeacherId] = useState('')
  const [searchReloadToken, setSearchReloadToken] = useState(0)
  const [publicationNameFilter, setPublicationNameFilter] = useState('')
  const [appliedPublicationNameFilter, setAppliedPublicationNameFilter] = useState('')
  const [publicationTypeFilter, setPublicationTypeFilter] = useState<string[]>([])
  const [appliedPublicationTypeFilter, setAppliedPublicationTypeFilter] = useState<string[]>([])
  const [publicationYearMinFilter, setPublicationYearMinFilter] = useState('')
  const [appliedPublicationYearMinFilter, setAppliedPublicationYearMinFilter] = useState('')
  const [publicationYearMaxFilter, setPublicationYearMaxFilter] = useState('')
  const [appliedPublicationYearMaxFilter, setAppliedPublicationYearMaxFilter] = useState('')
  const [publicationPage, setPublicationPage] = useState(1)
  const [publicationPageSize, setPublicationPageSize] = useState(10)
  const [availabilityOverride, setAvailabilityOverride] = useState<AvailabilityOverride | null>(null)
  const [availabilitySaving, setAvailabilitySaving] = useState(false)
  const [themeToDelete, setThemeToDelete] = useState<RegistryTheme | null>(null)
  const [deleteConfirmation, setDeleteConfirmation] = useState('')
  const [deletingThemeId, setDeletingThemeId] = useState<string | null>(null)
  const [toast, setToast] = useState<ToastState | null>(null)
  const deleteConfirmationInputId = useId()
  const canConfirmDelete =
    deleteConfirmation.trim() === DELETE_CONFIRMATION_WORD
  const toastSequence = useRef(0)
  const closeToast = useCallback(() => setToast(null), [])
  const showToast = (variant: ToastState['variant'], message: string) => {
    toastSequence.current += 1
    setToast({ id: toastSequence.current, variant, message })
  }

  const filters = useMemo<SearchGraphFilters>(
    () => isTeacherProfilePage
      ? EMPTY_FILTERS
      : {
          ...EMPTY_FILTERS,
          professorId: linkedProfessor?.id ?? '',
        },
    [isTeacherProfilePage, linkedProfessor?.id],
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
    enabled: isTeacherProfilePage || Boolean(linkedProfessor?.id),
  })

  const loading = isTeacherProfilePage
    ? searchLoading
    : linkedLoading || (Boolean(linkedProfessor?.id) && searchLoading)
  const error = isTeacherProfilePage ? searchError : linkedError ?? searchError
  const activeTeacherId = isTeacherProfilePage
    ? routeTeacherId || selectedTeacherId
    : linkedProfessor?.id ?? ''
  const selectedTeacher = activeTeacherId
    ? professors.find((professor) => professor.id === activeTeacherId)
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

  const handleViewTheme = useCallback(
    (topic: RegistryTheme) => {
      if (!selectedTeacher) return
      onNavigate('visualizar-tema', {
        teacherId: selectedTeacher.id,
        topicId: topic.id,
      })
    },
    [onNavigate, selectedTeacher],
  )

  const handleEditTheme = useCallback(
    (topic: RegistryTheme) => {
      if (!selectedTeacher) return
      onNavigate('editar-tema', {
        teacherId: selectedTeacher.id,
        topicId: topic.id,
      })
    },
    [onNavigate, selectedTeacher],
  )

  const handleDeleteTheme = useCallback((topic: RegistryTheme) => {
    setThemeToDelete(topic)
  }, [])

  const handleApplyTheme = useCallback(
    (topic: RegistryTheme) => {
      if (!selectedTeacher) return
      onNavigate('candidatura', {
        teacherId: selectedTeacher.id,
        topicTitle: topic.title,
      })
    },
    [onNavigate, selectedTeacher],
  )

  const handleConfirmDeleteTheme = async () => {
    if (
      !canConfirmDelete ||
      !themeToDelete ||
      !selectedTeacher ||
      deletingThemeId !== null
    ) {
      return
    }
    const topic = themeToDelete
    setDeleteConfirmation('')
    setThemeToDelete(null)
    setDeletingThemeId(topic.id)
    try {
      await fetchJson<RegistryTheme>(
        buildProfessorThemePath(selectedTeacher.id, topic.id),
        {
          method: 'PATCH',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify({ active: false }),
        },
      )
      showToast('success', 'Tema deletado com sucesso.')
      reloadThemes()
    } catch (requestError: unknown) {
      showToast(
        'error',
        requestError instanceof ApiError
          ? requestError.message
          : 'Não foi possível deletar o tema. Tente novamente.',
      )
    } finally {
      setDeletingThemeId(null)
    }
  }

  const topicColumns = useMemo(
    () =>
      createTopicColumns({
        onView: handleViewTheme,
        onEdit: handleEditTheme,
        onDelete: handleDeleteTheme,
        onApply: handleApplyTheme,
        deletingThemeId,
        mode: isStudent ? 'apply' : 'manage',
      }),
    [
      handleViewTheme,
      handleEditTheme,
      handleDeleteTheme,
      handleApplyTheme,
      deletingThemeId,
      isStudent,
    ],
  )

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
  const canEditAvailability =
    !isStudent &&
    Boolean(
      linkedProfessor &&
      selectedTeacher &&
      linkedProfessor.id === selectedTeacher.id,
    )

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
    categories: appliedPublicationTypeFilter,
    yearMin: appliedPublicationYearMinFilter,
    yearMax: appliedPublicationYearMaxFilter,
    page: publicationPage,
    pageSize: publicationPageSize,
    enabled: Boolean(selectedTeacher?.id),
  })

  const publicationTypes = publicationFilterOptions.categories
  const publicationTypeOptions = publicationTypes.map((type) => ({ id: type, label: type }))
  const hasPublicationFilters =
    appliedPublicationNameFilter !== '' ||
    appliedPublicationTypeFilter.length > 0 ||
    appliedPublicationYearMinFilter !== '' ||
    appliedPublicationYearMaxFilter !== ''
  const hasDraftPublicationFilters =
    publicationNameFilter.trim() !== '' ||
    publicationTypeFilter.length > 0 ||
    publicationYearMinFilter.trim() !== '' ||
    publicationYearMaxFilter.trim() !== ''

  const handlePublicationSearch = () => {
    setAppliedPublicationNameFilter(publicationNameFilter.trim())
    setAppliedPublicationTypeFilter(publicationTypeFilter)
    setAppliedPublicationYearMinFilter(publicationYearMinFilter.trim())
    setAppliedPublicationYearMaxFilter(publicationYearMaxFilter.trim())
    setPublicationPage(1)
    reloadPublications()
  }

  const clearPublicationFilters = () => {
    setPublicationNameFilter('')
    setAppliedPublicationNameFilter('')
    setPublicationTypeFilter([])
    setAppliedPublicationTypeFilter([])
    setPublicationYearMinFilter('')
    setAppliedPublicationYearMinFilter('')
    setPublicationYearMaxFilter('')
    setAppliedPublicationYearMaxFilter('')
    setPublicationPage(1)
    reloadPublications()
  }

  const handleRetry = () => {
    if (!isTeacherProfilePage) reloadLinkedProfessor()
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
      {!loading && !error && isTeacherProfilePage && !selectedTeacher && (
        professors.length === 0 ? (
          <p className="dashboard-load-state" role="status">
            Nenhum docente foi encontrado.
          </p>
        ) : routeTeacherId ? (
          <p className="dashboard-load-state" role="status">
            O perfil docente solicitado não foi encontrado na lista carregada.
          </p>
        ) : (
          <div className="docente-profile-picker">
            <label htmlFor="profile-teacher">
              Selecione um docente para consultar o perfil
            </label>
            <select
              id="profile-teacher"
              value={selectedTeacherId}
              onChange={(event) => setSelectedTeacherId(event.target.value)}
            >
              <option value="">Selecione um docente</option>
              {professors.map((professor) => (
                <option key={professor.id} value={professor.id}>
                  {professor.name}
                </option>
              ))}
            </select>
          </div>
        )
      )}
      {!loading && !error && !isTeacherProfilePage && !linkedProfessor && (
        <p className="dashboard-load-state" role="status">
          Seu usuário não está vinculado a um cadastro docente.
        </p>
      )}
      {!loading && !error && !isTeacherProfilePage && linkedProfessor && !selectedTeacher && (
        <p className="dashboard-load-state" role="status">
          Não foi possível localizar os dados do docente vinculado.
        </p>
      )}

      {!loading && !error && selectedTeacher && (
        <>
          {isTeacherProfilePage && !routeTeacherId && (
            <div className="docente-profile-picker">
              <label htmlFor="profile-teacher">Docente do perfil</label>
              <select
                id="profile-teacher"
                value={selectedTeacherId}
                onChange={(event) => setSelectedTeacherId(event.target.value)}
              >
                {professors.map((professor) => (
                  <option key={professor.id} value={professor.id}>
                    {professor.name}
                  </option>
                ))}
              </select>
            </div>
          )}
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
                {canEditAvailability && (
                  <button
                    className="dashboard-button dashboard-button--primary"
                    type="button"
                    onClick={handleAvailabilityChange}
                    disabled={availabilitySaving}
                    aria-busy={availabilitySaving}
                  >
                    Alterar disponibilidade
                  </button>
                )}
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
                {isStudent ? (
                  <button
                    className="dashboard-button dashboard-button--primary"
                    type="button"
                    onClick={() =>
                      onNavigate('candidatura', { teacherId: selectedTeacher.id })
                    }
                  >
                    Enviar candidatura para um novo tema
                  </button>
                ) : (
                  <button
                    className="dashboard-button dashboard-button--primary"
                    type="button"
                    onClick={() =>
                      onNavigate('cadastrar-tema', { teacherId: selectedTeacher.id })
                    }
                  >
                    Adicionar tema
                  </button>
                )}
              </div>
              {themesError && !themesLoading ? (
                <div className="dashboard-load-error" role="alert">
                  <p>{themesError.message}</p>
                  <button type="button" onClick={reloadThemes}>
                    Tentar novamente
                  </button>
                </div>
              ) : (
                <DataTable
                  columns={topicColumns}
                  data={topics}
                  loading={themesLoading}
                  caption={`Temas ativos de ${selectedTeacher.name}`}
                  emptyMessage="Nenhum tema ativo informado para este docente."
                  regionLabel={`Temas ativos de ${selectedTeacher.name}`}
                  itemLabel={{
                    singular: 'tema',
                    plural: 'temas',
                    empty: 'Nenhum tema para exibir.',
                  }}
                />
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
                <form
                  className="publication-filters"
                  role="search"
                  aria-label="Filtrar publicações"
                  onSubmit={(event) => {
                    event.preventDefault()
                    handlePublicationSearch()
                  }}
                >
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
                  <div className="publication-filter publication-filter--type">
                    <label htmlFor="publication-type-filter">Tipo de publicação</label>
                    <MultiSelect
                      id="publication-type-filter"
                      ariaLabel="Tipo de publicação"
                      triggerClassName="publication-filter__multi-trigger"
                      options={publicationTypeOptions}
                      value={publicationTypeFilter}
                      onChange={setPublicationTypeFilter}
                      placeholder="Todos os tipos"
                      searchPlaceholder="Buscar tipo de publicação"
                      emptyLabel="Nenhum tipo encontrado para a busca."
                      selectAllLabel="Selecionar todos"
                      clearLabel="Desmarcar todos"
                      describeSelected={(count) =>
                        `${count} tipo${count === 1 ? '' : 's'} selecionado${count === 1 ? '' : 's'}`
                      }
                    />
                  </div>
                  <div
                    className="publication-filter publication-filter--year"
                    role="group"
                    aria-labelledby="publication-year-filter-label"
                  >
                    <span
                      className="publication-filter__group-label"
                      id="publication-year-filter-label"
                    >
                      Ano
                    </span>
                    <div className="publication-filter__year-range">
                      <div className="publication-filter__year-field">
                        <label htmlFor="publication-year-min-filter">Min</label>
                        <input
                          id="publication-year-min-filter"
                          type="number"
                          inputMode="numeric"
                          autoComplete="off"
                          min={1900}
                          max={2100}
                          placeholder="1900"
                          value={publicationYearMinFilter}
                          onChange={(event) => setPublicationYearMinFilter(event.target.value)}
                        />
                      </div>
                      <div className="publication-filter__year-field">
                        <label htmlFor="publication-year-max-filter">Max</label>
                        <input
                          id="publication-year-max-filter"
                          type="number"
                          inputMode="numeric"
                          autoComplete="off"
                          min={1900}
                          max={2100}
                          placeholder="2100"
                          value={publicationYearMaxFilter}
                          onChange={(event) => setPublicationYearMaxFilter(event.target.value)}
                        />
                      </div>
                    </div>
                  </div>
                  <div className="publication-filter__actions">
                    <Tooltip>
                      <TooltipTrigger
                        render={
                          <button
                            type="submit"
                            className="publication-filter__icon-button publication-filter__icon-button--primary"
                            aria-label="Pesquisar publicações"
                            disabled={!hasPublicationFilters && !hasDraftPublicationFilters}
                          />
                        }
                      >
                        <Search aria-hidden="true" />
                      </TooltipTrigger>
                      <TooltipContent>Pesquisar</TooltipContent>
                    </Tooltip>
                    <Tooltip>
                      <TooltipTrigger
                        render={
                          <button
                            type="button"
                            className="publication-filter__icon-button"
                            aria-label="Limpar filtros"
                            onClick={clearPublicationFilters}
                          />
                        }
                      >
                        <FilterX aria-hidden="true" />
                      </TooltipTrigger>
                      <TooltipContent>Limpar filtros</TooltipContent>
                    </Tooltip>
                  </div>
                </form>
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
        </>
      )}

      {!isStudent && (
      <AlertDialog
        open={themeToDelete !== null}
        onOpenChange={(open) => {
          if (!open && deletingThemeId === null) {
            setDeleteConfirmation('')
            setThemeToDelete(null)
          }
        }}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Deletar tema?</AlertDialogTitle>
            <AlertDialogDescription>
              Tem certeza que deseja deletar este tema? Essa ação não pode ser
              desfeita. Para confirmar, digite{' '}
              <code className="rounded bg-muted px-1 py-0.5 font-semibold text-foreground">
                {DELETE_CONFIRMATION_WORD}
              </code>{' '}
              abaixo.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <div className="grid gap-1.5">
            <label
              htmlFor={deleteConfirmationInputId}
              className="text-sm font-medium text-foreground"
            >
              Digite “{DELETE_CONFIRMATION_WORD}” para confirmar
            </label>
            <Input
              id={deleteConfirmationInputId}
              value={deleteConfirmation}
              onChange={(event) => setDeleteConfirmation(event.target.value)}
              autoComplete="off"
              autoFocus
              disabled={deletingThemeId !== null}
              placeholder={DELETE_CONFIRMATION_WORD}
            />
          </div>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={deletingThemeId !== null}>
              Cancelar
            </AlertDialogCancel>
            <AlertDialogAction
              type="button"
              variant="destructive"
              disabled={!canConfirmDelete || deletingThemeId !== null}
              onClick={handleConfirmDeleteTheme}
            >
              {deletingThemeId !== null ? 'Deletando...' : 'Deletar'}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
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
