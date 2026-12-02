import { useEffect, useRef, useState } from 'react'
import { ApiError, buildSearchListPath, fetchJson } from '../lib/api'
import type {
  PageMetadata,
  SearchGraphFilters,
  SearchListProfessor,
  SearchListResponse,
} from '../lib/types'

interface UseSearchListArgs {
  /** Filtros já aplicados (confirmados via "Buscar"). */
  filters: SearchGraphFilters
  page: number
  pageSize: number
  /** Incrementado para forçar nova tentativa com os mesmos parâmetros. */
  reloadToken?: number
  /** Quando `false`, nenhuma requisição é feita e o resultado é vazio. */
  enabled?: boolean
}

interface UseSearchListResult {
  professors: SearchListProfessor[]
  metadata: PageMetadata
  loading: boolean
  error: ApiError | null
  /** Caminho relativo da última requisição. */
  requestPath: string
}

/**
 * Consulta `GET /search/v1/list` (público) com cancelamento.
 * Mesmos filtros/paginação do `/graph`; `data` é o array de docentes.
 */
export function useSearchList({ filters, page, pageSize, reloadToken = 0, enabled = true }: UseSearchListArgs): UseSearchListResult {
  const [professors, setProfessors] = useState<SearchListProfessor[]>([])
  const [metadata, setMetadata] = useState<PageMetadata>({ total: 0, page, page_size: pageSize })
  const [loading, setLoading] = useState(enabled)
  const [error, setError] = useState<ApiError | null>(null)
  const [requestPath, setRequestPath] = useState('')
  const requestId = useRef(0)

  // Marca nova requisição pendente quando filtros/página/tamanho mudam.
  const [prevKey, setPrevKey] = useState('')
  const requestKey = `${JSON.stringify([
    [...filters.knowledgeAreaIds].sort(),
    [...filters.organizationIds].sort(),
    [...filters.organizationalUnitIds].sort(),
    filters.available,
    filters.publicationTitle.trim(),
    filters.publicationYearMin.trim(),
    filters.publicationYearMax.trim(),
    filters.professorName.trim(),
    filters.themeTitle.trim(),
  ])}|${page}|${pageSize}|${reloadToken}|${enabled ? 'on' : 'off'}`
  if (prevKey !== requestKey) {
    setPrevKey(requestKey)
    setProfessors([])
    setMetadata({ total: 0, page, page_size: pageSize })
    setLoading(enabled)
    setError(null)
    setRequestPath('')
  }

  useEffect(() => {
    const controller = new AbortController()
    if (!enabled) return () => controller.abort()

    const current = ++requestId.current
    const path = buildSearchListPath({ filters, page, pageSize })

    fetchJson<SearchListResponse>(path, { signal: controller.signal })
      .then((response) => {
        if (controller.signal.aborted || current !== requestId.current) return
        setProfessors(Array.isArray(response?.data) ? response.data : [])
        setMetadata({
          total: Number(response?.metadata?.total ?? 0),
          page: Number(response?.metadata?.page ?? page),
          page_size: Number(response?.metadata?.page_size ?? pageSize),
        })
        setRequestPath(path)
        setError(null)
        setLoading(false)
      })
      .catch((fetchError: unknown) => {
        if (controller.signal.aborted) return
        if (current !== requestId.current) return
        if (fetchError instanceof DOMException && fetchError.name === 'AbortError') return
        setProfessors([])
        setMetadata({ total: 0, page, page_size: pageSize })
        setRequestPath(path)
        setError(
          fetchError instanceof ApiError
            ? fetchError
            : new ApiError(null, 'Não foi possível carregar a lista de docentes.'),
        )
        setLoading(false)
      })

    return () => controller.abort()
  }, [requestKey, filters, page, pageSize, reloadToken, enabled])

  return { professors, metadata, loading, error, requestPath }
}
