import { useEffect, useRef, useState } from 'react'
import { ApiError, fetchJson } from '../lib/api'
import type { OrganizationalUnit } from '../lib/types'

interface UseOrganizationalUnitsResult {
  units: OrganizationalUnit[]
  loading: boolean
  error: ApiError | null
}

const UNITS_SEARCH_DEBOUNCE_MS = 250

/**
 * Lista unidades via fan-out: `GET /registry/v1/organization/{id}/organizational-unit`
 * para cada `organizationId`, mesclando e deduplicando por `id`.
 *
 * - Sem organizações selecionadas: retorna `[]` sem requisição.
 * - Com `query` (trim): filtra no servidor via `?q=` (debounce ~250ms),
 *   busca insensível a caixa e acentos por nome ou sigla.
 * - Sem `query`: busca imediata, sem debounce (comportamento original).
 * - Usa `allSettled`: mantém sucessos parciais e expõe o primeiro erro.
 * - Trocar de organização limpa a lista; só trocar a busca mantém os
 *   resultados anteriores visíveis até a resposta chegar.
 */
export function useOrganizationalUnits(
  organizationIds: readonly string[],
  query = '',
): UseOrganizationalUnitsResult {
  const orgKey = [...new Set(organizationIds)].filter(Boolean).sort().join('|')
  const trimmed = query.trim()
  const [units, setUnits] = useState<OrganizationalUnit[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<ApiError | null>(null)
  const requestId = useRef(0)

  // Ajuste de estado na fase de render (padrão recomendado pelo React):
  // reseta o status quando as organizações selecionadas mudam, sem
  // `setState` síncrono dentro do efeito.
  const [prevOrgKey, setPrevOrgKey] = useState(orgKey)
  if (prevOrgKey !== orgKey) {
    setPrevOrgKey(orgKey)
    setUnits([])
    setError(null)
    setLoading(orgKey !== '')
  }

  useEffect(() => {
    const ids = orgKey === '' ? [] : orgKey.split('|')
    if (ids.length === 0) return

    const current = ++requestId.current
    const controller = new AbortController()
    // Busca textual espera o usuário parar de digitar; listagem cheia é imediata.
    const delayMs = trimmed === '' ? 0 : UNITS_SEARCH_DEBOUNCE_MS
    const timeoutId = window.setTimeout(() => {
      if (controller.signal.aborted || current !== requestId.current) return
      setLoading(true)

      const search = trimmed === '' ? '' : `?q=${encodeURIComponent(trimmed)}`
      const requests = ids.map((organizationId) =>
        fetchJson<OrganizationalUnit[] | null>(
          `/registry/v1/organization/${encodeURIComponent(organizationId)}/organizational-unit${search}`,
          { signal: controller.signal },
        ),
      )

      Promise.allSettled(requests)
        .then((results) => {
          if (controller.signal.aborted || current !== requestId.current) return
          const merged = new Map<string, OrganizationalUnit>()
          let firstError: ApiError | null = null
          for (const result of results) {
            if (result.status === 'fulfilled') {
              const list = Array.isArray(result.value) ? result.value : []
              for (const unit of list) {
                if (unit && typeof unit.id === 'string' && !merged.has(unit.id)) {
                  merged.set(unit.id, unit)
                }
              }
            } else {
              const reason = result.reason as unknown
              if (!firstError) {
                firstError =
                  reason instanceof ApiError
                    ? reason
                    : new ApiError(null, 'Não foi possível carregar as unidades organizacionais.')
              }
            }
          }
          setUnits(
            [...merged.values()].sort((a, b) =>
              (a.acronym || a.name || a.id).localeCompare(b.acronym || b.name || b.id, 'pt-BR'),
            ),
          )
          setError(firstError)
          setLoading(false)
        })
        .catch(() => {
          if (controller.signal.aborted || current !== requestId.current) return
          setUnits([])
          setError(new ApiError(null, 'Não foi possível carregar as unidades organizacionais.'))
          setLoading(false)
        })
    }, delayMs)

    return () => {
      window.clearTimeout(timeoutId)
      controller.abort()
    }
  }, [orgKey, trimmed])

  return { units, loading, error }
}
