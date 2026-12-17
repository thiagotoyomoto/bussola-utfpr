import type { AcademicTerm, RegistryAvailability } from './types'

export type AvailabilityStatus = 'available' | 'unavailable' | 'not_informed'

/** Próximo status ao alternar a disponibilidade do docente. */
export function targetAvailabilityStatus(
  currentAvailable: boolean | null,
): 'available' | 'unavailable' {
  return currentAvailable === true ? 'unavailable' : 'available'
}

function localDateISO(date: Date): string {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

/** Registro de disponibilidade vigente hoje, se houver. */
export function findCurrentAvailability(
  availabilities: readonly RegistryAvailability[],
  today = localDateISO(new Date()),
): RegistryAvailability | null {
  return (
    availabilities.find(
      (item) =>
        item.academic_term &&
        item.academic_term.starts_on <= today &&
        today <= item.academic_term.ends_on,
    ) ?? null
  )
}

/**
 * Escolhe o período letivo de exibição: o vigente hoje ou, sem período
 * vigente, o de término mais recente (mesma regra do `/search`).
 */
export function selectCurrentAcademicTerm(
  terms: readonly AcademicTerm[],
  today = localDateISO(new Date()),
): AcademicTerm | null {
  const validTerms = terms.filter((term) => term.id && term.starts_on && term.ends_on)
  const activeTerms = validTerms.filter(
    (term) => term.starts_on <= today && today <= term.ends_on,
  )
  const sortByMostRecent = (left: AcademicTerm, right: AcademicTerm) =>
    right.ends_on.localeCompare(left.ends_on) ||
    right.starts_on.localeCompare(left.starts_on) ||
    right.name.localeCompare(left.name)
  if (activeTerms.length > 0) {
    return [...activeTerms].sort(sortByMostRecent)[0] ?? null
  }
  return [...validTerms].sort(sortByMostRecent)[0] ?? null
}
