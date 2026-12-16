import { useEffect, useRef, useState } from 'react'
import { ApiError, buildProfessorThemePath, fetchJson } from '../lib/api'
import type { RegistryTheme } from '../lib/types'

interface UseProfessorThemesArgs {
  professorId: string
  /** Quando `false`, nenhuma requisição é feita. */
  enabled?: boolean
}

interface UseProfessorThemesResult {
  themes: RegistryTheme[]
  loading: boolean
  error: ApiError | null
  reload: () => void
}

/**
 * Lista os temas de TCC de um docente via
 * `GET /registry/v1/professor/{professor_id}/theme`.
 */
export function useProfessorThemes({
  professorId,
  enabled = true,
}: UseProfessorThemesArgs): UseProfessorThemesResult {
  const trimmedProfessorId = professorId.trim()
  const active = enabled && trimmedProfessorId !== ''

  const [themes, setThemes] = useState<RegistryTheme[]>([])
  const [loading, setLoading] = useState(active)
  const [error, setError] = useState<ApiError | null>(null)
  const [reloadToken, setReloadToken] = useState(0)
  const requestId = useRef(0)

  const requestKey = `${trimmedProfessorId}|${reloadToken}|${active ? 'on' : 'off'}`
  const [prevKey, setPrevKey] = useState('')
  if (prevKey !== requestKey) {
    setPrevKey(requestKey)
    setThemes([])
    setLoading(active)
    setError(null)
  }

  useEffect(() => {
    const controller = new AbortController()
    if (!active) return () => controller.abort()

    const current = ++requestId.current
    fetchJson<RegistryTheme[]>(buildProfessorThemePath(trimmedProfessorId), {
      credentials: 'include',
      signal: controller.signal,
    })
      .then((response) => {
        if (controller.signal.aborted || current !== requestId.current) return
        setThemes(Array.isArray(response) ? response : [])
        setError(null)
        setLoading(false)
      })
      .catch((fetchError: unknown) => {
        if (controller.signal.aborted || current !== requestId.current) return
        if (fetchError instanceof DOMException && fetchError.name === 'AbortError') return
        setThemes([])
        setError(
          fetchError instanceof ApiError
            ? fetchError
            : new ApiError(null, 'Não foi possível carregar os temas do docente.'),
        )
        setLoading(false)
      })

    return () => controller.abort()
  }, [requestKey, active, trimmedProfessorId, reloadToken])

  return {
    themes,
    loading,
    error,
    reload: () => setReloadToken((token) => token + 1),
  }
}
