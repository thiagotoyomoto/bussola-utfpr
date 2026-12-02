import { useState, type FormEvent } from 'react'
import { Copy, ArrowLeft } from 'lucide-react'
import { useLocation } from 'react-router-dom'
import './Candidatura.css'
import type { NavigateToPage, NavigationState } from '../../types'
import type { SearchGraphFilters } from '../../lib/types'
import { useSearchList } from '../../hooks/useSearchList'

interface GeneratedProposal {
  studentName: string
  studentId: string
  course: string
  period: string
  studentEmail: string
  provisionalTitle: string
  research: string
  motivation: string
  teacherName: string
  teacherEmail: string
  topicTitle: string
  subject: string
  message: string
}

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

const DEMONSTRATION_VALUES = {
  studentName: 'Estudante Exemplo',
  studentId: 'DEMO-2026-001',
  course: 'Ciências Sociais',
  period: '7º período',
  studentEmail: 'estudante@example.invalid',
  provisionalTitle: 'Narrativas sobre educação em comunidades de redes sociais',
  research:
    'Quero investigar como estudantes constroem sentidos sobre a experiência universitária em redes sociais. Pretendo delimitar um corpus de publicações públicas e analisá-lo com métodos qualitativos e análise de discurso.',
  motivation:
    'Tenho interesse em pesquisa qualitativa e cultura digital. Busco orientação para formular o problema, definir critérios éticos de coleta e desenvolver uma análise de discurso consistente.',
}

function getFormValue(formData: FormData, name: string): string {
  const value = formData.get(name)
  return typeof value === 'string' ? value.trim() : ''
}

function Candidatura({ onNavigate }: { onNavigate: NavigateToPage }) {
  const location = useLocation()
  const navigationState: NavigationState | null =
    typeof location.state === 'object' && location.state !== null
      ? location.state as NavigationState
      : null
  const [selectedTeacherId, setSelectedTeacherId] = useState('')
  const [proposal, setProposal] = useState<GeneratedProposal | null>(null)
  const [generationStatus, setGenerationStatus] = useState('')
  const [copyStatus, setCopyStatus] = useState('')
  const {
    professors,
    loading: professorsLoading,
    error: professorsError,
  } = useSearchList({
    filters: EMPTY_FILTERS,
    page: 1,
    pageSize: 100,
  })

  const teacherId = navigationState?.teacherId ?? selectedTeacherId
  const teacher = teacherId
    ? professors.find((professor) => professor.id === teacherId)
    : undefined
  const selectedTopic = navigationState?.topicTitle ?? ''
  const teacherName = teacher?.name ?? ''

  const handleGenerate = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const formData = new FormData(event.currentTarget)
    const studentName = getFormValue(formData, 'student_name')
    const studentId = getFormValue(formData, 'student_id')
    const course = getFormValue(formData, 'course')
    const period = getFormValue(formData, 'period')
    const studentEmail = getFormValue(formData, 'student_email')
    const provisionalTitle = getFormValue(formData, 'provisional_title')
    const research = getFormValue(formData, 'research')
    const motivation = getFormValue(formData, 'motivation')
    const resolvedTeacherName = teacherName || 'docente responsável'
    const topic = selectedTopic || provisionalTitle
    const subject = `Candidatura para orientação de TCC — ${topic}`
    const message = [
      `Prezada professora ${resolvedTeacherName},`,
      '',
      `Sou ${studentName}, estudante de ${course}, ${period}, matrícula ${studentId}. Gostaria de apresentar minha candidatura para orientação de TCC no tema “${topic}”.`,
      '',
      'Título provisório da proposta',
      provisionalTitle,
      '',
      'Proposta e interesses de pesquisa',
      research,
      '',
      'Motivação para a orientação',
      motivation,
      '',
      'Agradeço pela atenção e fico à disposição para conversar sobre a proposta e a possibilidade de orientação.',
      '',
      'Esta proposta foi gerada com auxílio da Bússola.',
      '',
      'Atenciosamente,',
      studentName,
      `${course} · ${period}`,
      `Matrícula: ${studentId}`,
      studentEmail,
    ].join('\n')

    setProposal({
      studentName,
      studentId,
      course,
      period,
      studentEmail,
      provisionalTitle,
      research,
      motivation,
      teacherName: resolvedTeacherName,
      teacherEmail: '',
      topicTitle: topic,
      subject,
      message,
    })
    setGenerationStatus('Proposta gerada. Revise os dados antes de copiar a mensagem.')
    setCopyStatus('')
  }

  const handleCopy = async (label: string, value: string) => {
    try {
      if (!navigator.clipboard) {
        throw new Error('A cópia não está disponível neste navegador.')
      }
      await navigator.clipboard.writeText(value)
      setCopyStatus(`${label} copiado.`)
    } catch {
      setCopyStatus(`Não foi possível copiar ${label.toLocaleLowerCase('pt-BR')}. Selecione e copie o texto manualmente.`)
    }
  }

  const invalidateProposal = () => {
    if (proposal) {
      setProposal(null)
      setGenerationStatus('Os dados foram alterados. Gere novamente a proposta para atualizar a prévia.')
      setCopyStatus('')
    }
  }

  const navigateToProfile = () =>
    onNavigate('perfil-docente', teacher ? { teacherId: teacher.id } : undefined)

  return (
    <main className="student-application" id="main-content" tabIndex={-1}>
      <nav className="application-breadcrumb" aria-label="Trilha de navegação">
        <button type="button" onClick={() => onNavigate('encontrar-orientacao')}>
          <ArrowLeft aria-hidden="true" focusable="false" />
          Voltar à busca
        </button>
        <span aria-hidden="true">/</span>
        <button type="button" onClick={navigateToProfile}>
          {teacherName || 'Perfil docente'}
        </button>
        <span aria-hidden="true">/</span>
        <span aria-current="page">Proposta de candidatura</span>
      </nav>

      <header className="application-heading">
        <div>
          <h1 id="application-title">Gerar proposta de candidatura para orientação</h1>
          <p>
            Preencha sua proposta de TCC a partir do tema cadastrado e gere um texto estruturado para encaminhar por e-mail à docência responsável.
          </p>
        </div>
        <div className="application-heading__actions">
          <button
            className="return-profile-link"
            type="button"
            onClick={navigateToProfile}
          >
            <ArrowLeft aria-hidden="true" focusable="false" />
            Voltar ao perfil
          </button>
          <span className="application-demo-badge">Dados demonstrativos</span>
        </div>
      </header>

      {professorsError && !professorsLoading && (
        <p className="application-data-error" role="alert">
          Não foi possível carregar os dados do docente. A proposta ainda pode ser gerada, mas o nome e o e-mail do destinatário não serão preenchidos.
        </p>
      )}

      {!navigationState?.teacherId && (
        <div className="application-teacher-picker">
          <label htmlFor="application-teacher">Docente responsável</label>
          {professorsLoading ? (
            <p role="status" aria-busy="true">Carregando docentes...</p>
          ) : (
            <select
              id="application-teacher"
              value={selectedTeacherId}
              onChange={(event) => {
                setSelectedTeacherId(event.target.value)
                invalidateProposal()
              }}
            >
              <option value="">Selecione um docente</option>
              {professors.map((professor) => (
                <option key={professor.id} value={professor.id}>{professor.name}</option>
              ))}
            </select>
          )}
        </div>
      )}

      <div className="application-layout">
        <form
          className="application-form"
          aria-labelledby="academic-info-title"
          onSubmit={handleGenerate}
          onChange={invalidateProposal}
        >
          <section className="application-section" aria-labelledby="academic-info-title">
            <div className="application-section__heading">
              <h2 id="academic-info-title">Identificação acadêmica</h2>
              <p><span aria-hidden="true">*</span> Campos obrigatórios · dados fictícios</p>
            </div>

            <div className="academic-fields">
              <div className="application-field">
                <label htmlFor="student-name">Nome completo <span aria-hidden="true">*</span></label>
                <input
                  id="student-name"
                  name="student_name"
                  type="text"
                  autoComplete="name"
                  required
                  defaultValue={DEMONSTRATION_VALUES.studentName}
                />
              </div>
              <div className="application-field">
                <label htmlFor="student-id">Matrícula <span aria-hidden="true">*</span></label>
                <input id="student-id" name="student_id" type="text" required defaultValue={DEMONSTRATION_VALUES.studentId} />
              </div>
              <div className="application-field">
                <label htmlFor="student-course">Curso <span aria-hidden="true">*</span></label>
                <input id="student-course" name="course" type="text" required defaultValue={DEMONSTRATION_VALUES.course} />
              </div>
              <div className="application-field">
                <label htmlFor="student-period">Período <span aria-hidden="true">*</span></label>
                <input id="student-period" name="period" type="text" required defaultValue={DEMONSTRATION_VALUES.period} />
              </div>
              <div className="application-field">
                <label htmlFor="student-email">E-mail acadêmico <span aria-hidden="true">*</span></label>
                <input
                  id="student-email"
                  name="student_email"
                  type="email"
                  autoComplete="email"
                  required
                  defaultValue={DEMONSTRATION_VALUES.studentEmail}
                />
              </div>
            </div>
          </section>

          <section className="application-section proposal-section" aria-labelledby="proposal-title">
            <h2 id="proposal-title">Sua proposta de candidatura</h2>
            {selectedTopic && (
              <p className="application-selected-topic">
                Tema de TCC selecionado: <strong>{selectedTopic}</strong>
              </p>
            )}
            <div className="application-field">
              <label htmlFor="proposal-subject">
                Título provisório da proposta <span aria-hidden="true">*</span>
              </label>
              <input
                id="proposal-subject"
                name="provisional_title"
                type="text"
                required
                defaultValue={DEMONSTRATION_VALUES.provisionalTitle}
              />
            </div>
            <div className="application-field">
              <label htmlFor="research-interests">
                Proposta e interesses de pesquisa <span aria-hidden="true">*</span>
              </label>
              <textarea
                id="research-interests"
                name="research"
                rows={4}
                required
                defaultValue={DEMONSTRATION_VALUES.research}
              />
            </div>
            <div className="application-field">
              <label htmlFor="orientation-motivation">
                Motivação para a orientação <span aria-hidden="true">*</span>
              </label>
              <textarea
                id="orientation-motivation"
                name="motivation"
                rows={4}
                required
                defaultValue={DEMONSTRATION_VALUES.motivation}
              />
            </div>
          </section>

          <div className="application-consent">
            <input id="application-consent" name="consent" type="checkbox" required />
            <label htmlFor="application-consent">
              Revisei os dados e o conteúdo que serão incluídos na proposta de candidatura para orientação de TCC.{' '}
              <span aria-hidden="true">*</span>
            </label>
          </div>

          <div className="application-submit-row">
            <p>A geração da proposta não envia e-mail automaticamente.</p>
            <button type="submit">
              Gerar proposta
            </button>
          </div>
        </form>

        <aside className="application-preview" aria-labelledby="application-preview-title">
          <header className="application-preview__heading">
            <h2 id="application-preview-title">Prévia do e-mail</h2>
            <p>
              {proposal
                ? 'Confira o texto gerado antes de encaminhar por e-mail.'
                : 'Gere a proposta para visualizar os dados de encaminhamento.'}
            </p>
          </header>

          {proposal ? (
            <div className="application-preview__generated" aria-live="polite">
              <div className="application-preview__metadata">
                <div>
                  <p className="application-preview__label">Para</p>
                  <p>{proposal.teacherName} · Docente responsável</p>
                  <p className="application-preview__muted">
                    E-mail não informado pela plataforma
                  </p>
                </div>
                <button
                  className="application-copy-button"
                  type="button"
                  disabled={!proposal.teacherEmail}
                  aria-label="Copiar e-mail da docente, indisponível"
                  title="O e-mail da docente não está disponível na plataforma."
                >
                  <Copy aria-hidden="true" focusable="false" />
                </button>
              </div>
              <div className="application-preview__metadata">
                <div>
                  <p className="application-preview__label">Assunto</p>
                  <p>{proposal.subject}</p>
                </div>
                <button
                  className="application-copy-button"
                  type="button"
                  aria-label="Copiar assunto do e-mail"
                  onClick={() => void handleCopy('Assunto', proposal.subject)}
                >
                  <Copy aria-hidden="true" focusable="false" />
                </button>
              </div>
              <section className="application-preview__message" aria-labelledby="application-message-title">
                <div className="application-preview__message-heading">
                  <h3 id="application-message-title">Mensagem</h3>
                  <button
                    className="application-copy-button"
                    type="button"
                    aria-label="Copiar mensagem completa"
                    onClick={() => void handleCopy('Mensagem', proposal.message)}
                  >
                    <Copy aria-hidden="true" focusable="false" />
                  </button>
                </div>
                <p className="application-preview__message-text">{proposal.message}</p>
              </section>
              <p className="application-preview__notice">
                A proposta não é enviada automaticamente. Revise e encaminhe o texto pelo seu serviço de e-mail. A aceitação e as vagas dependem de confirmação da docência responsável. Evite dados pessoais sensíveis.
              </p>
              <p className="application-preview__vacancies">A disponibilidade precisa ser confirmada pela docência responsável.</p>
              <p className="application-copy-status" role="status" aria-live="polite" aria-atomic="true">
                {copyStatus}
              </p>
            </div>
          ) : (
            <div className="application-preview__waiting" role="status" aria-live="polite">
              <p className="application-preview__waiting-label">Aguardando geração</p>
              <h3>Sua proposta aparecerá aqui</h3>
              <p>
                Revise os dados do formulário e clique em “Gerar proposta”. O e-mail da docente, o assunto e a mensagem ficarão disponíveis para copiar separadamente.
              </p>
            </div>
          )}
          <p className="application-preview__footer">
            A proposta não é enviada automaticamente. Após gerar, você poderá revisar e encaminhar o texto pelo seu serviço de e-mail.
          </p>
          <p className="application-generation-status" role="status" aria-live="polite" aria-atomic="true">
            {generationStatus}
          </p>
        </aside>
      </div>
    </main>
  )
}

export default Candidatura
