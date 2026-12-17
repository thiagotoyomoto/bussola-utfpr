import { Suspense, lazy, useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Download, Maximize, ZoomIn, ZoomOut } from 'lucide-react'
import type { GraphCanvasProps, GraphCanvasRef, InternalGraphNode } from 'reagraph'
import type { GraphEdge, GraphNode, GraphNodeType } from '../lib/types'
import {
  API_NODE_COLORS,
  API_NODE_LABELS_PT,
  THEME_EDGE_LABEL,
  PUBLICATION_EDGE_LABEL,
  professorIdsWithPublications,
  professorIdsWithThemes,
  professorsByPublication,
  professorsByTheme,
  toApiReagraphEdges,
  toApiReagraphNodes,
} from '../lib/apiGraph'

/**
 * Tipos com botão de filtro em "Nós". Todos os tipos conhecidos têm botão,
 * incluindo `tcc_theme`, `publication` e `availability`. Temas e publicações
 * continuam ocultos até serem expandidos por docente via menu de seleção
 * (clique no docente); o botão apenas permite ocultar/mostrar o tipo no grafo.
 */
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

  /** Docente clicado/selecionado no grafo. Nulo = nenhum selecionado. */
  const [selectedProfessorId, setSelectedProfessorId] = useState<string | null>(null)
  /** Temas expandidos por docente (`subject`). Começa vazio: temas ocultos. */
  const [expandedThemes, setExpandedThemes] = useState<Set<string>>(() => new Set())
  /** Publicações expandidas por docente (`hasPublication`). Começa vazio: ocultas. */
  const [expandedPublications, setExpandedPublications] = useState<Set<string>>(() => new Set())
  /** Rótulos das arestas só a partir de um nível de zoom (evita poluição). */
  const [showEdgeLabels, setShowEdgeLabels] = useState(false)
  const initialViewScaleRef = useRef<number | null>(null)

  // Nova busca => limpa seleção e recolhe tudo de novo (ajuste em fase de
  // render, mesmo padrão de `useSearchGraph`: evita `setState` síncrono dentro de efeito).
  const [prevGraphInput, setPrevGraphInput] = useState({ nodes, edges })
  if (prevGraphInput.nodes !== nodes || prevGraphInput.edges !== edges) {
    setPrevGraphInput({ nodes, edges })
    setSelectedProfessorId(null)
    setExpandedThemes(new Set())
    setExpandedPublications(new Set())
    setShowEdgeLabels(false)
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
  const themeProfessors = useMemo(() => professorsByTheme(safeEdges), [safeEdges])
  const withPublications = useMemo(() => professorIdsWithPublications(safeEdges), [safeEdges])
  const withThemes = useMemo(() => professorIdsWithThemes(safeEdges), [safeEdges])

  const toggleProfessorThemes = useCallback((professorId: string) => {
    setExpandedThemes((previous) => {
      const next = new Set(previous)
      if (next.has(professorId)) {
        next.delete(professorId)
      } else {
        next.add(professorId)
      }
      return next
    })
  }, [])

  const toggleProfessorPublications = useCallback((professorId: string) => {
    setExpandedPublications((previous) => {
      const next = new Set(previous)
      if (next.has(professorId)) {
        next.delete(professorId)
      } else {
        next.add(professorId)
      }
      return next
    })
  }, [])

  const handleNodeClick = useCallback((node: InternalGraphNode) => {
    const kind = node?.data?.kind
    const id = node?.data?.nodeId ?? node?.id
    if (kind !== 'professor' || typeof id !== 'string') return
    setSelectedProfessorId((previous) => (previous === id ? null : id))
  }, [])

  const handleCanvasClick = useCallback(() => {
    setSelectedProfessorId(null)
  }, [])

  const handleCloseMenu = useCallback(() => {
    setSelectedProfessorId(null)
  }, [])

  const baseVisibleNodes = useMemo(
    () => safeNodes.filter((node) => !disabledTypes.has(node.type)),
    [safeNodes, disabledTypes],
  )
  const baseVisibleIds = useMemo(() => new Set(baseVisibleNodes.map((node) => node.id)), [baseVisibleNodes])
  // Temas e publicações só aparecem quando ao menos um docente ligado a eles
  // está expandido para aquele tipo (e visível).
  const visibleNodes = useMemo(
    () =>
      baseVisibleNodes.filter((node) => {
        if (node.type === 'publication') {
          const linked = publicationProfessors.get(node.id) ?? []
          return linked.some(
            (professorId) => expandedPublications.has(professorId) && baseVisibleIds.has(professorId),
          )
        }
        if (node.type === 'tcc_theme') {
          const linked = themeProfessors.get(node.id) ?? []
          return linked.some(
            (professorId) => expandedThemes.has(professorId) && baseVisibleIds.has(professorId),
          )
        }
        return true
      }),
    [baseVisibleNodes, baseVisibleIds, publicationProfessors, themeProfessors, expandedPublications, expandedThemes],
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
  // Sem `key` no canvas: remontar a cada expansão recolapsava a câmera e
  // resetava o zoom. O layout atualiza in place via `useGraph`; a câmera é
  // preservada em seleção/expansão. Só recentraliza em nova busca.
  const prevSafeRef = useRef({ nodes: safeNodes, edges: safeEdges })
  useEffect(() => {
    if (prevSafeRef.current.nodes !== safeNodes || prevSafeRef.current.edges !== safeEdges) {
      prevSafeRef.current = { nodes: safeNodes, edges: safeEdges }
      initialViewScaleRef.current = null
      const refit = async () => {
        await graphRef.current?.fitNodesInView(undefined, { animated: false })
        const controls = graphRef.current?.getControls() as unknown as {
          distance: number
          camera: { zoom?: number }
        } | null
        const zoom = controls?.camera?.zoom || 1
        const viewScale = (controls?.distance ?? 0) / zoom
        if (viewScale > 0) {
          initialViewScaleRef.current = viewScale
          setShowEdgeLabels(false)
        }
      }
      void refit()
    }
  }, [safeNodes, safeEdges])
  const selections = useMemo(
    () => (selectedProfessorId ? [selectedProfessorId] : []),
    [selectedProfessorId],
  )

  // Nós expandidos (temas/publicações) + suas arestas ficam em `actives` para
  // não herdarem o `inactiveOpacity` (cinza) quando há seleção. Sem isso eles
  // aparecem apagados, como se já estivessem no grafo antes da seleção.
  // Disponibilidade fica de fora de propósito: o Reagraph pinta todo nó em
  // `actives` com `theme.node.activeFill`, o que apagaria o verde/vermelho
  // do status. Como esses nós são sempre visíveis, seguem o padrão dos
  // demais (cor própria, com dimming em seleção).
  const actives = useMemo(() => {
    const ids: string[] = []
    for (const node of visibleNodes) {
      if (node.type === 'tcc_theme' || node.type === 'publication') ids.push(node.id)
    }
    for (const edge of visibleEdges) {
      if (edge.label === THEME_EDGE_LABEL || edge.label === PUBLICATION_EDGE_LABEL) {
        ids.push(edge.id || `${edge.source}-${edge.target}`)
      }
    }
    return ids
  }, [visibleNodes, visibleEdges])

  const selectedProfessor = useMemo(
    () => safeNodes.find((node) => node.id === selectedProfessorId) ?? null,
    [safeNodes, selectedProfessorId],
  )
  const selectedCounts = useMemo(() => {
    if (!selectedProfessorId) return { themes: 0, publications: 0 }
    let themes = 0
    let publications = 0
    for (const edge of safeEdges) {
      if (edge.source !== selectedProfessorId) continue
      if (edge.label === THEME_EDGE_LABEL) themes += 1
      else if (edge.label === PUBLICATION_EDGE_LABEL) publications += 1
    }
    return { themes, publications }
  }, [safeEdges, selectedProfessorId])

  const isThemeExpanded = selectedProfessorId ? expandedThemes.has(selectedProfessorId) : false
  const isPublicationExpanded = selectedProfessorId ? expandedPublications.has(selectedProfessorId) : false

  // Identidade estável: `layoutOverrides` inline recriaria o objeto a cada
  // render e o `useGraph` do Reagraph refaria o layout, desfazendo o arraste.
  const layoutOverrides = useMemo(
    () =>
      ({
        iterations: 100,
        gravity: 1,
        scalingRatio: 100,
        adjustSizes: true,
        barnesHutOptimize: true,
        barnesHutTheta: 0.5,
      }) as unknown as NonNullable<GraphCanvasProps['layoutOverrides']>,
    [],
  )
  const glOptions = useMemo(() => ({ preserveDrawingBuffer: true }), [])

  const handleGraphReady = useCallback((graph: GraphCanvasRef | null) => {
    graphRef.current = graph
    if (graph) {
      const controls = graph.getControls() as unknown as {
        distance: number
        camera: { zoom?: number }
      } | null
      const zoom = controls?.camera?.zoom || 1
      const viewScale = (controls?.distance ?? 0) / zoom
      if (viewScale > 0) {
        initialViewScaleRef.current = viewScale
        setShowEdgeLabels(false)
      }
    } else {
      initialViewScaleRef.current = null
    }
  }, [])

  // Rótulos das arestas a partir de um nível de zoom: monitora a câmera e
  // alterna `labelType` entre `nodes` (sem rótulos de aresta) e `all`.
  // Histerese (0.85/0.95 do enquadramento inicial) evita pisca-pisca no limite.
  useEffect(() => {
    const id = window.setInterval(() => {
      const controls = graphRef.current?.getControls() as unknown as {
        distance: number
        camera: { zoom?: number }
      } | null
      const zoom = controls?.camera?.zoom || 1
      const distance = controls?.distance ?? 0
      if (!distance || distance <= 0) return
      const viewScale = distance / zoom
      if (initialViewScaleRef.current == null) {
        initialViewScaleRef.current = viewScale
        return
      }
      const baseline = initialViewScaleRef.current
      if (!showEdgeLabels && viewScale < baseline * 0.85) {
        setShowEdgeLabels(true)
      } else if (showEdgeLabels && viewScale > baseline * 0.95) {
        setShowEdgeLabels(false)
      }
    }, 250)
    return () => window.clearInterval(id)
  }, [showEdgeLabels])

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

        {(withThemes.size > 0 || withPublications.size > 0) && (
          <p className="api-search-hint">
            Clique em um docente para selecioná-lo e escolher o que expandir: temas e/ou publicações.
            Aproxime o zoom para ver os rótulos das arestas.
          </p>
        )}

        {selectedProfessor && selectedProfessorId && (
          <section className="professor-expand-menu" aria-label={`Opções de expansão para ${selectedProfessor.label}`}>
            <div className="professor-expand-menu__header">
              <strong>{selectedProfessor.label}</strong>
              <span className="professor-expand-menu__badge">Selecionado</span>
            </div>
            <p className="professor-expand-menu__hint">Escolha o que expandir:</p>
            <div className="professor-expand-menu__actions" role="group" aria-label="Expandir temas ou publicações">
              <button
                type="button"
                className={`api-graph-node-filter${isThemeExpanded ? '' : ' api-graph-node-filter--off'}`}
                aria-pressed={isThemeExpanded}
                disabled={!withThemes.has(selectedProfessorId) && !isThemeExpanded}
                title={
                  withThemes.has(selectedProfessorId)
                    ? `${isThemeExpanded ? 'Recolher' : 'Expandir'} temas (${selectedCounts.themes})`
                    : 'Este docente não possui temas no resultado'
                }
                onClick={() => toggleProfessorThemes(selectedProfessorId)}
              >
                <span
                  className="api-graph-legend__swatch"
                  style={{ backgroundColor: API_NODE_COLORS.tcc_theme }}
                  aria-hidden="true"
                />
                Temas ({selectedCounts.themes})
              </button>
              <button
                type="button"
                className={`api-graph-node-filter${isPublicationExpanded ? '' : ' api-graph-node-filter--off'}`}
                aria-pressed={isPublicationExpanded}
                disabled={!withPublications.has(selectedProfessorId) && !isPublicationExpanded}
                title={
                  withPublications.has(selectedProfessorId)
                    ? `${isPublicationExpanded ? 'Recolher' : 'Expandir'} publicações (${selectedCounts.publications})`
                    : 'Este docente não possui publicações no resultado'
                }
                onClick={() => toggleProfessorPublications(selectedProfessorId)}
              >
                <span
                  className="api-graph-legend__swatch"
                  style={{ backgroundColor: API_NODE_COLORS.publication }}
                  aria-hidden="true"
                />
                Publicações ({selectedCounts.publications})
              </button>
              <button type="button" className="professor-expand-menu__close" onClick={handleCloseMenu}>
                Fechar
              </button>
            </div>
          </section>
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
              Layout ForceAtlas 2: os nós se organizam conforme as conexões entre
              organização, unidades organizacionais, docentes, áreas de conhecimento e temas de TCC.
              Temas e publicações começam ocultos; clique em um docente para selecioná-lo e
              escolher o que expandir. Rótulos das arestas aparecem ao aproximar o zoom.
            </p>
            <Suspense
              fallback={
                <p className="graph-loading" role="status">
                  Carregando visualização interativa...
                </p>
              }
            >
              <ReagraphCanvas
                nodes={reagraphNodes}
                edges={reagraphEdges}
                layoutType="forceatlas2"
                layoutOverrides={layoutOverrides}
                labelType={showEdgeLabels ? 'all' : 'nodes'}
                edgeLabelPosition="inline"
                minDistance={200}
                animated={false}
                draggable
                edgeInterpolation="linear"
                edgeArrowPosition="end"
                initialTargetX={0}
                glOptions={glOptions}
                selections={selections}
                actives={actives}
                onNodeClick={handleNodeClick}
                onCanvasClick={handleCanvasClick}
                onGraphReady={handleGraphReady}
              />
            </Suspense>
          </div>
        )}
      </div>
    </div>
  )
}
