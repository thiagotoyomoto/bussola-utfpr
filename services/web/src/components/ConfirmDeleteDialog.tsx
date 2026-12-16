import { useId, useState } from "react"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "./ui/alert-dialog"
import { Input } from "./ui/input"

const CONFIRMATION_WORD = "deletar"

interface ConfirmDeleteDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  professorName: string
  loading?: boolean
  onConfirm: () => void
}

export function ConfirmDeleteDialog({
  open,
  onOpenChange,
  professorName,
  loading = false,
  onConfirm,
}: ConfirmDeleteDialogProps) {
  const inputId = useId()
  const [confirmation, setConfirmation] = useState("")
  const canConfirm = confirmation.trim() === CONFIRMATION_WORD

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen && loading) return
    if (!nextOpen) setConfirmation("")
    onOpenChange(nextOpen)
  }

  const handleConfirm = () => {
    if (!canConfirm || loading) return
    setConfirmation("")
    onConfirm()
  }

  return (
    <AlertDialog open={open} onOpenChange={handleOpenChange}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Deletar docente?</AlertDialogTitle>
          <AlertDialogDescription>
            Tem certeza que deseja deletar <strong>{professorName}</strong>? Essa
            ação não pode ser desfeita. Para confirmar, digite{" "}
            <code className="rounded bg-muted px-1 py-0.5 font-semibold text-foreground">
              {CONFIRMATION_WORD}
            </code>{" "}
            abaixo.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <div className="grid gap-1.5">
          <label
            htmlFor={inputId}
            className="text-sm font-medium text-foreground"
          >
            Digite “{CONFIRMATION_WORD}” para confirmar
          </label>
          <Input
            id={inputId}
            value={confirmation}
            onChange={(event) => setConfirmation(event.target.value)}
            autoComplete="off"
            autoFocus
            disabled={loading}
            placeholder={CONFIRMATION_WORD}
          />
        </div>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={loading}>Cancelar</AlertDialogCancel>
          <AlertDialogAction
            type="button"
            variant="destructive"
            disabled={!canConfirm || loading}
            onClick={handleConfirm}
          >
            {loading ? "Deletando..." : "Deletar"}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
