import { useState } from 'react'
import './PainelDocente.css'
import type { NavigateToPage } from '../../types'
import type { SearchGraphFilters } from '../../lib/types'
import { useSearchList } from '../../hooks/useSearchList'

const EMPTY_FILTERS: SearchGraphFilters = {
  knowledgeAreaIds: [],
  organizationIds: [],
  organizationalUnitIds: [],
  available: null,
  publicationTitle: '',
  publicationYearMin: '',
  publicationYearMax: '',
  professorName: '',
  themeTitle: '',
}

function PainelDocente({ onNavigate }: { onNavigate: NavigateToPage }) {
  const [selectedTeacherId, setSelectedTeacherId] = useState('')
  const [reloadToken, setReloadToken] = useState(0)
  const {
    professors,
    loading,
    error,
  } = useSearchList({
    filters: EMPTY_FILTERS,
    page: 1,
    pageSize: 100,
    reloadToken,
  })

  const selectedTeacher =
    professors.find((professor) => professor.id === selectedTeacherId) ?? professors[0]
  const topics = selectedTeacher?.themes?.filter((topic) => topic.active !== false) ?? []

  return (
    <main className="docentes-dashboard" id="main-content" tabIndex={-1}>
      <header className="docentes-heading">
        <div>
          <h1 id="dashboard-title">Painel docente</h1>
          <p>Consulte disponibilidade e temas de orientação cadastrados.</p>
        </div>
      </header>

      <p className="docente-readonly-notice" role="note">
        O acesso ainda não está associado a um cadastro docente. Os dados abaixo são somente para consulta; alterações ficam indisponíveis para evitar editar o perfil de outra pessoa.
      </p>

      {loading && (
        <p className="dashboard-load-state" role="status" aria-live="polite" aria-busy="true">
          Carregando dados dos docentes...
        </p>
      )}
      {error && !loading && (
        <div className="dashboard-load-error" role="alert">
          <p>{error.message}</p>
          <button type="button" onClick={() => setReloadToken((token) => token + 1)}>
            Tentar novamente
          </button>
        </div>
      )}
      {!loading && !error && professors.length === 0 && (
        <p className="dashboard-load-state" role="status">
          Nenhum docente foi encontrado.
        </p>
      )}

      {!loading && !error && professors.length > 0 && selectedTeacher && (
        <>
          <div className="docente-profile-picker">
            <label htmlFor="docente-profile">Docente para visualização</label>
            <select
              id="docente-profile"
              value={selectedTeacher.id}
              onChange={(event) => setSelectedTeacherId(event.target.value)}
            >
              {professors.map((professor) => (
                <option key={professor.id} value={professor.id}>{professor.name}</option>
              ))}
            </select>
          </div>

          <div className="docentes-layout">
            <div className="docentes-main-column">
              <section className="dashboard-card availability-card" aria-labelledby="availability-title">
                <div className="dashboard-card__heading">
                  <div>
                    <h2 id="availability-title">Disponibilidade para orientação de TCC</h2>
                    <p>{selectedTeacher.name}</p>
                  </div>
                </div>
                <p className="dashboard-readonly-value">
                  {selectedTeacher.available === true
                    ? 'Disponível'
                    : selectedTeacher.available === false
                      ? 'Indisponível'
                      : 'Não informada'}
                </p>
                <button
                  className="dashboard-button dashboard-button--primary"
                  type="button"
                  disabled
                  aria-describedby="availability-readonly-help"
                >
                  Alterar disponibilidade
                </button>
                <p className="dashboard-readonly-help" id="availability-readonly-help">
                  Indisponível até que o acesso seja associado ao cadastro correto.
                </p>
              </section>

              <section className="dashboard-card topics-card" aria-labelledby="topics-title">
                <div className="dashboard-card__heading">
                  <div>
                    <h2 id="topics-title">Temas de TCC</h2>
                    <p>{topics.length} temas ativos cadastrados.</p>
                  </div>
                  <button
                    className="dashboard-button dashboard-button--primary"
                    type="button"
                    disabled
                  >
                    Adicionar tema
                  </button>
                </div>
                {topics.length > 0 ? (
                  <ul className="topic-list" aria-label={`Temas ativos de ${selectedTeacher.name}`}>
                    {topics.map((topic) => (
                      <li className="topic-item" key={topic.id}>
                        <div className="topic-item__details">
                          <h3>{topic.title}</h3>
                          <p>{topic.description || 'Descrição não informada.'}</p>
                        </div>
                      </li>
                    ))}
                  </ul>
                ) : (
                  <p className="dashboard-empty-state">Nenhum tema ativo informado para este docente.</p>
                )}
              </section>
            </div>

            <aside className="dashboard-card metrics-card" aria-labelledby="metrics-title">
              <div className="dashboard-card__heading metrics-card__heading">
                <div>
                  <h2 id="metrics-title">Resumo do cadastro</h2>
                  <p>Indicadores carregados da API.</p>
                </div>
              </div>
              <dl className="dashboard-summary">
                <div><dt>Áreas de conhecimento</dt><dd>{selectedTeacher.knowledge_areas?.length ?? 0}</dd></div>
                <div><dt>Temas ativos</dt><dd>{topics.length}</dd></div>
                <div><dt>Publicações</dt><dd>{selectedTeacher.publications?.length ?? 0}</dd></div>
              </dl>
              <button
                className="dashboard-button dashboard-button--secondary"
                type="button"
                onClick={() => onNavigate('perfil-docente', { teacherId: selectedTeacher.id })}
              >
                Ver perfil docente
              </button>
            </aside>
          </div>
        </>
      )}
    </main>
  )
}

export default PainelDocente
