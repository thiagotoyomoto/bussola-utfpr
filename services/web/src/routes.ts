import type { PageId } from './types'

export const PAGE_PATHS: Record<PageId, string> = {
  sobre: '/',
  docentes: '/docente/perfil',
  candidatura: '/candidatura',
  grafo: '/grafo',
  'encontrar-orientacao': '/grafo',
  'cadastrar-tema': '/docente/perfil/tema/cadastrar',
  'editar-tema': '/docente/perfil/tema/editar',
  'visualizar-tema': '/docente/perfil/tema',
  gestao: '/gestao',
  'gestao-docentes': '/gestao/docentes',
}

export function buildEditThemePath(themeId: string): string {
  return `/docente/perfil/tema/${encodeURIComponent(themeId)}/editar`
}

export function buildViewThemePath(themeId: string): string {
  return `/docente/perfil/tema/${encodeURIComponent(themeId)}`
}
