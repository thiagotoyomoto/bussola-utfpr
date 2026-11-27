import { Suspense, lazy, useCallback, useMemo, useRef, useState } from 'react'
import { Download, Maximize, ZoomIn, ZoomOut } from 'lucide-react'
import type { GraphCanvasRef } from 'reagraph'
import type { GraphEdge, GraphNode, GraphNodeType } from '../lib/types'
import {
  API_NODE_COLORS,
  API_NODE_LABELS_PT,
  toApiReagraphEdges,
  toApiReagraphNodes,
} from '../lib/apiGraph'

const ALL_NODE_TYPES = Object.keys(API_NODE_COLORS) as Array<GraphNodeType>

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

  const visibleNodes = useMemo(
    () => safeNodes.filter((node) => !disabledTypes.has(node.type)),
    [safeNodes, disabledTypes],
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
                onGraphReady={handleGraphReady}
              />
            </Suspense>
          </div>
        )}
      </div>
    </div>
  )
}
