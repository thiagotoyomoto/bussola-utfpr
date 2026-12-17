/**
 * Tipos que espelham os JSONs do back-end.
 *
 * Fontes do contrato (quando o back-end Go está disponível):
 * - `GET /search/v1/graph` -> `{ metadata, data: { nodes, edges } }`
 * - `GET /registry/v1/organization` -> `Organization[]`
 * - `GET /registry/v1/organization/{id}/organizational-unit` -> `OrganizationalUnit[]`
 *
 * Listas nunca são `null` no contrato; a normalização em `src/lib/api.ts`
 * e nos hooks garante `[]` mesmo quando o servidor retorna `null`.
 */

export type GraphNodeType =
  | 'professor'
  | 'organizational_unit'
  | 'organization'
  | 'knowledge_area'
  | 'tcc_theme'
  | 'publication'
  | 'availability'

export type GraphEdgeLabel =
  | 'facultyMemberIn'
  | 'organizationalUnitOf'
  | 'hasKnowledgeArea'
  | 'broader'
  | 'subject'
  | 'hasPublication'
  | 'hasAvailability'

export interface GraphNode {
  id: string
  type: GraphNodeType
  label: string
}

export interface GraphEdge {
  /** `source-target`, deduplicada pelo back-end. */
  id: string
  source: string
  target: string
  label: GraphEdgeLabel | string
}

export interface PageMetadata {
  total: number
  page: number
  page_size: number
}

export interface SearchGraphData {
  nodes: GraphNode[]
  edges: GraphEdge[]
}

export interface SearchGraphResponse {
  metadata: PageMetadata
  data: SearchGraphData
}

export interface SearchListOrganization {
  id: string
  name: string
  institution_id: string
  institution_name: string
}

export interface SearchListKnowledgeArea {
  id: string
  name: string
  path: string
}

export interface SearchListTheme {
  id: string
  title: string
  description: string
  /** Opcional: `/search/v1/list` ainda não envia; ausente = considerar listado. */
  active?: boolean
}

export interface SearchListPublication {
  id: string
  title: string
  details: string
  category: string
  year: number | null
  doi: string | null
}

export interface SearchListAvailability {
  id: string
  academic_term_id: string
  status: string
  available: boolean
  theme_ids: string[]
}

export interface SearchListProfessor {
  id: string
  name: string
  organizations: SearchListOrganization[]
  knowledge_areas: SearchListKnowledgeArea[]
  themes: SearchListTheme[]
  publications: SearchListPublication[]
  available: boolean | null
  availability: SearchListAvailability | null
  lattes_url?: string | null
}

export interface SearchListResponse {
  metadata: PageMetadata
  data: SearchListProfessor[]
}

export interface RegistryPublication {
  id: string
  professor_id: string
  category: string
  title: string
  details: string
  year: number | null
  doi: string | null
  created_at: string
  updated_at?: string
}

export interface RegistryTheme {
  id: string
  professor_id: string
  title: string
  description: string
  active: boolean
  created_at: string
  updated_at?: string
}

export interface RegistryPublicationFilters {
  categories: string[]
  years: number[]
}

export interface RegistryPublicationListResponse {
  meta: PageMetadata
  total_publications: number
  filters: RegistryPublicationFilters
  data: RegistryPublication[]
}

export interface AcademicTerm {
  id: string
  organization_id: string
  name: string
  starts_on: string
  ends_on: string
  created_at: string
  updated_at?: string
}

export interface RegistryAvailability {
  id: string
  academic_term: {
    id: string
    name: string
    starts_on: string
    ends_on: string
  }
  status: string
  theme_ids: string[]
  created_at: string
  updated_at?: string
}

export interface RegistryProfessor {
  id: string
  organizational_unit_id: string
  full_name: string
  email: string
  availability: RegistryAvailability[]
  created_at: string
  updated_at?: string
}

export type OrganizationKind =
  | 'university'
  | 'research_center'
  | 'institute'
  | 'college'
  | 'other'

export interface Organization {
  id: string
  kind: OrganizationKind | string
  name: string
  acronym: string
  description: string
  created_at: string
  updated_at: string
}

export interface OrganizationalUnit {
  id: string
  organization_id: string
  parent_id: string | null
  type_id: string
  /** Tipo da unidade (`type.{id,name}` do back-end) — usado no agrupamento. */
  type: {
    id: string
    name: string
  }
  name: string
  acronym: string
  description: string
  created_at: string
  updated_at: string
}

/** Área de conhecimento do `GET /registry/v1/knowledge-area`. */
export interface KnowledgeArea {
  id: string
  normalized: string
  name: string
  parent_id: string | null
  level: number
  path: string
  created_at: string
  /** Omitido quando `null` no back-end. */
  updated_at?: string | null
}

export interface KnowledgeAreaListMeta {
  page: number
  page_size: number
  total: number
}

export interface KnowledgeAreaList {
  meta: KnowledgeAreaListMeta
  /** Sempre array, `[]` quando vazio. */
  data: KnowledgeArea[]
}

export type SearchListSortField = 'name' | 'theme_count' | 'availability'
export type SearchListSortOrder = 'asc' | 'desc'

/** Filtros aplicados ao `GET /search/v1/graph` (e `/list`). */
export interface SearchGraphFilters {
  knowledgeAreaIds: string[]
  organizationIds: string[]
  organizationalUnitIds: string[]
  /** `null` = sem filtro (todos). */
  available: boolean | null
  /** Título da publicação (texto livre). Vazio = sem filtro. Enviado como `publication.title`. */
  publicationTitle: string
  /** Ano mínimo da publicação (inclusive). Vazio = sem limite. Enviado como `publication.year.min`. */
  publicationYearMin: string
  /** Ano máximo da publicação (inclusive). Vazio = sem limite. Enviado como `publication.year.max`. */
  publicationYearMax: string
  /** Nome do docente (texto livre). Vazio = sem filtro. Enviado como `professor.name`. */
  professorName: string
  /** UUID do docente (filtro exato por vínculo). Vazio/ausente = sem filtro. Enviado como `professor.id`. */
  professorId?: string
  /** Título do tema (texto livre). Vazio = sem filtro. Enviado como `theme.name`. */
  themeTitle: string
  /** Mínimo de temas ofertados (inteiro >= 0). Opcional. Enviado como `theme.count.min`. */
  themeCountMin?: string
  /** Máximo de temas ofertados (inteiro >= 0). Opcional. Enviado como `theme.count.max`. */
  themeCountMax?: string
}
