import type { SearchGraphFilters, SearchListSortField, SearchListSortOrder } from './types'

/**
 * Base da API sem hardcode.
 *
 * Ordem de precedência:
 * 1. Runtime: `window.__APP_CONFIG__.API_BASE_URL`, gerado no startup do
 *    container nginx a partir de `$API_BASE_URL` (`docker-entrypoint.d/30-config-js.sh`,
 *    servido como `/config.js`). Aceita caminho relativo (`/api`, `""`) ou
 *    URL absoluta (`http://189.24.27.136:9081`, com ou sem sufixo `/api`).
 *    Permite trocar a API sem rebuild — basta reiniciar o container.
 * 2. Build-time: `VITE_API_BASE_URL` (fallback quando `/config.js` não existe
 *    ou não define a chave, ex.: `vite dev`).
 * 3. Default: `http://localhost:8080`.
 * - String vazia (`""`) usa origem relativa (mesma origem), o que permite
 *   usar o proxy de dev do Vite (`/search`, `/registry` -> `http://localhost:8080`)
 *   sem CORS.
 */
function readRuntimeApiBaseUrl(): string | undefined {
  if (typeof window === 'undefined') return undefined
  const raw = window.__APP_CONFIG__?.API_BASE_URL
  return typeof raw === 'string' ? raw : undefined
}

export function getApiBaseUrl(): string {
  const runtime = readRuntimeApiBaseUrl()
  if (runtime !== undefined) {
    if (runtime.trim() === '') return ''
    return runtime.trim().replace(/\/+$/, '')
  }
  const raw = import.meta.env.VITE_API_BASE_URL as string | undefined
  if (raw !== undefined && raw.trim() === '') return ''
  if (!raw || !raw.trim()) return 'http://localhost:8080'
  return raw.trim().replace(/\/+$/, '')
}

export function buildApiUrl(path: string): string {
  const base = getApiBaseUrl()
  const normalized = path.startsWith('/') ? path : `/${path}`
  if (!base) return normalized
  return `${base}${normalized}`
}

/** UUID canônico (minúsculo, com hífens). */
const CANONICAL_UUID_RE =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/

export function normalizeUuid(value: string): string {
  return value.trim().toLowerCase()
}

export function isCanonicalUuid(value: string): boolean {
  return CANONICAL_UUID_RE.test(normalizeUuid(value))
}

export class ApiError extends Error {
  status: number | null
  backendMessage: string | null

  constructor(status: number | null, message: string, backendMessage?: string | null) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.backendMessage = backendMessage ?? null
  }

  get isBadRequest(): boolean {
    return this.status === 400
  }

  get isServiceUnavailable(): boolean {
    return this.status === 503 || this.status === 504
  }
}

function friendlyMessageForStatus(status: number | null, backendMessage: string | null): string {
  if (status === 400) {
    return backendMessage || 'Parâmetros de busca inválidos. Revise os filtros e tente novamente.'
  }
  if (status === 503) {
    return 'Serviço de busca indisponível (Fuseki). Tente novamente em instantes.'
  }
  if (status === 504) {
    return 'A busca demorou demais para responder (timeout). Tente novamente ou reduza os filtros.'
  }
  if (status === 500) {
    return 'Erro inesperado no servidor. Tente novamente em instantes.'
  }
  if (status !== null) {
    return backendMessage || `A API respondeu com status ${status}. Tente novamente.`
  }
  return 'Não foi possível alcançar a API. Verifique VITE_API_BASE_URL, rede ou CORS.'
}

export interface FetchJsonOptions extends Omit<RequestInit, 'signal'> {
  signal?: AbortSignal
  /** Timeout em ms (default 20000). `0` desabilita. */
  timeoutMs?: number
}

/**
 * `fetch` com `AbortController` + timeout e tratamento de `{ error }`.
 *
 * - `2xx`: retorna o JSON (ou `null` para 204).
 * - `400/500/503/504`: extrai `{ error }` do corpo e lança `ApiError`
 *   com a mensagem do back-end preservada (`backendMessage`).
 * - Falha de rede/CORS/abort por timeout: lança `ApiError` com `status: null`.
 */
export async function fetchJson<T>(pathOrUrl: string, options: FetchJsonOptions = {}): Promise<T> {
  const { timeoutMs = 20000, signal: externalSignal, ...init } = options
  const url = pathOrUrl.startsWith('http://') || pathOrUrl.startsWith('https://') ? pathOrUrl : buildApiUrl(pathOrUrl)

  const controller = new AbortController()
  const onExternalAbort = () => controller.abort(externalSignal?.reason)
  if (externalSignal) {
    if (externalSignal.aborted) controller.abort(externalSignal.reason)
    else externalSignal.addEventListener('abort', onExternalAbort, { once: true })
  }

  const timeoutId = timeoutMs > 0 ? window.setTimeout(() => controller.abort(new DOMException('Timeout', 'TimeoutError')), timeoutMs) : null

  try {
    let response: Response
    try {
      response = await fetch(url, { ...init, signal: controller.signal })
    } catch (error) {
      if (controller.signal.aborted && !externalSignal?.aborted) {
        throw new ApiError(null, 'A busca demorou demais para responder (timeout). Tente novamente ou reduza os filtros.')
      }
      if (error instanceof DOMException && (error.name === 'AbortError' || error.name === 'TimeoutError')) {
        if (externalSignal?.aborted) throw error
        throw new ApiError(null, 'A busca demorou demais para responder (timeout). Tente novamente ou reduza os filtros.')
      }
      throw new ApiError(
        null,
        'Não foi possível alcançar a API. Verifique VITE_API_BASE_URL, rede ou CORS.',
      )
    }

    let body: unknown = null
    const text = await response.text().catch(() => '')
    if (text) {
      try {
        body = JSON.parse(text) as unknown
      } catch {
        body = null
      }
    }

    if (!response.ok) {
      const backendMessage =
        typeof body === 'object' && body !== null && 'error' in body && typeof (body as { error: unknown }).error === 'string'
          ? ((body as { error: string }).error as string)
          : null
      throw new ApiError(response.status, friendlyMessageForStatus(response.status, backendMessage), backendMessage)
    }

    return body as T
  } finally {
    if (timeoutId !== null) window.clearTimeout(timeoutId)
    externalSignal?.removeEventListener('abort', onExternalAbort)
  }
}

export interface SearchGraphQuery {
  filters: SearchGraphFilters
  page: number
  pageSize: number
  /** Ordenação explícita (apenas `/search/v1/list`). Ausente mantém o default da API. */
  sort?: SearchListSortField
  /** Direção da ordenação explícita. Ausente mantém `asc`. */
  order?: SearchListSortOrder
}

/**
 * Constrói a query de `/search/v1/graph` com `URLSearchParams.append()`
 * para chaves repetidas (`knowledge_area`, `organization`, `organizational_unit`).
 *
 * Os filtros textuais (`publication.title`, `professor.name`, `theme.name`)
 * e de ano (`publication.year.min`, `publication.year.max`) usam `set()`
 * (não repetíveis, como `available`): repetir no endpoint
 * retorna 400. `publication.title` e `theme.name` usam BM25 no Postgres;
 * `professor.name` é full text básico no grafo (case insensitive, sem acento).
 * `publication.year.min/max` filtram por ano via SPARQL (`min <= max`,
 * entre 1900 e o ano atual; só `min` assume `max` = ano atual).
 *
 * Ex: `/search/v1/graph?organization=<uuid>&organizational_unit=<uuid>&organizational_unit=<uuid>&publication.title=dados&publication.year.min=2020&publication.year.max=2024&professor.name=maria&theme.name=busca&page=1&page_size=20`
 */
export function buildSearchGraphQuery({ filters, page, pageSize, sort, order }: SearchGraphQuery): string {
  const params = new URLSearchParams()
  for (const id of filters.knowledgeAreaIds) params.append('knowledge_area', id)
  for (const id of filters.organizationIds) params.append('organization', id)
  for (const id of filters.organizationalUnitIds) params.append('organizational_unit', id)
  if (filters.available !== null) params.append('available', String(filters.available))
  const publicationTitle = filters.publicationTitle.trim()
  if (publicationTitle) params.set('publication.title', publicationTitle)
  const publicationYearMin = filters.publicationYearMin.trim()
  if (publicationYearMin) params.set('publication.year.min', publicationYearMin)
  const publicationYearMax = filters.publicationYearMax.trim()
  if (publicationYearMax) params.set('publication.year.max', publicationYearMax)
  const professorName = filters.professorName.trim()
  if (professorName) params.set('professor.name', professorName)
  const professorId = filters.professorId?.trim() ?? ''
  if (professorId) params.set('professor.id', professorId)
  const themeTitle = filters.themeTitle.trim()
  if (themeTitle) params.set('theme.name', themeTitle)
  const themeCountMin = filters.themeCountMin?.trim() ?? ''
  if (themeCountMin) params.set('theme.count.min', themeCountMin)
  const themeCountMax = filters.themeCountMax?.trim() ?? ''
  if (themeCountMax) params.set('theme.count.max', themeCountMax)
  if (sort) params.set('sort', sort)
  if (order) params.set('order', order)
  params.append('page', String(page))
  params.append('page_size', String(pageSize))
  return params.toString()
}

export function buildSearchGraphPath(query: SearchGraphQuery): string {
  const qs = buildSearchGraphQuery(query)
  return `/search/v1/graph${qs ? `?${qs}` : ''}`
}

export function buildSearchGraphUrl(query: SearchGraphQuery): string {
  return buildApiUrl(buildSearchGraphPath(query))
}

export function buildSearchListPath(query: SearchGraphQuery): string {
  const qs = buildSearchGraphQuery(query)
  return `/search/v1/list${qs ? `?${qs}` : ''}`
}

export function buildSearchListUrl(query: SearchGraphQuery): string {
  return buildApiUrl(buildSearchListPath(query))
}

export function buildProfessorThemePath(professorId: string, themeId?: string): string {
  const base = `/registry/v1/professor/${encodeURIComponent(professorId)}/theme`
  return themeId ? `${base}/${encodeURIComponent(themeId)}` : base
}

export function buildProfessorAvailabilityPath(
  professorId: string,
  availabilityId?: string,
): string {
  const base = `/registry/v1/professor/${encodeURIComponent(professorId)}/availability`
  return availabilityId ? `${base}/${encodeURIComponent(availabilityId)}` : base
}

export function buildAcademicTermListPath(organizationId: string): string {
  return `/registry/v1/organization/${encodeURIComponent(organizationId)}/academic-term`
}

export interface ProfessorPublicationListQuery {
  professorId: string
  q?: string
  /** Categoria exata; aceita lista para multi-seleção (enviada como `category` repetido). */
  category?: string | string[]
  /** Ano mínimo (inclusive). Enviado como `year_min`. */
  yearMin?: string | number
  /** Ano máximo (inclusive). Enviado como `year_max`. */
  yearMax?: string | number
  page?: number
  pageSize?: number
}

/**
 * Constrói a query de `GET /registry/v1/professor/{professor_id}/publication`
 * (paginado e filtrado no back-end). `q` busca no título (caixa/acentos
 * ignorados), `category` é igualdade exata (repetível, combinada com OR) e
 * `yearMin`/`yearMax` limitam o ano (inclusive).
 */
export function buildProfessorPublicationListQuery({
  q = '',
  category = '',
  yearMin = '',
  yearMax = '',
  page = 1,
  pageSize = 10,
}: Omit<ProfessorPublicationListQuery, 'professorId'> = {}): string {
  const params = new URLSearchParams()
  const trimmedQuery = q.trim()
  if (trimmedQuery) params.set('q', trimmedQuery)
  const categories = Array.isArray(category) ? category : [category]
  for (const item of categories) {
    const trimmedCategory = item.trim()
    if (trimmedCategory) params.append('category', trimmedCategory)
  }
  const trimmedYearMin = String(yearMin).trim()
  if (trimmedYearMin) params.set('year_min', trimmedYearMin)
  const trimmedYearMax = String(yearMax).trim()
  if (trimmedYearMax) params.set('year_max', trimmedYearMax)
  params.set('page', String(page))
  params.set('page_size', String(pageSize))
  return params.toString()
}

export function buildProfessorPublicationListPath({
  professorId,
  ...query
}: ProfessorPublicationListQuery): string {
  const qs = buildProfessorPublicationListQuery(query)
  return `/registry/v1/professor/${encodeURIComponent(professorId)}/publication${qs ? `?${qs}` : ''}`
}

export function buildProfessorPublicationListUrl(query: ProfessorPublicationListQuery): string {
  return buildApiUrl(buildProfessorPublicationListPath(query))
}

export interface KnowledgeAreaListQuery {
  q?: string
  page?: number
  pageSize?: number
}

/**
 * Constrói a query de `GET /registry/v1/knowledge-area` com `set()`
 * (parâmetros não repetíveis: repetir `q`/`page`/`page_size` → 400).
 *
 * Ex: `/registry/v1/knowledge-area?q=ciencia&page=1&page_size=10`
 */
export function buildKnowledgeAreaListQuery({ q = '', page = 1, pageSize = 20 }: KnowledgeAreaListQuery = {}): string {
  const params = new URLSearchParams()
  const trimmed = q.trim()
  if (trimmed) params.set('q', trimmed)
  params.set('page', String(page))
  params.set('page_size', String(pageSize))
  return params.toString()
}

export function buildKnowledgeAreaListPath(query: KnowledgeAreaListQuery = {}): string {
  const qs = buildKnowledgeAreaListQuery(query)
  return `/registry/v1/knowledge-area${qs ? `?${qs}` : ''}`
}

export function buildKnowledgeAreaListUrl(query: KnowledgeAreaListQuery = {}): string {
  return buildApiUrl(buildKnowledgeAreaListPath(query))
}
