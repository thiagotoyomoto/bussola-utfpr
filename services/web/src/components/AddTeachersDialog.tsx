import { useMemo, useRef, useState, type ChangeEvent, type FormEvent } from 'react'
import { LoaderCircle } from 'lucide-react'
import './AddTeachersDialog.css'
import { ApiError, fetchJson } from '../lib/api'
import type { OrganizationalUnit, RegistryProfessor } from '../lib/types'
import {
  isValidTeacherEmail,
  parseTeacherFile,
  resolveTeacherRows,
  type ImportedTeacherRow,
} from '../lib/teacherImport'
import { Button } from './ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from './ui/dialog'
import { Input } from './ui/input'
import { Skeleton } from './ui/skeleton'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from './ui/select'
import { Tabs, TabsContent, TabsList, TabsTrigger } from './ui/tabs'

interface AddTeachersDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  units: OrganizationalUnit[]
  unitsLoading: boolean
  unitsError: string | null
  onAdded: (message: string) => void
}

interface UnitSelectProps {
  id: string
  value: string
  onChange: (value: string) => void
  units: OrganizationalUnit[]
  loading: boolean
  error: string | null
  disabled?: boolean
}

function UnitSelect({
  id,
  value,
  onChange,
  units,
  loading,
  error,
  disabled = false,
}: UnitSelectProps) {
  if (loading) {
    return (
      <div role="status" aria-live="polite" aria-busy="true" aria-label="Carregando unidades...">
        <Skeleton className="h-11 w-full rounded-[var(--radius)]" aria-hidden="true" />
      </div>
    )
  }
  if (error) {
    return <p className="add-teachers-error" role="alert">{error}</p>
  }
  if (units.length === 0) {
    return <p className="add-teachers-hint">Nenhuma unidade do DAINF foi retornada pela API.</p>
  }
  const selected = units.find((unit) => unit.id === value)
  return (
    <Select
      name="organizational_unit_id"
      value={selected ? value : ''}
      onValueChange={(nextValue) => {
        if (nextValue !== null) onChange(nextValue)
      }}
      disabled={disabled}
    >
      <SelectTrigger id={id} className="add-teachers-select">
        <SelectValue placeholder="Selecione uma unidade">
          {(current: string | null) => {
            const unit = units.find((item) => item.id === current)
            if (!unit) return 'Selecione uma unidade'
            return unit.acronym ? `${unit.acronym} — ${unit.name}` : unit.name
          }}
        </SelectValue>
      </SelectTrigger>
      <SelectContent>
        {units.map((unit) => (
          <SelectItem key={unit.id} value={unit.id}>
            {unit.acronym ? `${unit.acronym} — ${unit.name}` : unit.name}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}

export function AddTeachersDialog({
  open,
  onOpenChange,
  units,
  unitsLoading,
  unitsError,
  onAdded,
}: AddTeachersDialogProps) {
  const [activeTab, setActiveTab] = useState('single')
  const [unitId, setUnitId] = useState('')

  const [singleName, setSingleName] = useState('')
  const [singleEmail, setSingleEmail] = useState('')
  const [singleLattes, setSingleLattes] = useState('')
  const [singleNameError, setSingleNameError] = useState(false)
  const [singleEmailError, setSingleEmailError] = useState(false)
  const [singleError, setSingleError] = useState<string | null>(null)
  const [singleSaving, setSingleSaving] = useState(false)

  const [batchFileName, setBatchFileName] = useState('')
  const [batchRows, setBatchRows] = useState<ImportedTeacherRow[]>([])
  const [batchParsing, setBatchParsing] = useState(false)
  const [batchFileError, setBatchFileError] = useState<string | null>(null)
  const [batchError, setBatchError] = useState<string | null>(null)
  const [batchSaving, setBatchSaving] = useState(false)
  const [batchProgress, setBatchProgress] = useState<{ current: number; total: number } | null>(null)
  const fileRequestId = useRef(0)

  const selectedUnitId = units.some((unit) => unit.id === unitId)
    ? unitId
    : units[0]?.id ?? ''
  const busy = singleSaving || batchSaving

  const resetDialog = () => {
    setActiveTab('single')
    setUnitId('')
    setSingleName('')
    setSingleEmail('')
    setSingleLattes('')
    setSingleNameError(false)
    setSingleEmailError(false)
    setSingleError(null)
    setSingleSaving(false)
    setBatchFileName('')
    setBatchRows([])
    setBatchParsing(false)
    setBatchFileError(null)
    setBatchError(null)
    setBatchSaving(false)
    setBatchProgress(null)
    fileRequestId.current += 1
  }

  const closeDialog = () => {
    resetDialog()
    onOpenChange(false)
  }

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen && busy) return
    if (!nextOpen) resetDialog()
    onOpenChange(nextOpen)
  }

  const handleSingleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (singleSaving) return
    const fullName = singleName.trim()
    if (!fullName) {
      setSingleNameError(true)
      setSingleError(null)
      document.getElementById('add-teacher-name')?.focus()
      return
    }
    setSingleNameError(false)
    const email = singleEmail.trim()
    if (!email || !isValidTeacherEmail(email)) {
      setSingleEmailError(true)
      setSingleError(null)
      document.getElementById('add-teacher-email')?.focus()
      return
    }
    setSingleEmailError(false)
    if (singleLattes.trim()) {
      setSingleError(
        'O cadastro de URL do Lattes ainda não está disponível na API. O docente não foi cadastrado para evitar perder esse dado.',
      )
      return
    }
    if (!selectedUnitId) {
      setSingleError('Selecione uma unidade organizacional.')
      return
    }

    setSingleSaving(true)
    setSingleError(null)
    try {
      const created = await fetchJson<RegistryProfessor>('/registry/v1/professor', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          full_name: fullName,
          email,
          organizational_unit_id: selectedUnitId,
        }),
      })
      setSingleSaving(false)
      onAdded(`${created.full_name} foi cadastrado como docente.`)
      closeDialog()
    } catch (error) {
      setSingleError(
        error instanceof ApiError
          ? error.message
          : 'Não foi possível cadastrar o docente. Tente novamente.',
      )
    } finally {
      setSingleSaving(false)
    }
  }

  const handleBatchFileChange = async (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return

    const requestId = ++fileRequestId.current
    setBatchFileName(file.name)
    setBatchRows([])
    setBatchFileError(null)
    setBatchError(null)
    setBatchProgress(null)
    setBatchParsing(true)
    try {
      const rows = await parseTeacherFile(file)
      if (requestId !== fileRequestId.current) return
      setBatchRows(rows)
    } catch (error) {
      if (requestId !== fileRequestId.current) return
      setBatchRows([])
      setBatchFileError(
        error instanceof Error
          ? error.message
          : 'Não foi possível ler o arquivo. Verifique se é um CSV ou XLSX válido.',
      )
    } finally {
      if (requestId === fileRequestId.current) setBatchParsing(false)
    }
  }

  const batchPreview = useMemo(
    () => resolveTeacherRows(batchRows, units, selectedUnitId),
    [batchRows, units, selectedUnitId],
  )
  const batchPendingRows = batchPreview.filter(
    (row) => !row.validationError && row.status !== 'success',
  )
  const batchSuccessCount = batchPreview.filter((row) => row.status === 'success').length
  const batchErrorCount = batchPreview.filter(
    (row) => row.status === 'error' || Boolean(row.validationError),
  ).length
  const batchCanSubmit =
    !batchSaving &&
    !batchParsing &&
    !unitsLoading &&
    !unitsError &&
    batchPendingRows.length > 0

  const handleBatchSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!batchCanSubmit) return

    const rowsToSubmit = [...batchPendingRows]
    setBatchSaving(true)
    setBatchError(null)
    setBatchProgress({ current: 0, total: rowsToSubmit.length })
    let successCount = 0

    for (let index = 0; index < rowsToSubmit.length; index += 1) {
      const row = rowsToSubmit[index]
      if (!row.unitId) continue
      setBatchProgress({ current: index + 1, total: rowsToSubmit.length })
      try {
        await fetchJson<RegistryProfessor>('/registry/v1/professor', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            full_name: row.fullName.trim(),
            email: row.email?.trim() ?? '',
            organizational_unit_id: row.unitId,
          }),
        })
        successCount += 1
        setBatchRows((previous) =>
          previous.map((item) =>
            item.line === row.line
              ? { ...item, status: 'success', message: 'Cadastrado' }
              : item,
          ),
        )
      } catch (error) {
        const message =
          error instanceof ApiError
            ? error.message
            : 'Não foi possível cadastrar o docente.'
        setBatchRows((previous) =>
          previous.map((item) =>
            item.line === row.line
              ? { ...item, status: 'error', message }
              : item,
          ),
        )
      }
    }

    setBatchSaving(false)
    setBatchProgress(null)
    if (successCount > 0) {
      onAdded(
        `${successCount} ${successCount === 1 ? 'docente cadastrado' : 'docentes cadastrados'} com sucesso.`,
      )
    } else {
      setBatchError('Nenhum docente do arquivo foi cadastrado. Revise os erros e tente novamente.')
    }
  }

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent className="add-teachers-dialog sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>Adicionar docente(s)</DialogTitle>
          <DialogDescription>
            Cadastre um docente manualmente ou importe vários a partir de um arquivo CSV/XLSX.
          </DialogDescription>
        </DialogHeader>

        <Tabs
          value={activeTab}
          onValueChange={(value) => {
            if (typeof value === 'string') setActiveTab(value)
          }}
        >
          <TabsList className="add-teachers-tabs-list">
            <TabsTrigger value="single" className="add-teachers-tab" disabled={busy}>
              Docente único
            </TabsTrigger>
            <TabsTrigger value="batch" className="add-teachers-tab" disabled={busy}>
              Adição em lote (CSV/XLSX)
            </TabsTrigger>
          </TabsList>

          <TabsContent value="single">
            <form className="add-teachers-form" onSubmit={handleSingleSubmit} aria-busy={singleSaving}>
              <div className="add-teachers-field">
                <label htmlFor="add-teacher-unit">
                  Unidade organizacional <span aria-hidden="true">*</span>
                </label>
                <UnitSelect
                  id="add-teacher-unit"
                  value={selectedUnitId}
                  onChange={setUnitId}
                  units={units}
                  loading={unitsLoading}
                  error={unitsError}
                  disabled={singleSaving}
                />
              </div>

              <div className="add-teachers-field">
                <label htmlFor="add-teacher-name">
                  Nome completo <span aria-hidden="true">*</span>
                </label>
                <Input
                  autoComplete="name"
                  id="add-teacher-name"
                  name="full_name"
                  required
                  className="add-teachers-input"
                  aria-invalid={singleNameError}
                  aria-describedby={singleNameError ? 'add-teacher-name-error' : undefined}
                  value={singleName}
                  onChange={(event) => {
                    setSingleName(event.target.value)
                    if (event.target.value.trim()) setSingleNameError(false)
                  }}
                  placeholder="Digite o nome completo do docente"
                  disabled={singleSaving}
                />
                {singleNameError && (
                  <p className="add-teachers-error" id="add-teacher-name-error" role="alert">
                    Informe o nome completo do docente.
                  </p>
                )}
              </div>

              <div className="add-teachers-field">
                <label htmlFor="add-teacher-email">
                  E-mail institucional <span aria-hidden="true">*</span>
                </label>
                <Input
                  autoComplete="email"
                  id="add-teacher-email"
                  name="email"
                  type="email"
                  required
                  className="add-teachers-input"
                  aria-invalid={singleEmailError}
                  aria-describedby={singleEmailError ? 'add-teacher-email-error' : undefined}
                  value={singleEmail}
                  onChange={(event) => {
                    setSingleEmail(event.target.value)
                    if (isValidTeacherEmail(event.target.value)) {
                      setSingleEmailError(false)
                    }
                    setSingleError(null)
                  }}
                  placeholder="docente@utfpr.edu.br"
                  disabled={singleSaving}
                />
                {singleEmailError && (
                  <p className="add-teachers-error" id="add-teacher-email-error" role="alert">
                    Informe um e-mail institucional válido (domínio utfpr.edu.br).
                  </p>
                )}
              </div>

              <div className="add-teachers-field">
                <label htmlFor="add-teacher-lattes">URL do Lattes (opcional)</label>
                <Input
                  autoComplete="url"
                  id="add-teacher-lattes"
                  name="lattes_url"
                  type="url"
                  className="add-teachers-input"
                  value={singleLattes}
                  onChange={(event) => {
                    setSingleLattes(event.target.value)
                    setSingleError(null)
                  }}
                  placeholder="https://lattes.cnpq.br/"
                  disabled={singleSaving}
                />
              </div>

              {singleError && (
                <p className="add-teachers-error" role="alert">{singleError}</p>
              )}

              <div className="add-teachers-actions">
                <Button
                  type="button"
                  variant="outline"
                  className="add-teachers-cancel"
                  onClick={closeDialog}
                  disabled={singleSaving}
                >
                  Cancelar
                </Button>
                <Button
                  type="submit"
                  className="add-teachers-submit"
                  disabled={
                    singleSaving ||
                    unitsLoading ||
                    !selectedUnitId ||
                    Boolean(unitsError) ||
                    singleName.trim() === '' ||
                    singleEmail.trim() === ''
                  }
                >
                  {singleSaving ? (
                    <>
                      <LoaderCircle className="animate-spin" aria-hidden="true" />
                      Adicionando...
                    </>
                  ) : (
                    'Adicionar docente'
                  )}
                </Button>
              </div>
            </form>
          </TabsContent>

          <TabsContent value="batch">
            <form className="add-teachers-form" onSubmit={handleBatchSubmit} aria-busy={batchSaving}>
              <div className="add-teachers-field">
                <label htmlFor="batch-default-unit">
                  Unidade organizacional <span aria-hidden="true">*</span>
                </label>
                <UnitSelect
                  id="batch-default-unit"
                  value={selectedUnitId}
                  onChange={setUnitId}
                  units={units}
                  loading={unitsLoading}
                  error={unitsError}
                  disabled={batchSaving}
                />
                <p className="add-teachers-hint">
                  Aplicada a todos os docentes importados do arquivo.
                </p>
              </div>

              <div className="add-teachers-field">
                <span className="add-teachers-label">Arquivo CSV ou XLSX</span>
                <div className="add-teachers-file-picker">
                  <input
                    id="add-teachers-file"
                    className="visually-hidden"
                    type="file"
                    accept=".csv,.xlsx,.xls,text/csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
                    onChange={handleBatchFileChange}
                    disabled={batchParsing || batchSaving}
                  />
                  <label
                    htmlFor="add-teachers-file"
                    className={`add-teachers-file-button${batchParsing || batchSaving ? ' add-teachers-file-button--disabled' : ''}`}
                  >
                    Selecionar arquivo
                  </label>
                  <span className="add-teachers-file-name">
                    {batchFileName || 'Nenhum arquivo selecionado'}
                  </span>
                </div>
                <p className="add-teachers-hint">
                  A primeira linha deve conter as colunas <code>nome</code> (ou <code>full_name</code>)
                  e <code>email</code> (e-mail institucional, obrigatório).
                </p>
              </div>

              {batchParsing && (
                <p className="add-teachers-hint" role="status" aria-live="polite">
                  Lendo arquivo...
                </p>
              )}
              {batchFileError && (
                <p className="add-teachers-error" role="alert">{batchFileError}</p>
              )}
              {batchError && (
                <p className="add-teachers-error" role="alert">{batchError}</p>
              )}
              {batchProgress && (
                <p className="add-teachers-hint" role="status" aria-live="polite">
                  Adicionando {batchProgress.current} de {batchProgress.total}...
                </p>
              )}
              {!batchSaving && batchRows.length > 0 && (
                <p className="add-teachers-hint" role="status" aria-live="polite">
                  {batchSuccessCount} cadastrado{batchSuccessCount === 1 ? '' : 's'}
                  {batchErrorCount > 0 ? `, ${batchErrorCount} com erro` : ''}.
                </p>
              )}

              {batchRows.length > 0 && (
                <div
                  className="add-teachers-preview"
                  role="region"
                  aria-label="Prévia dos docentes importados"
                  tabIndex={0}
                >
                  <table>
                    <thead>
                      <tr>
                        <th scope="col">Linha</th>
                        <th scope="col">Nome completo</th>
                        <th scope="col">E-mail</th>
                        <th scope="col">Situação</th>
                      </tr>
                    </thead>
                    <tbody>
                      {batchPreview.map((row) => {
                        const statusText =
                          row.status === 'success'
                            ? 'Cadastrado'
                            : row.status === 'error'
                              ? row.message || 'Erro ao cadastrar'
                              : row.validationError || 'Pronto para cadastrar'
                        const statusClass =
                          row.status === 'success'
                            ? 'add-teachers-status add-teachers-status--success'
                            : row.status === 'error' || row.validationError
                              ? 'add-teachers-status add-teachers-status--error'
                              : 'add-teachers-status'
                        return (
                          <tr key={row.line}>
                            <td>{row.line}</td>
                            <td>{row.fullName || '—'}</td>
                            <td>{row.email || '—'}</td>
                            <td><span className={statusClass}>{statusText}</span></td>
                          </tr>
                        )
                      })}
                    </tbody>
                  </table>
                </div>
              )}

              <div className="add-teachers-actions">
                <Button
                  type="button"
                  variant="outline"
                  className="add-teachers-cancel"
                  onClick={closeDialog}
                  disabled={batchSaving}
                >
                  Fechar
                </Button>
                <Button
                  type="submit"
                  className="add-teachers-submit"
                  disabled={!batchCanSubmit}
                >
                  {batchSaving ? (
                    <>
                      <LoaderCircle className="animate-spin" aria-hidden="true" />
                      Adicionando...
                    </>
                  ) : batchPendingRows.length > 0 ? (
                    `Adicionar ${batchPendingRows.length} ${batchPendingRows.length === 1 ? 'docente' : 'docentes'}`
                  ) : (
                    'Adicionar docentes'
                  )}
                </Button>
              </div>
            </form>
          </TabsContent>
        </Tabs>
      </DialogContent>
    </Dialog>
  )
}
