import { useMemo, useState, type FormEvent } from 'react'
import './GestaoDocentes.css'
import type { NavigateToPage } from '../../types'
import { ApiError, fetchJson } from '../../lib/api'
import { ConfirmDeleteDialog } from '../../components/ConfirmDeleteDialog'
import { LoaderCircle, Trash2 } from 'lucide-react'
import { Button } from '../../components/ui/button'
import { Skeleton } from '../../components/ui/skeleton'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '../../components/ui/tooltip'
import { useOrganizations } from '../../hooks/useOrganizations'
import { useOrganizationalUnits } from '../../hooks/useOrganizationalUnits'
import { useRegistryProfessors } from '../../hooks/useRegistryProfessors'
import { useSearchList } from '../../hooks/useSearchList'
import { isValidTeacherEmail } from '../../lib/teacherImport'
import type { RegistryProfessor, SearchGraphFilters } from '../../lib/types'

const TABLE_SKELETON_ROWS = 10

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

function isDainfUnit(unit: { acronym: string; name: string }): boolean {
  return `${unit.acronym} ${unit.name}`.toLocaleLowerCase('pt-BR').includes('dainf')
}

function GestaoDocentes({ onNavigate }: { onNavigate: NavigateToPage }) {
  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [lattesUrl, setLattesUrl] = useState('')
  const [unitId, setUnitId] = useState('')
  const [query, setQuery] = useState('')
  const [saving, setSaving] = useState(false)
  const [nameError, setNameError] = useState(false)
  const [status, setStatus] = useState('')
  const [operationError, setOperationError] = useState<string | null>(null)
  const [searchReloadToken, setSearchReloadToken] = useState(0)
  const [professorToRemove, setProfessorToRemove] = useState<RegistryProfessor | null>(null)
  const [removingProfessorId, setRemovingProfessorId] = useState<string | null>(null)
  const [removeError, setRemoveError] = useState<string | null>(null)
  const {
    organizations,
    loading: organizationsLoading,
    error: organizationsError,
  } = useOrganizations()
  const {
    units,
    loading: unitsLoading,
    error: unitsError,
  } = useOrganizationalUnits(organizations.map((organization) => organization.id))
  const {
    professors,
    loading: registryLoading,
    error: registryError,
    reload,
  } = useRegistryProfessors()

  const dainfUnits = useMemo(() => units.filter(isDainfUnit), [units])
  const dainfUnitIds = useMemo(() => dainfUnits.map((unit) => unit.id), [dainfUnits])
  const searchFilters = useMemo(
    () => ({ ...EMPTY_FILTERS, organizationalUnitIds: dainfUnitIds }),
    [dainfUnitIds],
  )
  const {
    professors: searchableProfessors,
    loading: searchLoading,
    error: searchError,
  } = useSearchList({
    filters: searchFilters,
    page: 1,
    pageSize: 100,
    reloadToken: searchReloadToken,
    enabled: !organizationsLoading && !unitsLoading && dainfUnitIds.length > 0,
  })
  const departmentProfessors = professors.filter((professor) =>
    dainfUnitIds.includes(professor.organizational_unit_id),
  )
  const lattesUrlByProfessorId = new Map(
    searchableProfessors.map((professor) => [professor.id, professor.lattes_url]),
  )
  const selectedUnitId = dainfUnits.some((unit) => unit.id === unitId)
    ? unitId
    : dainfUnits[0]?.id ?? ''
  const normalizedQuery = query.trim().toLocaleLowerCase('pt-BR')
  const filteredProfessors = departmentProfessors.filter((professor) =>
    professor.full_name.toLocaleLowerCase('pt-BR').includes(normalizedQuery),
  )
  const departmentLoading = organizationsLoading || unitsLoading
  const departmentError = organizationsError?.message ?? unitsError?.message
  const listLoading = registryLoading || departmentLoading
  const listError = registryError
    ?? (departmentError ? new ApiError(null, departmentError) : null)

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!name.trim()) {
      setNameError(true)
      setOperationError(null)
      document.getElementById('faculty-name')?.focus()
      return
    }
    setNameError(false)
    if (!email.trim() || !isValidTeacherEmail(email)) {
      setOperationError('Informe um e-mail institucional válido (domínio utfpr.edu.br).')
      document.getElementById('faculty-email')?.focus()
      return
    }
    if (lattesUrl.trim()) {
      setOperationError(
        'O cadastro de URL do Lattes ainda não está disponível na API. O docente não foi cadastrado para evitar perder esse dado.',
      )
      return
    }
    setSaving(true)
    setOperationError(null)
    setStatus('')

    try {
      const created = await fetchJson<RegistryProfessor>('/registry/v1/professor', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          full_name: name.trim(),
          email: email.trim(),
          organizational_unit_id: selectedUnitId,
        }),
      })
      setName('')
      setEmail('')
      setLattesUrl('')
      setStatus(`${created.full_name} foi cadastrado como docente.`)
      reload()
      setSearchReloadToken((token) => token + 1)
    } catch (requestError: unknown) {
      setOperationError(
        requestError instanceof ApiError
          ? requestError.message
          : 'Não foi possível cadastrar o docente. Tente novamente.',
      )
    } finally {
      setSaving(false)
    }
  }

  const handleConfirmRemoveProfessor = async () => {
    if (!professorToRemove || removingProfessorId !== null) return
    const professor = professorToRemove
    setRemovingProfessorId(professor.id)
    setRemoveError(null)
    setStatus('')
    try {
      await fetchJson<unknown>(`/registry/v1/professor/${encodeURIComponent(professor.id)}`, {
        method: 'DELETE',
        credentials: 'include',
      })
      setStatus(`${professor.full_name} foi removido com sucesso.`)
      setProfessorToRemove(null)
      reload()
      setSearchReloadToken((token) => token + 1)
    } catch (requestError: unknown) {
      setRemoveError(
        requestError instanceof ApiError
          ? requestError.message
          : 'Não foi possível remover o docente. Tente novamente.',
      )
      setProfessorToRemove(null)
    } finally {
      setRemovingProfessorId(null)
    }
  }

  return (
    <main className="faculty-management" id="main-content" tabIndex={-1}>
      <section className="faculty-management__panel" aria-labelledby="faculty-management-title">
        <header className="faculty-management__heading">
          <div className="faculty-management__identity">
            <img src="/bussola.png" alt="" aria-hidden="true" />
            <div>
              <h1 id="faculty-management-title">Gestão de docentes</h1>
              <p>Adicione docentes ao cadastro do departamento.</p>
            </div>
          </div>
          <button
            className="faculty-management__back"
            type="button"
            onClick={() => onNavigate('gestao')}
          >
            Voltar à gestão de orientação
          </button>
        </header>

        <form className="faculty-management__form" onSubmit={handleSubmit} aria-busy={saving}>
          <h2>Adicionar docente</h2>
          <div className="faculty-management__form-fields">
            <div className="faculty-management__field">
              <label htmlFor="faculty-name">Nome completo <span aria-hidden="true">*</span></label>
              <input
                autoComplete="name"
                id="faculty-name"
                name="full_name"
                required
                aria-invalid={nameError}
                aria-describedby={nameError ? 'faculty-name-error' : undefined}
                value={name}
                onChange={(event) => {
                  setName(event.target.value)
                  if (event.target.value.trim()) setNameError(false)
                }}
                placeholder="Digite o nome completo do docente"
              />
              {nameError && (
                <p className="faculty-management__error" id="faculty-name-error" role="alert">
                  Informe o nome completo do docente.
                </p>
              )}
            </div>
            <div className="faculty-management__field">
              <label htmlFor="faculty-email">E-mail institucional <span aria-hidden="true">*</span></label>
              <input
                autoComplete="email"
                id="faculty-email"
                name="email"
                type="email"
                required
                value={email}
                onChange={(event) => {
                  setEmail(event.target.value)
                  setOperationError(null)
                }}
                placeholder="docente@utfpr.edu.br"
              />
            </div>
            <div className="faculty-management__field">
              <label htmlFor="faculty-lattes">URL do Lattes (opcional)</label>
              <input
                autoComplete="url"
                id="faculty-lattes"
                name="lattes_url"
                type="url"
                value={lattesUrl}
                onChange={(event) => {
                  setLattesUrl(event.target.value)
                  setOperationError(null)
                }}
                placeholder="https://lattes.cnpq.br/"
                aria-describedby="faculty-lattes-help"
              />
            </div>
            <div className="faculty-management__field">
              <label htmlFor="faculty-unit">Unidade organizacional <span aria-hidden="true">*</span></label>
              {departmentLoading ? (
                <div role="status" aria-live="polite" aria-busy="true" aria-label="Carregando unidades...">
                  <Skeleton className="h-11 w-full rounded-[var(--radius)]" aria-hidden="true" />
                </div>
              ) : departmentError ? (
                <p className="faculty-management__error" role="alert">{departmentError}</p>
              ) : dainfUnits.length === 0 ? (
                <p className="faculty-management__hint">
                  Nenhuma unidade do DAINF foi retornada pela API.
                </p>
              ) : (
                <select
                  id="faculty-unit"
                  name="organizational_unit_id"
                  required
                  value={selectedUnitId}
                  onChange={(event) => setUnitId(event.target.value)}
                >
                  {dainfUnits.map((unit) => (
                    <option key={unit.id} value={unit.id}>
                      {unit.acronym ? `${unit.acronym} — ${unit.name}` : unit.name}
                    </option>
                  ))}
                </select>
              )}
            </div>
            <button
              className="faculty-management__add"
              type="submit"
              disabled={saving || departmentLoading || !selectedUnitId || Boolean(departmentError) || email.trim() === ''}
            >
              {saving ? 'Adicionando...' : 'Adicionar docente'}
            </button>
          </div>
          <p className="faculty-management__hint">
            {`* Campo obrigatório. A API ainda não salva o URL do Lattes; deixe o campo vazio para concluir o cadastro. `}
            A associação de acesso ainda não está disponível.
          </p>
          <p className="visually-hidden" id="faculty-lattes-help">
            Quando informado, o cadastro ficará bloqueado até a API suportar persistir este URL.
          </p>
          <p className="faculty-management__status" role="status" aria-live="polite">
            {saving ? 'Adicionando docente...' : status}
          </p>
          {operationError && <p className="faculty-management__error" role="alert">{operationError}</p>}
          {removeError && <p className="faculty-management__error" role="alert">{removeError}</p>}
        </form>

        <section className="faculty-management__list" aria-labelledby="faculty-list-title">
          <div className="faculty-management__list-heading">
            <h2 id="faculty-list-title">Docentes cadastrados</h2>
            {!listLoading && !listError && (
              <span>{departmentProfessors.length} {departmentProfessors.length === 1 ? 'docente' : 'docentes'}</span>
            )}
          </div>
          {searchError && !searchLoading && (
            <p className="faculty-management__error" role="alert">
              Não foi possível consultar os dados de Lattes. Os demais dados cadastrais continuam disponíveis.
              {' '}
              <button
                type="button"
                onClick={() => setSearchReloadToken((token) => token + 1)}
              >
                Tentar novamente
              </button>
            </p>
          )}
          <label className="faculty-management__search" htmlFor="faculty-search">
            <span className="visually-hidden">Buscar docente cadastrado</span>
            <input
              id="faculty-search"
              type="search"
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              placeholder="Buscar por docente..."
            />
          </label>

          {listLoading && (
            <div
              className="faculty-management__table-scroll"
              role="status"
              aria-live="polite"
              aria-busy="true"
              aria-label="Carregando docentes..."
            >
              <table aria-hidden="true">
                <thead>
                  <tr>
                    <th scope="col">Nome completo</th>
                    <th scope="col">Lattes</th>
                    <th scope="col">Acesso</th>
                    <th scope="col" className="faculty-management__actions-heading">Ações</th>
                  </tr>
                </thead>
                <tbody>
                  {Array.from({ length: TABLE_SKELETON_ROWS }, (_, rowIndex) => (
                    <tr key={`skeleton-row-${rowIndex}`}>
                      <th scope="row"><Skeleton className="h-4 w-48 max-w-full" /></th>
                      <td><Skeleton className="h-4 w-32 max-w-full" /></td>
                      <td><Skeleton className="h-4 w-24 max-w-full" /></td>
                      <td className="faculty-management__actions-cell">
                        <div className="faculty-management__actions">
                          <Skeleton className="size-7" />
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          {listError && !listLoading && (
            <div className="faculty-management__error" role="alert">
              <p>{listError.message}</p>
              <button
                type="button"
                onClick={() => {
                  reload()
                  setSearchReloadToken((token) => token + 1)
                }}
              >
                Tentar novamente
              </button>
            </div>
          )}
          {!listLoading && !listError && departmentProfessors.length === 0 && (
            <p className="faculty-management__hint">
              {dainfUnitIds.length === 0
                ? 'A API não retornou unidades organizacionais do DAINF.'
                : 'Nenhum docente cadastrado neste departamento.'}
            </p>
          )}
          {!listLoading && !listError && departmentProfessors.length > 0 && filteredProfessors.length === 0 && (
            <p className="faculty-management__hint">Nenhum docente corresponde à busca.</p>
          )}
          {!listLoading && !listError && filteredProfessors.length > 0 && (
            <div
              className="faculty-management__table-scroll"
              role="region"
              aria-label="Tabela de docentes cadastrados"
              tabIndex={0}
              aria-busy={listLoading}
            >
              <table>
                <caption className="visually-hidden">
                  Docentes, disponibilidade dos dados de Lattes e situação de acesso.
                </caption>
                <thead>
                  <tr>
                    <th scope="col">Nome completo</th>
                    <th scope="col">Lattes</th>
                    <th scope="col">Acesso</th>
                    <th scope="col" className="faculty-management__actions-heading">Ações</th>
                  </tr>
                </thead>
                <tbody>
                  {filteredProfessors.map((professor) => (
                    <tr key={professor.id}>
                      <th scope="row">{professor.full_name}</th>
                      <td>
                        {searchLoading ? (
                          <Skeleton className="h-4 w-32 max-w-full" aria-hidden="true" />
                        ) : searchError ? 'Indisponível' : lattesUrlByProfessorId.get(professor.id) ? (
                          <a
                            href={lattesUrlByProfessorId.get(professor.id) ?? undefined}
                            target="_blank"
                            rel="noreferrer"
                            className="faculty-management__lattes-url"
                          >
                            {lattesUrlByProfessorId.get(professor.id)}
                            <span className="visually-hidden"> de {professor.full_name} (abre em nova aba)</span>
                          </a>
                        ) : 'Não informado'}
                      </td>
                      <td>Não associado</td>
                      <td className="faculty-management__actions-cell">
                        <div className="faculty-management__actions">
                          <Tooltip>
                            <TooltipTrigger
                              render={
                                <Button
                                  type="button"
                                  variant="destructive"
                                  size="icon-sm"
                                  aria-label={`Remover ${professor.full_name}`}
                                  disabled={removingProfessorId !== null}
                                  onClick={() => {
                                    setRemoveError(null)
                                    setProfessorToRemove(professor)
                                  }}
                                />
                              }
                            >
                              {removingProfessorId === professor.id ? (
                                <LoaderCircle
                                  className="animate-spin"
                                  aria-hidden="true"
                                />
                              ) : (
                                <Trash2 aria-hidden="true" />
                              )}
                            </TooltipTrigger>
                            <TooltipContent>
                              {removingProfessorId === professor.id
                                ? 'Removendo docente...'
                                : 'Remover docente'}
                            </TooltipContent>
                          </Tooltip>
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
        <ConfirmDeleteDialog
          open={professorToRemove !== null}
          onOpenChange={(open) => {
            if (!open) setProfessorToRemove(null)
          }}
          professorName={professorToRemove?.full_name ?? ''}
          loading={removingProfessorId !== null}
          onConfirm={handleConfirmRemoveProfessor}
        />
      </section>
    </main>
  )
}

export default GestaoDocentes
