import type { GraphEdge, GraphNode, GraphNodeType } from './types'

/**
 * Reagraph já é compatível com React 19 neste repositório
 * (`reagraph@4.32` com `peerDependencies.react >= 16`, em uso na página
 * `/grafo`), então não há necessidade de fallback para
 * `react-force-graph-2d`. Não criamos layout proprietário: usamos
 * `concentric2d` do Reagraph (Concentric 2D).
 */

export const API_NODE_COLORS: Record<GraphNodeType, string> = {
  organization: '#321e4b',
  organizational_unit: '#755493',
  professor: '#b7791f',
  knowledge_area: '#d8c3f4',
  tcc_theme: '#2e7d6f',
  publication: '#1d4ed8',
  availability: '#16a34a',
}

export const API_NODE_LABELS_PT: Record<GraphNodeType, string> = {
  organization: 'Organização',
  organizational_unit: 'Unidade organizacional',
  professor: 'Docente',
  knowledge_area: 'Área de conhecimento',
  tcc_theme: 'Tema de TCC',
  publication: 'Publicação',
  availability: 'Disponibilidade',
}

export interface EdgeLabelInfo {
  /** Nome curto em PT-BR exibido na legenda. */
  name: string
  /** Texto direto que explica o objetivo da relação no grafo. */
  purpose: string
}

/**
 * Dicionário dos rótulos de aresta da API (`GET /search/v1/graph`),
 * traduzidos para o português do Brasil. Cobre os rótulos emitidos
 * pelo back-end (ver `handler.go`/`result.go` em `services/api`):
 * `facultyMemberIn`, `organizationalUnitOf`, `hasKnowledgeArea`,
 * `broader`, `subject`, `hasPublication` e `hasAvailability`.
 */
export const EDGE_LABELS_PT: Record<string, EdgeLabelInfo> = {
  facultyMemberIn: {
    name: 'Lotação',
    purpose: 'Mostra a unidade organizacional onde o docente está lotado.',
  },
  organizationalUnitOf: {
    name: 'Subordinação',
    purpose: 'Mostra a organização (ou unidade superior) à qual a unidade pertence.',
  },
  hasKnowledgeArea: {
    name: 'Área de atuação',
    purpose: 'Mostra as áreas de conhecimento em que o docente atua.',
  },
  broader: {
    name: 'Área mais ampla',
    purpose: 'Liga uma área específica à área mais ampla que a contém na hierarquia.',
  },
  subject: {
    name: 'Tema orientado',
    purpose: 'Mostra os temas de TCC que o docente orienta.',
  },
  hasPublication: {
    name: 'Publicação',
    purpose: 'Mostra as publicações do docente.',
  },
  hasAvailability: {
    name: 'Disponibilidade',
    purpose: 'Mostra a disponibilidade do docente para orientação de TCC no período letivo exibido.',
  },
}

/** Devolve o verbete em PT-BR, com fallback para rótulos desconhecidos. */
export function edgeLabelInfo(label: string): EdgeLabelInfo {
  return (
    EDGE_LABELS_PT[label] ?? {
      name: label,
      purpose: 'Relação retornada pela API sem tradução cadastrada.',
    }
  )
}

export interface ApiReagraphNode {
  id: string
  label: string
  fill: string
  size: number
  labelVisible: boolean
  data: { kind: GraphNodeType | string; fullLabel: string; nodeId: string; level: number }
}

export interface ApiReagraphEdge {
  id: string
  source: string
  target: string
  label: string
}

/** Rótulo bruto do status de disponibilidade vindo da API (`available`/`unavailable`). */
export const AVAILABILITY_AVAILABLE_LABEL = 'available'
export const AVAILABILITY_UNAVAILABLE_LABEL = 'unavailable'

/** Cor do nó de disponibilidade quando o docente está disponível. */
export const AVAILABILITY_FILL_AVAILABLE = '#16a34a'
/** Cor do nó de disponibilidade quando o docente está indisponível. */
export const AVAILABILITY_FILL_UNAVAILABLE = '#dc2626'

/** Traduz o rótulo bruto do nó de disponibilidade para PT-BR. */
export function availabilityNodeLabelPt(rawLabel: string): string {
  if (rawLabel === AVAILABILITY_AVAILABLE_LABEL) return 'Disponível'
  if (rawLabel === AVAILABILITY_UNAVAILABLE_LABEL) return 'Indisponível'
  return rawLabel || 'Disponibilidade'
}

export function toApiReagraphNodes(nodes: GraphNode[]): ApiReagraphNode[] {
  return (nodes ?? []).map((node) => {
    const isAvailability = node.type === 'availability'
    const rawLabel = node.label || node.id
    const label = isAvailability ? availabilityNodeLabelPt(rawLabel) : rawLabel
    let fill = (API_NODE_COLORS[node.type] ?? '#6b7280') as string
    if (isAvailability) {
      if (rawLabel === AVAILABILITY_AVAILABLE_LABEL) fill = AVAILABILITY_FILL_AVAILABLE
      else if (rawLabel === AVAILABILITY_UNAVAILABLE_LABEL) fill = AVAILABILITY_FILL_UNAVAILABLE
    }
    return {
      id: node.id,
      label,
      fill,
      size: node.type === 'professor' ? 18 : node.type === 'organization' ? 22 : 14,
      labelVisible: true,
      data: {
        kind: node.type,
        fullLabel: label,
        nodeId: node.id,
        level: levelForKind(node.type),
      },
    }
  })
}

/**
 * Anel do `concentric2d` por tipo de nó (lido via `data.level`):
 * organização no centro (0), unidades no 1º raio, docentes no 2º,
 * áreas de conhecimento no 3º e temas de TCC, publicações,
 * disponibilidades (ou tipos futuros) no 4º.
 */
export function levelForKind(kind: string): number {
  switch (kind) {
    case 'organization':
      return 0
    case 'organizational_unit':
      return 1
    case 'professor':
      return 2
    case 'knowledge_area':
      return 3
    case 'tcc_theme':
      return 4
    case 'publication':
      return 4
    case 'availability':
      return 4
    default:
      return 4
  }
}

export function toApiReagraphEdges(nodes: GraphNode[], edges: GraphEdge[]): ApiReagraphEdge[] {
  const known = new Set((nodes ?? []).map((node) => node.id))
  const seen = new Set<string>()
  const out: ApiReagraphEdge[] = []
  for (const edge of edges ?? []) {
    if (!edge || typeof edge.source !== 'string' || typeof edge.target !== 'string') continue
    if (!known.has(edge.source) || !known.has(edge.target)) continue
    const id = edge.id || `${edge.source}-${edge.target}`
    if (seen.has(id)) continue
    seen.add(id)
    out.push({ id, source: edge.source, target: edge.target, label: edgeLabelInfo(edge.label || '').name })
  }
  return out
}

/** Rótulo da aresta que liga um docente às suas publicações (`professor -> publication`). */
export const PUBLICATION_EDGE_LABEL = 'hasPublication'

/** Rótulo da aresta que liga um docente aos temas que orienta (`professor -> tcc_theme`). */
export const THEME_EDGE_LABEL = 'subject'

/** Rótulo da aresta que liga um docente à sua disponibilidade (`professor -> availability`). */
export const AVAILABILITY_EDGE_LABEL = 'hasAvailability'

/**
 * Mapeia cada publicação aos docentes ligados a ela via `hasPublication`.
 * Direção no back-end: `source` = docente, `target` = publicação.
 */
export function professorsByPublication(edges: GraphEdge[]): Map<string, string[]> {
  const map = new Map<string, string[]>()
  for (const edge of edges ?? []) {
    if (!edge || edge.label !== PUBLICATION_EDGE_LABEL) continue
    if (typeof edge.source !== 'string' || typeof edge.target !== 'string') continue
    const list = map.get(edge.target)
    if (list) {
      if (!list.includes(edge.source)) list.push(edge.source)
    } else {
      map.set(edge.target, [edge.source])
    }
  }
  return map
}

/** Docentes que possuem ao menos uma publicação (origem de aresta `hasPublication`). */
export function professorIdsWithPublications(edges: GraphEdge[]): Set<string> {
  const out = new Set<string>()
  for (const edge of edges ?? []) {
    if (!edge || edge.label !== PUBLICATION_EDGE_LABEL) continue
    if (typeof edge.source !== 'string') continue
    out.add(edge.source)
  }
  return out
}

/**
 * Mapeia cada tema aos docentes ligados a ele via `subject`.
 * Direção no back-end: `source` = docente, `target` = tema.
 */
export function professorsByTheme(edges: GraphEdge[]): Map<string, string[]> {
  const map = new Map<string, string[]>()
  for (const edge of edges ?? []) {
    if (!edge || edge.label !== THEME_EDGE_LABEL) continue
    if (typeof edge.source !== 'string' || typeof edge.target !== 'string') continue
    const list = map.get(edge.target)
    if (list) {
      if (!list.includes(edge.source)) list.push(edge.source)
    } else {
      map.set(edge.target, [edge.source])
    }
  }
  return map
}

/** Docentes que possuem ao menos um tema (origem de aresta `subject`). */
export function professorIdsWithThemes(edges: GraphEdge[]): Set<string> {
  const out = new Set<string>()
  for (const edge of edges ?? []) {
    if (!edge || edge.label !== THEME_EDGE_LABEL) continue
    if (typeof edge.source !== 'string') continue
    out.add(edge.source)
  }
  return out
}

export interface ProfessorCardData {
  units: string[]
  organizations: string[]
  themes: Array<{ id: string; label: string }>
  knowledgeAreas: Array<{ id: string; label: string }>
  availability: 'available' | 'unavailable' | null
}

/**
 * Deriva os dados do card do docente a partir dos nós/arestas do grafo:
 * lotação (`facultyMemberIn` -> unidade -> `organizationalUnitOf` -> organização),
 * temas (`subject`), áreas (`hasKnowledgeArea`) e disponibilidade
 * (`hasAvailability`, rótulo `available`/`unavailable`).
 */
export function buildProfessorDetails(nodes: GraphNode[], edges: GraphEdge[]): Map<string, ProfessorCardData> {
  const labelById = new Map<string, string>()
  for (const node of nodes ?? []) labelById.set(node.id, node.label || node.id)

  const unitIdsByProfessor = new Map<string, string[]>()
  const orgIdByUnitId = new Map<string, string>()
  const themeIdsByProfessor = new Map<string, string[]>()
  const areaIdsByProfessor = new Map<string, string[]>()
  const availabilityIdByProfessor = new Map<string, string>()

  const pushUnique = (map: Map<string, string[]>, key: string, value: string) => {
    const list = map.get(key)
    if (list) {
      if (!list.includes(value)) list.push(value)
    } else {
      map.set(key, [value])
    }
  }

  for (const edge of edges ?? []) {
    if (!edge || typeof edge.source !== 'string' || typeof edge.target !== 'string') continue
    switch (edge.label) {
      case 'facultyMemberIn':
        pushUnique(unitIdsByProfessor, edge.source, edge.target)
        break
      case 'organizationalUnitOf':
        if (!orgIdByUnitId.has(edge.source)) orgIdByUnitId.set(edge.source, edge.target)
        break
      case 'subject':
        pushUnique(themeIdsByProfessor, edge.source, edge.target)
        break
      case 'hasKnowledgeArea':
        pushUnique(areaIdsByProfessor, edge.source, edge.target)
        break
      case 'hasAvailability':
        if (!availabilityIdByProfessor.has(edge.source)) availabilityIdByProfessor.set(edge.source, edge.target)
        break
      default:
        break
    }
  }

  const details = new Map<string, ProfessorCardData>()
  const collect = (professorId: string): ProfessorCardData => {
    let data = details.get(professorId)
    if (!data) {
      data = { units: [], organizations: [], themes: [], knowledgeAreas: [], availability: null }
      details.set(professorId, data)
    }
    return data
  }
  const labelOf = (id: string) => labelById.get(id) ?? id

  for (const [professorId, unitIds] of unitIdsByProfessor) {
    const data = collect(professorId)
    for (const unitId of unitIds) {
      const unitLabel = labelOf(unitId)
      if (!data.units.includes(unitLabel)) data.units.push(unitLabel)
      const orgId = orgIdByUnitId.get(unitId)
      if (orgId) {
        const orgLabel = labelOf(orgId)
        if (!data.organizations.includes(orgLabel)) data.organizations.push(orgLabel)
      }
    }
  }
  for (const [professorId, themeIds] of themeIdsByProfessor) {
    const data = collect(professorId)
    for (const themeId of themeIds) {
      if (!data.themes.some((theme) => theme.id === themeId)) {
        data.themes.push({ id: themeId, label: labelOf(themeId) })
      }
    }
  }
  for (const [professorId, areaIds] of areaIdsByProfessor) {
    const data = collect(professorId)
    for (const areaId of areaIds) {
      if (!data.knowledgeAreas.some((area) => area.id === areaId)) {
        data.knowledgeAreas.push({ id: areaId, label: labelOf(areaId) })
      }
    }
  }
  for (const [professorId, availabilityId] of availabilityIdByProfessor) {
    const status = labelById.get(availabilityId)
    if (status === 'available' || status === 'unavailable') {
      collect(professorId).availability = status
    }
  }
  return details
}
