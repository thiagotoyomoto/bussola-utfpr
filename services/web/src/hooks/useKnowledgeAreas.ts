import { useEffect, useRef, useState } from 'react'
import { ApiError, buildKnowledgeAreaListPath, fetchJson } from '../lib/api'
import type { KnowledgeArea, KnowledgeAreaList } from '../lib/types'

interface UseKnowledgeAreasArgs {
  /** Texto livre (nome ou caminho parcial). Vazio lista tudo. */
  query: string
  /** Tamanho da página interna (1–100). Todas as páginas são buscadas. */
  pageSize?: number
  /** Quando `false`, nenhuma requisição é feita. */
  enabled?: boolean
}

interface UseKnowledgeAreasResult {
  areas: KnowledgeArea[]
  total: number
  loading: boolean
  error: ApiError | null
}

const AUTOCOMPLETE_DEBOUNCE_MS = 250

/**
 * Lista áreas via `GET /registry/v1/knowledge-area`, buscando **todas**
 * as páginas (`page=1..N`, `page_size=100`) e mesclando por `id`.
 *
 * - Sem pesquisa (`q` vazio): lista tudo. Com 1 char: limpa sem request.
 * - Com 2+ chars: filtra no servidor (debounce ~250ms).
 * - Cancela a request anterior via `AbortController` e ignora respostas stale.
 * - `data` nunca é `null` no contrato; normaliza para `[]` por segurança.
 */
export function useKnowledgeAreas({
  query,
  pageSize = 100,
  enabled = true,
}: UseKnowledgeAreasArgs): UseKnowledgeAreasResult {
  const trimmed = query.trim()
  const shouldFetch = enabled && (trimmed === '' || trimmed.length >= 2)
  // Chave estável para o efeito; evita refetch por identidade de `query`.
  const requestKey = shouldFetch ? `${trimmed}|${pageSize}` : ''

  const [areas, setAreas] = useState<KnowledgeArea[]>([])
  const [total, setTotal] = useState(0)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<ApiError | null>(null)
  const requestId = useRef(0)

  // Ajuste de estado na fase de render (padrão usado nos demais hooks):
  // com 1 char, limpa resultados sem request.
  const [prevKey, setPrevKey] = useState(requestKey)
  if (prevKey !== requestKey) {
    setPrevKey(requestKey)
    setAreas([])
    setTotal(0)
    setError(null)
    setLoading(requestKey !== '')
  }

  useEffect(() => {
    if (requestKey === '') return

    const current = ++requestId.current
    const controller = new AbortController()
    const timeoutId = window.setTimeout(() => {
      fetchJson<KnowledgeAreaList>(buildKnowledgeAreaListPath({ q: trimmed, page: 1, pageSize }), {
        signal: controller.signal,
      })
        .then((first) => {
          if (controller.signal.aborted || current !== requestId.current) return null
          const firstData = Array.isArray(first?.data) ? first.data : []
          const totalCount = Number(first?.meta?.total ?? firstData.length)
          const totalPages = Math.max(1, Math.ceil(totalCount / pageSize))
          if (totalPages <= 1) return { list: firstData, totalCount }
          const rest = Array.from({ length: totalPages - 1 }, (_, index) => index + 2).map((page) =>
            fetchJson<KnowledgeAreaList>(buildKnowledgeAreaListPath({ q: trimmed, page, pageSize }), {
              signal: controller.signal,
            }),
          )
          return Promise.all(rest).then((pages) => {
            if (controller.signal.aborted || current !== requestId.current) return null
            const merged = [...firstData]
            const seen = new Set(firstData.map((area) => area.id))
            for (const pageResult of pages) {
              const data = Array.isArray(pageResult?.data) ? pageResult.data : []
              for (const area of data) {
                if (area && typeof area.id === 'string' && !seen.has(area.id)) {
                  seen.add(area.id)
                  merged.push(area)
                }
              }
            }
            return { list: merged, totalCount }
          })
        })
        .then((result) => {
          if (!result || controller.signal.aborted || current !== requestId.current) return
          setAreas(result.list)
          setTotal(result.totalCount)
          setError(null)
          setLoading(false)
        })
        .catch((fetchError: unknown) => {
          if (controller.signal.aborted) return
          if (current !== requestId.current) return
          if (fetchError instanceof DOMException && fetchError.name === 'AbortError') return
          setAreas([])
          setTotal(0)
          setError(
            fetchError instanceof ApiError
              ? fetchError
              : new ApiError(null, 'Não foi possível carregar as áreas de conhecimento.'),
          )
          setLoading(false)
        })
    }, AUTOCOMPLETE_DEBOUNCE_MS)

    return () => {
      window.clearTimeout(timeoutId)
      controller.abort()
    }
  }, [requestKey, trimmed, pageSize])

  return { areas, total, loading, error }
}
