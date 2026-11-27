import { Suspense, lazy, useCallback, useMemo, useRef, useState } from 'react'
import { Download, Maximize, ZoomIn, ZoomOut } from 'lucide-react'
import type { GraphCanvasRef, InternalGraphNode } from 'reagraph'
import type { GraphEdge, GraphNode, GraphNodeType } from '../lib/types'
import {
  API_NODE_COLORS,
  API_NODE_LABELS_PT,
  professorIdsWithPublications,
  professorsByPublication,
  toApiReagraphEdges,
  toApiReagraphNodes,
} from '../lib/apiGraph'

/**
 * Tipos com botão de filtro em "Nós". `publication` fica de fora de
 * propósito: publicações começam ocultas e são expandidas/recolhidas
 * clicando no docente.
 */
const ALL_NODE_TYPES = (Object.keys(API_NODE_COLORS) as Array<GraphNodeType>).filter(
  (type) => type !== 'publication',
)

const ReagraphCanvas = lazy(() => import('../pages/GrafoConhecimento/ReagraphCanvas'))

export default function ApiGraphView({
  nodes,
  edges,
}: {
  nodes: GraphNode[]
  edges: GraphEdge[]
}) {
  const graphRef = useRef<GraphCanvasRef>(null)

  const safeNodes = useMemo(() => (Array.isArray(nodes) ? nodes : []), [nodes])
  const safeEdges = useMemo(() => (Array.isArray(edges) ? edges : []), [edges])

  const [disabledTypes, setDisabledTypes] = useState<Set<GraphNodeType>>(() => new Set())

  /** Docentes com publicações expandidas (clique no nó). Começa vazio: sem publicações. */
  const [expandedProfessors, setExpandedProfessors] = useState<Set<string>>(() => new Set())

  // Nova busca => recolhe tudo de novo (ajuste em fase de render, mesmo
  // padrão de `useSearchGraph`: evita `setState` síncrono dentro de efeito).
  const [prevGraphInput, setPrevGraphInput] = useState({ nodes, edges })
  if (prevGraphInput.nodes !== nodes || prevGraphInput.edges !== edges) {
    setPrevGraphInput({ nodes, edges })
    setExpandedProfessors(new Set())
  }

  const toggleNodeType = useCallback((type: GraphNodeType) => {
    setDisabledTypes((previous) => {
      const next = new Set(previous)
      if (next.has(type)) {
        next.delete(type)
      } else {
        next.add(type)
      }
      return next
    })
  }, [])

  const publicationProfessors = useMemo(() => professorsByPublication(safeEdges), [safeEdges])
  const withPublications = useMemo(() => professorIdsWithPublications(safeEdges), [safeEdges])

  const toggleProfessorPublications = useCallback((professorId: string) => {
    setExpandedProfessors((previous) => {
      const next = new Set(previous)
      if (next.has(professorId)) {
        next.delete(professorId)
      } else {
        next.add(professorId)
      }
      return next
    })
  }, [])

  const handleNodeClick = useCallback(
    (node: InternalGraphNode) => {
      const kind = node?.data?.kind
      const id = node?.data?.nodeId ?? node?.id
      if (kind !== 'professor' || typeof id !== 'string') return
      if (!withPublications.has(id)) return
      toggleProfessorPublications(id)
    },
    [withPublications, toggleProfessorPublications],
  )

  const baseVisibleNodes = useMemo(
    () => safeNodes.filter((node) => !disabledTypes.has(node.type)),
    [safeNodes, disabledTypes],
  )
  const baseVisibleIds = useMemo(() => new Set(baseVisibleNodes.map((node) => node.id)), [baseVisibleNodes])
  // Publicações só aparecem quando ao menos um docente ligado a elas está expandido (e visível).
  const visibleNodes = useMemo(
    () =>
      baseVisibleNodes.filter((node) => {
        if (node.type !== 'publication') return true
        const linked = publicationProfessors.get(node.id) ?? []
        return linked.some((professorId) => expandedProfessors.has(professorId) && baseVisibleIds.has(professorId))
      }),
    [baseVisibleNodes, baseVisibleIds, publicationProfessors, expandedProfessors],
  )
  const visibleNodeIds = useMemo(() => new Set(visibleNodes.map((node) => node.id)), [visibleNodes])
  const visibleEdges = useMemo(
    () => safeEdges.filter((edge) => visibleNodeIds.has(edge.source) && visibleNodeIds.has(edge.target)),
    [safeEdges, visibleNodeIds],
  )

  const reagraphNodes = useMemo(() => toApiReagraphNodes(visibleNodes), [visibleNodes])
  const reagraphEdges = useMemo(
    () => toApiReagraphEdges(visibleNodes, visibleEdges),
    [visibleNodes, visibleEdges],
  )
  const graphKey = useMemo(
    () => [...reagraphNodes.map((n) => n.id), ...reagraphEdges.map((e) => e.id)].join('|'),
    [reagraphNodes, reagraphEdges],
  )

  // Identidade estável: `layoutOverrides` inline recriaria o objeto a cada
  // render e o `useGraph` do Reagraph refaria o layout, desfazendo o arraste.
  const layoutOverrides = useMemo(() => ({ radius: 80, concentricSpacing: 150 }), [])
  const glOptions = useMemo(() => ({ preserveDrawingBuffer: true }), [])

  const handleGraphReady = useCallback((graph: GraphCanvasRef | null) => {
    graphRef.current = graph
  }, [])

  const handleExport = useCallback(() => {
    const dataUrl = graphRef.current?.exportCanvas()
    if (!dataUrl) return
    const link = document.createElement('a')
    link.href = dataUrl
    link.download = `grafo-${Date.now()}.png`
    document.body.appendChild(link)
    link.click()
    link.remove()
  }, [])

  if (safeNodes.length === 0) return null

  return (
    <div className="api-graph-view">
      <div className="api-graph-view__main">
        <div className="api-graph-node-filters-block">
          <h2 id="api-graph-nodes-title" className="api-graph-legend__title">
            Nós
          </h2>
          <div
            className="api-graph-node-filters"
            role="group"
            aria-labelledby="api-graph-nodes-title"
          >
            {ALL_NODE_TYPES.map((type) => {
              const enabled = !disabledTypes.has(type)
              return (
                <button
                  key={type}
                  type="button"
                  className={`api-graph-node-filter${enabled ? '' : ' api-graph-node-filter--off'}`}
                  aria-pressed={enabled}
                  title={enabled ? `Ocultar ${API_NODE_LABELS_PT[type]} do grafo` : `Exibir ${API_NODE_LABELS_PT[type]} no grafo`}
                  onClick={() => toggleNodeType(type)}
                >
                  <span
                    className="api-graph-legend__swatch"
                    style={{ backgroundColor: API_NODE_COLORS[type] }}
                    aria-hidden="true"
                  />
                  {API_NODE_LABELS_PT[type]}
                </button>
              )
            })}
          </div>
        </div>

        {withPublications.size > 0 && (
          <p className="api-search-hint">
            Clique em um docente para expandir ou recolher suas publicações.
          </p>
        )}

        {visibleNodes.length === 0 ? (
          <p className="graph-empty-state" role="status">
            Nenhum tipo de nó habilitado. Ative ao menos um tipo acima para exibir o grafo.
          </p>
        ) : (
          <div
            className="graph-canvas"
            role="group"
            aria-label={`Grafo da API com ${visibleNodes.length} nós e ${visibleEdges.length} arestas`}
          >
            <div
              className="graph-zoom-controls graph-zoom-controls--overlay"
              role="toolbar"
              aria-label="Controles do grafo"
            >
              <button
                type="button"
                onClick={() => graphRef.current?.zoomIn()}
                title="Aumentar zoom"
                aria-label="Aumentar zoom"
              >
                <ZoomIn aria-hidden="true" />
              </button>
              <button
                type="button"
                onClick={() => graphRef.current?.zoomOut()}
                title="Diminuir zoom"
                aria-label="Diminuir zoom"
              >
                <ZoomOut aria-hidden="true" />
              </button>
              <button
                type="button"
                onClick={() => graphRef.current?.fitNodesInView(undefined, { animated: false })}
                title="Ajustar à tela"
                aria-label="Ajustar à tela"
              >
                <Maximize aria-hidden="true" />
              </button>
              <button
                type="button"
                onClick={handleExport}
                title="Exportar grafo como PNG"
                aria-label="Exportar grafo como PNG"
              >
                <Download aria-hidden="true" />
              </button>
            </div>
            <p className="visually-hidden" role="status">
              Layout concêntrico 2D: organização ao centro, seguida por unidades
              organizacionais, docentes, áreas de conhecimento e temas de TCC nos raios externos.
              Publicações começam ocultas; clique em um docente para expandir ou recolher as dele.
            </p>
            <Suspense
              fallback={
                <p className="graph-loading" role="status">
                  Carregando visualização interativa...
                </p>
              }
            >
              <ReagraphCanvas
                key={graphKey}
                nodes={reagraphNodes}
                edges={reagraphEdges}
                layoutType="concentric2d"
                layoutOverrides={layoutOverrides}
                labelType="all"
                edgeLabelPosition="inline"
                minDistance={200}
                animated={false}
                draggable
                edgeInterpolation="linear"
                edgeArrowPosition="end"
                initialTargetX={0}
                glOptions={glOptions}
                onNodeClick={handleNodeClick}
                onGraphReady={handleGraphReady}
              />
            </Suspense>
          </div>
        )}
      </div>
    </div>
  )
}
