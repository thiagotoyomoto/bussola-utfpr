import { useLocation, useParams } from 'react-router-dom'
import type { NavigateToPage, NavigationState } from '../../types'
import CadastrarTema from '../CadastrarTema/CadastrarTema'

function VisualizarTema({ onNavigate }: { onNavigate: NavigateToPage }) {
  const { themeId = '' } = useParams<{ themeId: string }>()
  const location = useLocation()
  const routeState: NavigationState | null =
    typeof location.state === 'object' && location.state !== null
      ? (location.state as NavigationState)
      : null
  return (
    <CadastrarTema
      onNavigate={onNavigate}
      mode="view"
      themeId={themeId}
      professorId={routeState?.teacherId}
    />
  )
}

export default VisualizarTema
