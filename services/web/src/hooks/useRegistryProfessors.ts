import { useEffect, useRef, useState } from 'react'
import { ApiError, fetchJson } from '../lib/api'
import type { RegistryProfessor } from '../lib/types'

interface UseRegistryProfessorsResult {
  professors: RegistryProfessor[]
  loading: boolean
  error: ApiError | null
  reload: () => void
}

export function useRegistryProfessors(): UseRegistryProfessorsResult {
  const [professors, setProfessors] = useState<RegistryProfessor[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<ApiError | null>(null)
  const [reloadToken, setReloadToken] = useState(0)
  const requestId = useRef(0)

  const [previousToken, setPreviousToken] = useState(reloadToken)
  if (previousToken !== reloadToken) {
    setPreviousToken(reloadToken)
    setLoading(true)
    setError(null)
  }

  useEffect(() => {
    const controller = new AbortController()
    const current = ++requestId.current

    fetchJson<RegistryProfessor[] | null>('/registry/v1/professor', {
      signal: controller.signal,
    })
      .then((data) => {
        if (controller.signal.aborted || current !== requestId.current) return
        setProfessors(Array.isArray(data) ? data : [])
        setError(null)
        setLoading(false)
      })
      .catch((fetchError: unknown) => {
        if (controller.signal.aborted || current !== requestId.current) return
        setProfessors([])
        setError(
          fetchError instanceof ApiError
            ? fetchError
            : new ApiError(null, 'Não foi possível carregar os docentes cadastrados.'),
        )
        setLoading(false)
      })

    return () => controller.abort()
  }, [reloadToken])

  return {
    professors,
    loading,
    error,
    reload: () => setReloadToken((token) => token + 1),
  }
}
