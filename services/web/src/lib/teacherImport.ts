import type { OrganizationalUnit } from './types'

export interface ImportedTeacherRow {
  line: number
  fullName: string
  status?: 'success' | 'error'
  message?: string
}

export interface ResolvedTeacherRow extends ImportedTeacherRow {
  unitId?: string
  unitLabel?: string
  validationError?: string
}

const MAX_IMPORT_ROWS = 500

const NAME_HEADERS = new Set([
  'nome',
  'nome_completo',
  'full_name',
  'docente',
  'name',
])

function normalizeKey(value: unknown): string {
  return String(value ?? '')
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '_')
    .replace(/^_+|_+$/g, '')
}

function cellText(value: unknown): string {
  return String(value ?? '').trim()
}

export async function parseTeacherFile(file: File): Promise<ImportedTeacherRow[]> {
  const XLSX = await import('xlsx')
  const data = await file.arrayBuffer()
  let workbook: Awaited<ReturnType<typeof XLSX.read>>
  try {
    workbook = XLSX.read(data, { type: 'array', codepage: 65001 })
  } catch {
    throw new Error('Não foi possível ler o arquivo. Verifique se é um CSV ou XLSX válido.')
  }

  const sheetName = workbook.SheetNames[0]
  if (!sheetName) {
    throw new Error('O arquivo não possui nenhuma planilha.')
  }
  const sheet = workbook.Sheets[sheetName]
  if (!sheet) {
    throw new Error('A primeira planilha do arquivo está vazia.')
  }

  const matrix = XLSX.utils.sheet_to_json<unknown[]>(sheet, {
    header: 1,
    defval: '',
    raw: false,
    blankrows: false,
  })

  const headerIndex = matrix.findIndex((row) =>
    row.some((cell) => cellText(cell) !== ''),
  )
  if (headerIndex === -1) {
    throw new Error('O arquivo está vazio.')
  }

  const headers = (matrix[headerIndex] ?? []).map((cell) => normalizeKey(cell))
  const nameIndex = headers.findIndex((header) => NAME_HEADERS.has(header))
  if (nameIndex === -1) {
    throw new Error(
      'A primeira linha deve conter uma coluna de nome, como "nome" ou "full_name".',
    )
  }
  const rows: ImportedTeacherRow[] = []
  for (let index = headerIndex + 1; index < matrix.length; index += 1) {
    const row = matrix[index] ?? []
    if (!row.some((cell) => cellText(cell) !== '')) continue
    const fullName = cellText(row[nameIndex])
    rows.push({ line: index + 1, fullName })
    if (rows.length > MAX_IMPORT_ROWS) {
      throw new Error(`O arquivo pode conter no máximo ${MAX_IMPORT_ROWS} docentes por lote.`)
    }
  }

  if (rows.length === 0) {
    throw new Error('Nenhum docente encontrado no arquivo.')
  }
  return rows
}

export function resolveTeacherRows(
  rows: ImportedTeacherRow[],
  units: OrganizationalUnit[],
  defaultUnitId: string,
): ResolvedTeacherRow[] {
  const unit = units.find((item) => item.id === defaultUnitId)
  return rows.map((row) => {
    const fullName = row.fullName.trim()
    if (!fullName) {
      return { ...row, validationError: 'Nome completo não informado.' }
    }
    if (!unit) {
      return { ...row, validationError: 'Selecione uma unidade organizacional.' }
    }
    return {
      ...row,
      unitId: unit.id,
      unitLabel: unit.acronym ? `${unit.acronym} — ${unit.name}` : unit.name,
    }
  })
}
