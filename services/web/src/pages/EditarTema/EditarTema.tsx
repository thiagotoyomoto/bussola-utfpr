import { useParams } from 'react-router-dom'
import type { NavigateToPage } from '../../types'
import CadastrarTema from '../CadastrarTema/CadastrarTema'

function EditarTema({ onNavigate }: { onNavigate: NavigateToPage }) {
  const { topicId = '' } = useParams<{ topicId: string }>()
  return <CadastrarTema onNavigate={onNavigate} mode="edit" themeId={topicId} />
}

export default EditarTema
