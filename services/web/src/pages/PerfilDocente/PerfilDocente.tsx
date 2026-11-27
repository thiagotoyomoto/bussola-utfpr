import { useState } from 'react'
import './PerfilDocente.css'
import type { NavigateToPage, UserProfile } from '../../types'
import { getTeacherAvailability } from '../../data/teacherAvailability'

const thesisTopics = [
  {
    title: 'Análise de Discurso em Redes Sociais',
    description:
      'Investigue como narrativas, identidades e sentidos são construídos em publicações e interações nas redes sociais.',
    area: 'Metodologia de Pesquisa',
    keywords: ['Análise de discurso', 'Redes sociais', 'Narrativas digitais'],
    team: 'Tamanho de equipe negociável',
    audience: 'Sistemas de Informação e Engenharia de Computação',
  },
  {
    title: 'Metodologia de Pesquisa Qualitativa',
    description:
      'Explore estratégias de coleta e interpretação de dados para compreender experiências e contextos sociais.',
    area: 'Metodologia de Pesquisa',
    keywords: ['Métodos qualitativos', 'Entrevistas', 'Pesquisa-ação'],
    team: 'Tamanho de equipe negociável',
    audience: 'Sistemas de Informação',
  },
  {
    title: 'Etnografia Digital',
    description:
      'Estude práticas e culturas de comunidades on-line com observação participante e registro de campo digital.',
    area: 'Pesquisa Digital',
    keywords: ['Observação participante', 'Comunidades on-line', 'Cultura digital'],
    team: 'Tamanho de equipe negociável',
    audience: 'Engenharia de Computação',
  },
]

const publications = [
  {
    title: 'Narrativas digitais e engajamento em redes sociais',
    venue: 'Revista de Metodologia Aplicada',
    year: '2024',
  },
  {
    title: 'Entrevistas em profundidade na pesquisa qualitativa contemporânea',
    venue: 'Cadernos de Pesquisa Social',
    year: '2023',
  },
  {
    title: 'Observação participante em comunidades on-line',
    venue: 'Anais do Simpósio de Cultura Digital',
    year: '2022',
  },
]

function PerfilDocente({
  profile,
  onNavigate,
}: {
  profile: UserProfile
  onNavigate: NavigateToPage
}) {
  const isStudent = profile === 'student'
  const [availableForTcc] = useState(getTeacherAvailability)
  const [expandedTopics, setExpandedTopics] = useState<string[]>([])

  const toggleTopicDescription = (title: string) => {
    setExpandedTopics((expanded) =>
      expanded.includes(title)
        ? expanded.filter((topicTitle) => topicTitle !== title)
        : [...expanded, title],
    )
  }

  const knowledgeAreas = [...new Set(thesisTopics.map((topic) => topic.area))]

  return (
    <main className="student-profile" id="main-content" tabIndex={-1}>
      <section className="profile-shell" aria-labelledby="profile-page-title">
        <header className="profile-page-heading">
          <div className="profile-page-heading__identity">
            <img src="/bussola.png" alt="" aria-hidden="true" />
            <div>
              <h1 id="profile-page-title">Perfil docente e temas de TCC</h1>
              <p>
                {isStudent
                  ? 'Conheça a docente e escolha um tema de TCC para sua candidatura.'
                  : 'Conheça a docente, sua área de pesquisa e os temas de orientação.'}
              </p>
            </div>
          </div>

        </header>

        <div className="profile-content profile-content--stacked">
          <section className="faculty-profile-card" aria-labelledby="faculty-name">
            <div className="faculty-identity">
              <span className="faculty-avatar" aria-hidden="true">AB</span>
              <div>
                <h2 id="faculty-name">Ana Beatriz</h2>
                <p>Docente · orientação de TCC</p>
              </div>
            </div>

            <p className="faculty-availability">
              <span
                className={`faculty-availability__dot${availableForTcc ? ' is-available' : ''}`}
                aria-hidden="true"
              />
              Disponível para orientação de TCC: {availableForTcc ? 'Sim' : 'Não'}
            </p>
          </section>

          <section className="faculty-areas-card" aria-labelledby="faculty-areas-title">
            <h2 id="faculty-areas-title">Áreas de conhecimento</h2>
            <ul className="faculty-areas-list">
              {knowledgeAreas.map((area) => (
                <li key={area}>{area}</li>
              ))}
            </ul>
          </section>

          <section className="thesis-topics-section" aria-labelledby="thesis-topics-title">
              <header className="thesis-topics-heading">
                <div>
                  <h2 id="thesis-topics-title">Temas de TCC</h2>
                  <p>
                    {isStudent
                      ? `${thesisTopics.length} temas · escolha o que deseja desenvolver`
                      : `${thesisTopics.length} temas de orientação disponíveis`}
                  </p>
                </div>
                {isStudent && (
                  <button
                    className="new-topic-application"
                    type="button"
                    onClick={() => onNavigate('candidatura')}
                  >
                    Enviar candidatura para um novo tema
                  </button>
                )}
              </header>

              <ul className="faculty-thesis-topics">
                {thesisTopics.map((topic) => (
                  <li key={topic.title}>
                    <article className="faculty-thesis-topic">
                      <div className="faculty-thesis-topic__content">
                        <h3>{topic.title}</h3>
                        {!expandedTopics.includes(topic.title) && (
                          <p className="faculty-topic-summary">
                            {topic.description.slice(0, 100)}…
                          </p>
                        )}
                        <button
                          className="faculty-topic-toggle"
                          type="button"
                          aria-expanded={expandedTopics.includes(topic.title)}
                          aria-controls={`topic-description-${topic.title.replaceAll(' ', '-')}`}
                          onClick={() => toggleTopicDescription(topic.title)}
                        >
                          {expandedTopics.includes(topic.title) ? 'Ver menos' : 'Ver mais'}
                        </button>
                        {expandedTopics.includes(topic.title) && (
                          <div
                            className="faculty-topic-details"
                            id={`topic-description-${topic.title.replaceAll(' ', '-')}`}
                          >
                          <p>{topic.description}</p>
                          <dl>
                            <div><dt>Área de conhecimento</dt><dd>{topic.area}</dd></div>
                            <div><dt>Equipe</dt><dd>{topic.team}</dd></div>
                            <div><dt>Divulgação</dt><dd>{topic.audience}</dd></div>
                          </dl>
                          </div>
                        )}
                        <ul className="topic-keywords" aria-label="Palavras-chave do tema">
                          {topic.keywords.map((keyword) => <li key={keyword}>{keyword}</li>)}
                        </ul>
                      </div>
                      {isStudent && (
                        <button
                          type="button"
                          aria-label={`Candidatar-se ao tema ${topic.title}`}
                          onClick={() =>
                            onNavigate('candidatura', { topicTitle: topic.title })
                          }
                        >
                          Candidatar-se neste tema
                        </button>
                      )}
                    </article>
                  </li>
                ))}
              </ul>
              {isStudent && (
                <p className="application-notice">
                  <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">
                    <circle cx="12" cy="12" r="10" />
                    <path d="M12 11v5m0-8h.01" />
                  </svg>
                  A candidatura será avaliada pela docente. Tema e disponibilidade
                  devem ser confirmados antes da orientação.
                </p>
              )}
            </section>

            <section className="faculty-publications-card" aria-labelledby="publications-title">
              <header className="thesis-topics-heading">
                <div>
                  <h2 id="publications-title">Publicações</h2>
                  <p>{publications.length} publicações da docente</p>
                </div>
              </header>

              <ul className="faculty-publications-list">
                {publications.map((publication) => (
                  <li key={publication.title}>
                    <article className="faculty-publication">
                      <h3>{publication.title}</h3>
                      <p>
                        {publication.venue} · {publication.year}
                      </p>
                    </article>
                  </li>
                ))}
              </ul>
            </section>
        </div>
      </section>
    </main>
  )
}

export default PerfilDocente
