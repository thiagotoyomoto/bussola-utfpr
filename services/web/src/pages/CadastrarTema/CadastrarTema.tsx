import { useEffect, useState, type FormEvent } from 'react'
import './CadastrarTema.css'
import type { NavigateToPage } from '../../types'
import { ApiError, buildProfessorThemePath, fetchJson } from '../../lib/api'
import type { RegistryTheme } from '../../lib/types'
import { useLinkedProfessor } from '../../hooks/useLinkedProfessor'

interface CadastrarTemaProps {
  onNavigate: NavigateToPage
  mode?: 'create' | 'edit' | 'view'
  themeId?: string
  /** Docente responsável pelo tema, usado na visualização de perfis de outros docentes. */
  professorId?: string
}

function CadastrarTema({
  onNavigate,
  mode = 'create',
  themeId = '',
  professorId: professorIdOverride,
}: CadastrarTemaProps) {
  const isEditing = mode === 'edit'
  const isViewing = mode === 'view'
  const needsTheme = isEditing || isViewing
  const editingThemeId = needsTheme ? themeId.trim() : ''
  const overrideProfessorId = (professorIdOverride ?? '').trim()
  const {
    professor,
    loading,
    error,
    reload,
  } = useLinkedProfessor({ enabled: !isViewing || !overrideProfessorId })
  const [title, setTitle] = useState('')
  const [description, setDescription] = useState('')
  const [originalTitle, setOriginalTitle] = useState('')
  const [originalDescription, setOriginalDescription] = useState('')
  const [titleError, setTitleError] = useState(false)
  const [submitError, setSubmitError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const [themeLoading, setThemeLoading] = useState(needsTheme && Boolean(editingThemeId))
  const [themeError, setThemeError] = useState<ApiError | null>(null)
  const [themeReloadToken, setThemeReloadToken] = useState(0)
  const professorId = isViewing && overrideProfessorId
    ? overrideProfessorId
    : professor?.id ?? ''
  const hasProfessor = isViewing ? Boolean(professorId) : Boolean(professor)

  useEffect(() => {
    if (!needsTheme || !professorId || !editingThemeId) return
    const controller = new AbortController()
    fetchJson<RegistryTheme>(buildProfessorThemePath(professorId, editingThemeId), {
      credentials: 'include',
      signal: controller.signal,
    })
      .then((theme) => {
        if (controller.signal.aborted) return
        setTitle(theme.title)
        setDescription(theme.description)
        setOriginalTitle(theme.title)
        setOriginalDescription(theme.description)
        setThemeError(null)
        setThemeLoading(false)
      })
      .catch((fetchError: unknown) => {
        if (controller.signal.aborted) return
        if (fetchError instanceof DOMException && fetchError.name === 'AbortError') return
        setThemeError(
          fetchError instanceof ApiError
            ? fetchError.status === 404
              ? new ApiError(404, 'Tema não encontrado.')
              : fetchError
            : new ApiError(
                null,
                isViewing
                  ? 'Não foi possível carregar o tema.'
                  : 'Não foi possível carregar o tema para edição.',
              ),
        )
        setThemeLoading(false)
      })

    return () => controller.abort()
  }, [needsTheme, professorId, editingThemeId, themeReloadToken, isViewing])

  const handleRetryTheme = () => {
    setThemeError(null)
    setThemeLoading(true)
    setThemeReloadToken((token) => token + 1)
  }

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (
      saving ||
      !professor ||
      (needsTheme && (!editingThemeId || themeLoading || themeError))
    ) {
      return
    }
    const trimmedTitle = title.trim()
    if (!trimmedTitle) {
      setTitleError(true)
      setSubmitError('Informe o tema / provável título.')
      document.getElementById('topic-title')?.focus()
      return
    }
    setTitleError(false)
    setSubmitError(null)
    setSaving(true)
    try {
      const payload = isEditing
        ? { title: trimmedTitle, description: description.trim() }
        : { title: trimmedTitle, description: description.trim(), active: true }
      await fetchJson<RegistryTheme>(
        buildProfessorThemePath(professor.id, isEditing ? editingThemeId : undefined),
        {
          method: isEditing ? 'PATCH' : 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify(payload),
        },
      )
      setSaving(false)
      onNavigate('docentes', {
        notice: isEditing ? 'Tema atualizado com sucesso.' : 'Tema cadastrado com sucesso.',
      })
    } catch (requestError: unknown) {
      setSaving(false)
      setSubmitError(
        requestError instanceof ApiError
          ? requestError.message
          : isEditing
            ? 'Não foi possível atualizar o tema. Tente novamente.'
            : 'Não foi possível cadastrar o tema. Tente novamente.',
      )
    }
  }

  const showMissingTheme = needsTheme && !editingThemeId
  const showThemeLoading = needsTheme && Boolean(editingThemeId) && themeLoading
  const showThemeError = needsTheme && Boolean(editingThemeId) && themeError && !themeLoading
  const showForm =
    !needsTheme || (Boolean(editingThemeId) && !themeLoading && !themeError)
  const hasThemeChanges =
    title.trim() !== originalTitle || description.trim() !== originalDescription

  return (
    <main className="topic-registration" id="main-content" tabIndex={-1}>
      <nav className="topic-breadcrumb" aria-label="Trilha de navegação">
        <button type="button" onClick={() => onNavigate('sobre')}>Início</button>
        <span aria-hidden="true">›</span>
        <button type="button" onClick={() => onNavigate('docentes')}>Perfil</button>
        <span aria-hidden="true">›</span>
        <span aria-current="page">
          {isViewing ? 'Visualizar tema' : isEditing ? 'Editar tema' : 'Adicionar tema'}
        </span>
      </nav>

      <header className="topic-page-heading">
        <div className="topic-page-heading__identity">
          <img src="/bussola.png" alt="" aria-hidden="true" />
          <div>
            <h1 id="topic-page-title">
              {isViewing
                ? 'Visualizar tema de TCC'
                : isEditing
                  ? 'Editar tema de TCC'
                  : 'Adicionar tema de TCC'}
            </h1>
            <p>
              {isViewing
                ? 'Visualize o título e a descrição completos do tema de TCC.'
                : isEditing
                  ? 'Atualize as informações do tema de TCC apresentado aos estudantes.'
                  : 'Apresente sua proposta de pesquisa e encontre estudantes para desenvolver o TCC.'}
            </p>
          </div>
        </div>
      </header>

      {loading && (
        <p className="topic-load-state" role="status" aria-live="polite" aria-busy="true">
          Carregando dados do docente...
        </p>
      )}
      {error && !loading && (
        <div className="topic-load-error" role="alert">
          <p>{error.message}</p>
          <button type="button" onClick={reload}>Tentar novamente</button>
        </div>
      )}
      {!loading && !error && !hasProfessor && (
        <div className="topic-load-state" role="status">
          <p>
            {isViewing
              ? 'Não foi possível identificar o docente responsável pelo tema.'
              : 'Seu usuário não está vinculado a um cadastro docente.'}
          </p>
          <button type="button" onClick={() => onNavigate('docentes')}>
            Voltar ao perfil
          </button>
        </div>
      )}

      {!loading && !error && hasProfessor && showMissingTheme && (
        <div className="topic-load-state" role="status">
          <p>
            {isViewing
              ? 'Nenhum tema selecionado para visualização.'
              : 'Nenhum tema selecionado para edição.'}
          </p>
          <button type="button" onClick={() => onNavigate('docentes')}>
            Voltar ao perfil
          </button>
        </div>
      )}
      {!loading && !error && hasProfessor && showThemeLoading && (
        <p className="topic-load-state" role="status" aria-live="polite" aria-busy="true">
          Carregando dados do tema...
        </p>
      )}
      {!loading && !error && hasProfessor && showThemeError && themeError && (
        <div className="topic-load-error" role="alert">
          <p>{themeError.message}</p>
          <button type="button" onClick={handleRetryTheme}>Tentar novamente</button>
        </div>
      )}

      {!loading && !error && hasProfessor && showForm && (
        <div className="topic-registration__layout">
          {isViewing ? (
            <section className="topic-form topic-view" aria-labelledby="topic-page-title">
              <fieldset className="topic-form__section topic-form__section--details">
                <legend>Detalhes do tema</legend>
                <div className="topic-field">
                  <span className="topic-field__label">Tema / provável título</span>
                  <p className="topic-view__value">{title}</p>
                </div>
                <div className="topic-field">
                  <span className="topic-field__label">Descrição</span>
                  {description.trim() ? (
                    <p className="topic-view__value topic-view__value--description">
                      {description}
                    </p>
                  ) : (
                    <p className="topic-view__value topic-view__value--description topic-view__value--empty">
                      Nenhuma descrição informada.
                    </p>
                  )}
                </div>
              </fieldset>
            </section>
          ) : (
            <form className="topic-form" aria-labelledby="topic-page-title" onSubmit={handleSubmit}>
              <p className="topic-form__required-note">
                Campos com <span aria-hidden="true">*</span> são obrigatórios. A descrição é opcional.
              </p>

              <fieldset className="topic-form__section topic-form__section--details">
                <legend>Detalhes do tema</legend>
                <div className="topic-field">
                  <label htmlFor="topic-title">Tema / provável título <span aria-hidden="true">*</span></label>
                  <input
                    id="topic-title"
                    name="titulo"
                    required
                    aria-invalid={titleError}
                    aria-describedby={titleError ? 'topic-title-error' : undefined}
                    value={title}
                    onChange={(event) => {
                      setTitle(event.target.value)
                      if (event.target.value.trim()) setTitleError(false)
                      setSubmitError(null)
                    }}
                    disabled={saving}
                  />
                  {titleError && (
                    <p className="topic-field__error" id="topic-title-error" role="alert">
                      Informe o tema / provável título.
                    </p>
                  )}
                </div>

                <div className="topic-field">
                  <label htmlFor="topic-description">Descrição – opcional</label>
                  <textarea
                    id="topic-description"
                    name="descricao"
                    rows={4}
                    value={description}
                    onChange={(event) => setDescription(event.target.value)}
                    placeholder="Descreva o problema, objetivos e resultados esperados."
                    disabled={saving}
                  />
                </div>
              </fieldset>

              <div className="topic-form__footer">
                <p>
                  {isEditing
                    ? 'Revise os dados antes de salvar suas alterações.'
                    : 'Revise os dados antes de anunciar sua proposta.'}
                </p>
                <div className="topic-form__actions">
                  <button
                    className="topic-button topic-button--secondary"
                    type="button"
                    onClick={() => onNavigate('docentes')}
                    disabled={saving}
                  >
                    Cancelar
                  </button>
                  <button
                    className="topic-button topic-button--primary"
                    type="submit"
                    disabled={saving || (isEditing && !hasThemeChanges)}
                  >
                    {saving ? (
                      <>
                        <span className="topic-spinner" aria-hidden="true" />
                        Salvando...
                      </>
                    ) : isEditing ? (
                      'Salvar alterações'
                    ) : (
                      'Anunciar proposta'
                    )}
                  </button>
                </div>
                {submitError && (
                  <p className="topic-submit-status topic-submit-status--error" role="alert">
                    {submitError}
                  </p>
                )}
              </div>
            </form>
          )}

          <aside
            className="topic-registration__sidebar"
            aria-label={isViewing ? 'Informações sobre o tema' : 'Orientações para publicar o tema'}
          >
            {isViewing ? (
              <section className="topic-info-card" aria-labelledby="topic-view-about-title">
                <h2 id="topic-view-about-title">Sobre o tema</h2>
                <h3>Visualização completa</h3>
                <p>O título e a descrição são exibidos na íntegra nesta página.</p>
                <h3>Vínculo com o docente</h3>
                <p>O tema permanece vinculado ao perfil do docente responsável.</p>
              </section>
            ) : (
              <>
                <section className="topic-info-card" aria-labelledby="topic-before-title">
                  <h2 id="topic-before-title">
                    {isEditing ? 'Antes de salvar' : 'Antes de anunciar'}
                  </h2>
                  <h3>Defina um título claro</h3>
                  <p>Indique o problema ou oportunidade que o trabalho pretende investigar.</p>
                  <h3>Descreva o tema</h3>
                  <p>A descrição ajuda estudantes a entender o escopo e os objetivos da proposta.</p>
                  <h3>Revise antes de enviar</h3>
                  <p>
                    {isEditing
                      ? 'O tema atualizado permanece vinculado ao seu perfil docente.'
                      : 'O tema fica vinculado ao seu perfil docente após o cadastro.'}
                  </p>
                </section>
                <section className="topic-info-card topic-info-card--note">
                  <h2>Divulgação do tema</h2>
                  <p>
                    {isEditing
                      ? 'A edição do tema não altera sua disponibilidade para orientação.'
                      : 'O cadastro do tema não confirma uma orientação.'}
                  </p>
                </section>
              </>
            )}
          </aside>
        </div>
      )}
    </main>
  )
}

export default CadastrarTema
