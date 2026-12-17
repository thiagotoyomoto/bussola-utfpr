import { useEffect, useRef, useState } from 'react'
import { ApiError, fetchJson } from '../lib/api'
import type { RegistryProfessor } from '../lib/types'

interface UseLinkedProfessorArgs {
  /** Quando `false`, nenhuma requisição é feita e o resultado fica vazio. */
  enabled?: boolean
}

interface UseLinkedProfessorResult {
  professor: RegistryProfessor | null
  loading: boolean
  error: ApiError | null
  reload: () => void
}

/**
 * Busca o docente vinculado ao usuário autenticado em
 * `GET /registry/v1/professor/by-user`. A associação vive no registry
 * (`registry.professor_user`); 404 significa que não há vínculo.
 */
export function useLinkedProfessor({
  enabled = true,
}: UseLinkedProfessorArgs = {}): UseLinkedProfessorResult {
  const [professor, setProfessor] = useState<RegistryProfessor | null>(null)
  const [loading, setLoading] = useState(enabled)
  const [error, setError] = useState<ApiError | null>(null)
  const [reloadToken, setReloadToken] = useState(0)
  const requestId = useRef(0)

  const requestKey = `${enabled ? 'on' : 'off'}|${reloadToken}`
  const [prevKey, setPrevKey] = useState('')
  if (prevKey !== requestKey) {
    setPrevKey(requestKey)
    setLoading(enabled)
    setError(null)
    if (!enabled) setProfessor(null)
  }

  useEffect(() => {
    const controller = new AbortController()
    if (!enabled) return () => controller.abort()
    const current = ++requestId.current

    fetchJson<RegistryProfessor>('/registry/v1/professor/by-user', {
      credentials: 'include',
      signal: controller.signal,
    })
      .then((data) => {
        if (controller.signal.aborted || current !== requestId.current) return
        setProfessor(data)
        setError(null)
        setLoading(false)
      })
      .catch((fetchError: unknown) => {
        if (controller.signal.aborted || current !== requestId.current) return
        if (fetchError instanceof DOMException && fetchError.name === 'AbortError') return
        setProfessor(null)
        if (fetchError instanceof ApiError && fetchError.status === 404) {
          setError(null)
        } else {
          setError(
            fetchError instanceof ApiError
              ? fetchError
              : new ApiError(null, 'Não foi possível carregar o docente vinculado.'),
          )
        }
        setLoading(false)
      })

    return () => controller.abort()
  }, [enabled, requestKey])

  return {
    professor,
    loading,
    error,
    reload: () => setReloadToken((token) => token + 1),
  }
}
