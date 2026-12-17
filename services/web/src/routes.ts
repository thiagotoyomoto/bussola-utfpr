import type { PageId } from './types'

export const PAGE_PATHS: Record<PageId, string> = {
  sobre: '/',
  docentes: '/docente/perfil',
  candidatura: '/candidatura',
  grafo: '/grafo',
  'encontrar-orientacao': '/grafo',
  'perfil-docente': '/perfil-docente',
  'cadastrar-tema': '/docente/perfil/tema/cadastrar',
  'editar-tema': '/docente/perfil/tema/editar',
  gestao: '/gestao',
  'gestao-docentes': '/gestao/docentes',
}

export function buildEditThemePath(themeId: string): string {
  return `/docente/perfil/tema/${encodeURIComponent(themeId)}/editar`
}
