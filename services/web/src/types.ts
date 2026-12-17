export type UserProfile = 'guest' | 'student' | 'docente' | 'coordenador'

export type PageId =
  | 'sobre'
  | 'docentes'
  | 'candidatura'
  | 'grafo'
  | 'encontrar-orientacao'
  | 'cadastrar-tema'
  | 'editar-tema'
  | 'visualizar-tema'
  | 'gestao'
  | 'gestao-docentes'

export interface NavigationState {
  teacherId?: string
  topicId?: string
  topicTitle?: string
  topicDescription?: string
  topicAreas?: string[]
  notice?: string
}

export type NavigateToPage = (page: PageId, state?: NavigationState) => void

export interface NavigationPage {
  id: PageId
  label: string
  access: readonly UserProfile[]
  showInMenu?: boolean
}
