import { useState } from 'react'
import { useLocation } from 'react-router-dom'
import './PerfilDocente.css'
import type { NavigateToPage, NavigationState, UserProfile } from '../../types'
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

function PerfilDocente({
  profile,
  onNavigate,
}: {
  profile: UserProfile
  onNavigate: NavigateToPage
}) {
  const isStudent = profile === 'student'
  const location = useLocation()
  const routeState: NavigationState | null =
    typeof location.state === 'object' && location.state !== null
      ? location.state as NavigationState
      : null
  const [selectedTeacherId, setSelectedTeacherId] = useState('')
  const [expandedTopics, setExpandedTopics] = useState<string[]>([])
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

  const activeTeacherId = routeState?.teacherId ?? selectedTeacherId
  const teacher = activeTeacherId
    ? professors.find((professor) => professor.id === activeTeacherId)
    : undefined
  const topics = teacher?.themes?.filter((topic) => topic.active) ?? []
  const knowledgeAreas = teacher?.knowledge_areas ?? []
  const publications = teacher?.publications ?? []

  const toggleTopicDescription = (id: string) => {
    setExpandedTopics((expanded) =>
      expanded.includes(id)
        ? expanded.filter((topicId) => topicId !== id)
        : [...expanded, id],
    )
  }

  return (
    <main className="student-profile" id="main-content" tabIndex={-1}>
      <section className="profile-shell" aria-labelledby="profile-page-title">
        <header className="profile-page-heading">
          <div className="profile-page-heading__identity">
            <img src="/bussola.png" alt="" aria-hidden="true" />
            <div>
              <h1 id="profile-page-title">Perfil docente</h1>
              <p>
                {isStudent
                  ? 'Conheça o docente, suas áreas de pesquisa e os temas de TCC.'
                  : 'Conheça as áreas de pesquisa, temas de TCC e publicações.'}
              </p>
            </div>
          </div>
        </header>

        {loading && (
          <div className="profile-loading" role="status" aria-live="polite" aria-busy="true">
            Carregando perfil docente...
          </div>
        )}
        {error && !loading && (
          <div className="profile-load-error" role="alert">
            <p>{error.message}</p>
            <button type="button" onClick={() => setReloadToken((token) => token + 1)}>
              Tentar novamente
            </button>
          </div>
        )}
        {!loading && !error && !teacher && (
          professors.length === 0 ? (
            <p className="profile-empty-state" role="status">Nenhum docente foi encontrado.</p>
          ) : routeState?.teacherId ? (
            <p className="profile-empty-state" role="status">
              O perfil docente solicitado não foi encontrado na lista carregada.
            </p>
          ) : (
            <div className="profile-teacher-picker">
              <label htmlFor="profile-teacher">Selecione um docente para consultar o perfil</label>
              <select
                id="profile-teacher"
                value={selectedTeacherId}
                onChange={(event) => setSelectedTeacherId(event.target.value)}
              >
                <option value="">Selecione um docente</option>
                {professors.map((professor) => (
                  <option key={professor.id} value={professor.id}>{professor.name}</option>
                ))}
              </select>
            </div>
          )
        )}

        {teacher && !loading && !error && (
          <div className="profile-content profile-content--stacked">
            {!routeState?.teacherId && (
              <div className="profile-teacher-picker profile-teacher-picker--full">
                <label htmlFor="profile-teacher">Docente do perfil</label>
                <select
                  id="profile-teacher"
                  value={selectedTeacherId}
                  onChange={(event) => {
                    setSelectedTeacherId(event.target.value)
                    setExpandedTopics([])
                  }}
                >
                  {professors.map((professor) => (
                    <option key={professor.id} value={professor.id}>{professor.name}</option>
                  ))}
                </select>
              </div>
            )}
            <section className="faculty-profile-card" aria-labelledby="faculty-name">
              <div className="faculty-identity">
                <span className="faculty-avatar" aria-hidden="true">
                  {teacher.name.trim().split(/\s+/).slice(0, 2).map((part) => part[0]).join('').toLocaleUpperCase('pt-BR')}
                </span>
                <div>
                  <h2 id="faculty-name">{teacher.name}</h2>
                  <p>Docente · orientação de TCC</p>
                </div>
              </div>

              <p className="faculty-availability">
                <span
                  className={`faculty-availability__dot${teacher.available === true ? ' is-available' : ''}`}
                  aria-hidden="true"
                />
                Disponível para orientação de TCC:{' '}
                {teacher.available === true
                  ? 'Sim'
                  : teacher.available === false
                    ? 'Não'
                    : 'Não informado'}
              </p>
              {teacher.lattes_url && (
                <a className="faculty-lattes-link" href={teacher.lattes_url} target="_blank" rel="noreferrer">
                  Currículo Lattes <span className="visually-hidden">(abre em nova aba)</span>
                </a>
              )}
            </section>

            <section className="faculty-areas-card" aria-labelledby="faculty-areas-title">
              <h2 id="faculty-areas-title">Áreas de conhecimento</h2>
              {knowledgeAreas.length > 0 ? (
                <ul className="faculty-areas-list">
                  {knowledgeAreas.map((area) => <li key={area.id}>{area.name}</li>)}
                </ul>
              ) : (
                <p className="profile-section-empty">Nenhuma área de conhecimento informada.</p>
              )}
            </section>

            <section className="thesis-topics-section" aria-labelledby="thesis-topics-title">
              <header className="thesis-topics-heading">
                <div>
                  <h2 id="thesis-topics-title">Temas de TCC</h2>
                  <p>
                    {isStudent
                      ? `${topics.length} ${topics.length === 1 ? 'tema ativo' : 'temas ativos'}`
                      : `${topics.length} ${topics.length === 1 ? 'tema disponível' : 'temas disponíveis'}`}
                  </p>
                </div>
                {isStudent && (
                  <button
                    className="new-topic-application"
                    type="button"
                    onClick={() => onNavigate('candidatura', { teacherId: teacher.id })}
                  >
                    Enviar candidatura para um novo tema
                  </button>
                )}
              </header>

              {topics.length > 0 ? (
                <ul className="faculty-thesis-topics">
                  {topics.map((topic) => {
                    const isExpanded = expandedTopics.includes(topic.id)
                    const descriptionId = `topic-description-${topic.id}`
                    return (
                      <li key={topic.id}>
                        <article className="faculty-thesis-topic">
                          <div className="faculty-thesis-topic__content">
                            <h3>{topic.title}</h3>
                            {!isExpanded && topic.description && (
                              <p className="faculty-topic-summary">
                                {topic.description.length > 100
                                  ? `${topic.description.slice(0, 100)}…`
                                  : topic.description}
                              </p>
                            )}
                            {topic.description && topic.description.length > 100 && (
                              <button
                                className="faculty-topic-toggle"
                                type="button"
                                aria-expanded={isExpanded}
                                aria-controls={descriptionId}
                                onClick={() => toggleTopicDescription(topic.id)}
                              >
                                {isExpanded ? 'Ver menos' : 'Ver mais'}
                              </button>
                            )}
                            {topic.description && topic.description.length > 100 && (
                              <div
                                className="faculty-topic-details"
                                id={descriptionId}
                                hidden={!isExpanded}
                              >
                                <p>{topic.description}</p>
                              </div>
                            )}
                          </div>
                          {isStudent && (
                            <button
                              type="button"
                              aria-label={`Candidatar-se ao tema ${topic.title}`}
                              onClick={() =>
                                onNavigate('candidatura', {
                                  teacherId: teacher.id,
                                  topicTitle: topic.title,
                                })
                              }
                            >
                              Candidatar-se neste tema
                            </button>
                          )}
                        </article>
                      </li>
                    )
                  })}
                </ul>
              ) : (
                <p className="profile-section-empty">Nenhum tema ativo informado para este docente.</p>
              )}
              {isStudent && topics.length > 0 && (
                <p className="application-notice">
                  A candidatura será avaliada pelo docente. Tema e disponibilidade devem ser confirmados antes da orientação.
                </p>
              )}
            </section>

            <section className="faculty-publications-card" aria-labelledby="publications-title">
              <header className="thesis-topics-heading">
                <div>
                  <h2 id="publications-title">Publicações</h2>
                  <p>{publications.length} {publications.length === 1 ? 'publicação' : 'publicações'} do docente</p>
                </div>
              </header>
              {publications.length > 0 ? (
                <ul className="faculty-publications-list">
                  {publications.map((publication) => (
                    <li key={publication.id}>
                      <article className="faculty-publication">
                        <h3>{publication.title}</h3>
                        <p>
                          {[publication.category, publication.year].filter(Boolean).join(' · ')
                            || 'Detalhes não informados'}
                        </p>
                      </article>
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="profile-section-empty">Nenhuma publicação informada.</p>
              )}
            </section>
          </div>
        )}
      </section>
    </main>
  )
}

export default PerfilDocente
