import { ApiError, fetchJson } from './api'
import type { UserProfile } from '../types'

export interface AuthUser {
  id: string
  email: string
  name: string
  picture_url?: string | null
  roles: string[]
}

export function profileFromRoles(roles: string[]): UserProfile {
  if (roles.includes('admin') || roles.includes('coordinator')) return 'coordenador'
  if (roles.includes('tcc-professor') || roles.includes('professor')) return 'docente'
  if (roles.includes('student')) return 'student'
  return 'guest'
}

export function roleLabelForProfile(profile: UserProfile): string {
  switch (profile) {
    case 'student':
      return 'Estudante'
    case 'docente':
      return 'Docente'
    case 'coordenador':
      return 'Coordenação'
    default:
      return 'Visitante'
  }
}

export function displayNameForUser(user: AuthUser): string {
  const name = user.name?.trim()
  if (name) return name
  const email = user.email?.trim()
  if (email) return email
  return 'Perfil'
}

export function initialForUser(user: AuthUser): string {
  const base = displayNameForUser(user).trim()
  return base ? base.charAt(0).toUpperCase() : 'P'
}

/**
 * Busca o usuário corrente em `GET /auth/v1/me` (cookie de sessão).
 *
 * - `200`: retorna o usuário autenticado com `roles` ordenadas.
 * - `401`: sessão ausente/inválida → retorna `null` (visitante).
 * - demais falhas (rede, 5xx): propaga `ApiError` para o chamador decidir.
 */
export async function fetchCurrentUser(signal?: AbortSignal): Promise<AuthUser | null> {
  try {
    const user = await fetchJson<AuthUser>('/auth/v1/me', {
      credentials: 'include',
      signal,
    })
    return {
      ...user,
      roles: Array.isArray(user.roles) ? user.roles : [],
    }
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) return null
    throw error
  }
}

export async function logoutCurrentUser(): Promise<void> {
  try {
    await fetchJson<unknown>('/auth/v1/logout', {
      method: 'POST',
      credentials: 'include',
    })
  } catch (error) {
    if (error instanceof ApiError && (error.status === 401 || error.status === 404)) return
    throw error
  }
}
