import { useEffect, useRef, useState } from 'react'
import { ApiError, buildProfessorPublicationListPath, fetchJson } from '../lib/api'
import type {
  PageMetadata,
  RegistryPublication,
  RegistryPublicationFilters,
  RegistryPublicationListResponse,
} from '../lib/types'

interface UseProfessorPublicationsArgs {
  professorId: string
  /** Busca textual no título (aplicada no servidor). */
  query: string
  /** Categorias exatas (aplicadas no servidor; vazio = sem filtro). */
  categories: string[]
  /** Ano mínimo inclusivo (aplicado no servidor; vazio = sem limite). */
  yearMin: string
  /** Ano máximo inclusivo (aplicado no servidor; vazio = sem limite). */
  yearMax: string
  /** Página atual (1-based). */
  page: number
  pageSize: number
  /** Quando `false`, nenhuma requisição é feita. */
  enabled?: boolean
}

interface UseProfessorPublicationsResult {
  publications: RegistryPublication[]
  metadata: PageMetadata
  totalPublications: number
  filterOptions: RegistryPublicationFilters
  loading: boolean
  error: ApiError | null
  reload: () => void
}

const EMPTY_FILTER_OPTIONS: RegistryPublicationFilters = { categories: [], years: [] }

/**
 * Lista as publicações de um docente via
 * `GET /registry/v1/professor/{professor_id}/publication`, com filtros e
 * paginação processados no back-end.
 */
export function useProfessorPublications({
  professorId,
  query,
  categories,
  yearMin,
  yearMax,
  page,
  pageSize,
  enabled = true,
}: UseProfessorPublicationsArgs): UseProfessorPublicationsResult {
  const trimmedProfessorId = professorId.trim()
  const trimmedQuery = query.trim()
  const categoriesKey = categories
    .map((category) => category.trim())
    .filter((category) => category !== '')
    .join('\u001f')
  const trimmedYearMin = yearMin.trim()
  const trimmedYearMax = yearMax.trim()
  const active = enabled && trimmedProfessorId !== ''

  const [publications, setPublications] = useState<RegistryPublication[]>([])
  const [metadata, setMetadata] = useState<PageMetadata>({ total: 0, page, page_size: pageSize })
  const [totalPublications, setTotalPublications] = useState(0)
  const [filterOptions, setFilterOptions] = useState<RegistryPublicationFilters>(EMPTY_FILTER_OPTIONS)
  const [loading, setLoading] = useState(active)
  const [error, setError] = useState<ApiError | null>(null)
  const [reloadToken, setReloadToken] = useState(0)
  const requestId = useRef(0)

  const [prevProfessorId, setPrevProfessorId] = useState(trimmedProfessorId)
  if (prevProfessorId !== trimmedProfessorId) {
    setPrevProfessorId(trimmedProfessorId)
    setTotalPublications(0)
    setFilterOptions(EMPTY_FILTER_OPTIONS)
  }

  const requestKey = `${trimmedProfessorId}|${trimmedQuery}|${categoriesKey}|${trimmedYearMin}|${trimmedYearMax}|${page}|${pageSize}|${reloadToken}|${active ? 'on' : 'off'}`
  const [prevKey, setPrevKey] = useState('')
  if (prevKey !== requestKey) {
    setPrevKey(requestKey)
    setPublications([])
    setMetadata({ total: 0, page, page_size: pageSize })
    setLoading(active)
    setError(null)
  }

  useEffect(() => {
    const controller = new AbortController()
    if (!active) return () => controller.abort()

    const current = ++requestId.current
    const path = buildProfessorPublicationListPath({
      professorId: trimmedProfessorId,
      q: trimmedQuery,
      category: categoriesKey === '' ? [] : categoriesKey.split('\u001f'),
      yearMin: trimmedYearMin,
      yearMax: trimmedYearMax,
      page,
      pageSize,
    })

    fetchJson<RegistryPublicationListResponse>(path, { signal: controller.signal })
      .then((response) => {
        if (controller.signal.aborted || current !== requestId.current) return
        const data = Array.isArray(response?.data) ? response.data : []
        const categories = Array.isArray(response?.filters?.categories)
          ? response.filters.categories
          : []
        const years = Array.isArray(response?.filters?.years)
          ? response.filters.years
          : []
        setPublications(data)
        setMetadata({
          total: Number(response?.meta?.total ?? 0),
          page: Number(response?.meta?.page ?? page),
          page_size: Number(response?.meta?.page_size ?? pageSize),
        })
        setTotalPublications(
          Number(response?.total_publications ?? response?.meta?.total ?? 0),
        )
        setFilterOptions({ categories, years })
        setError(null)
        setLoading(false)
      })
      .catch((fetchError: unknown) => {
        if (controller.signal.aborted) return
        if (current !== requestId.current) return
        if (fetchError instanceof DOMException && fetchError.name === 'AbortError') return
        setPublications([])
        setMetadata({ total: 0, page, page_size: pageSize })
        setError(
          fetchError instanceof ApiError
            ? fetchError
            : new ApiError(null, 'Não foi possível carregar as publicações do docente.'),
        )
        setLoading(false)
      })

    return () => controller.abort()
  }, [
    requestKey,
    active,
    trimmedProfessorId,
    trimmedQuery,
    categoriesKey,
    trimmedYearMin,
    trimmedYearMax,
    page,
    pageSize,
    reloadToken,
  ])

  return {
    publications,
    metadata,
    totalPublications,
    filterOptions,
    loading,
    error,
    reload: () => setReloadToken((token) => token + 1),
  }
}
