import { createColumnHelper } from "@tanstack/react-table"
import { Eye, LoaderCircle, Trash2 } from "lucide-react"
import type { NavigateToPage } from "../../types"
import type { SearchListProfessor } from "../../lib/types"
import { Button } from "../../components/ui/button"
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "../../components/ui/tooltip"
import type { DataTableFeatures } from "../../components/data-table-features"

const columnHelper = createColumnHelper<DataTableFeatures, SearchListProfessor>()

interface CreateTeacherColumnsOptions {
  onNavigate: NavigateToPage
  onRemove: (professor: SearchListProfessor) => void
  removingProfessorId: string | null
}

export function createTeacherColumns({
  onNavigate,
  onRemove,
  removingProfessorId,
}: CreateTeacherColumnsOptions) {
  return columnHelper.columns([
    columnHelper.accessor("name", {
      header: "Nome completo",
      cell: ({ getValue }) => (
        <span className="font-semibold text-foreground">{getValue()}</span>
      ),
    }),
    columnHelper.accessor(
      (professor) =>
        professor.themes?.filter((theme) => theme.active !== false).length ?? 0,
      {
        id: "activeTopics",
        header: "Temas ofertados",
      },
    ),
    columnHelper.accessor("available", {
      header: "Disponibilidade",
      cell: ({ getValue }) => {
        const available = getValue() === true
        const unavailable = getValue() === false
        return (
          <span
            className={`vacancy-badge${unavailable ? " vacancy-badge--muted" : ""}`}
          >
            {available ? "Sim" : unavailable ? "Não" : "Não informado"}
          </span>
        )
      },
    }),
    columnHelper.display({
      id: "lastUpdate",
      header: "Última atualização",
      cell: () => <span aria-label="Data não fornecida pela API">—</span>,
    }),
    columnHelper.display({
      id: "actions",
      header: "Ações",
      cell: ({ row }) => {
        const isRemoving = removingProfessorId === row.original.id
        return (
          <div className="flex flex-wrap items-center justify-end gap-2">
            <Tooltip>
              <TooltipTrigger
                render={
                  <Button
                    type="button"
                    variant="outline"
                    size="icon-sm"
                    aria-label={`Ver perfil de ${row.original.name}`}
                    onClick={() =>
                      onNavigate("perfil-docente", {
                        teacherId: row.original.id,
                      })
                    }
                  />
                }
              >
                <Eye aria-hidden="true" />
              </TooltipTrigger>
              <TooltipContent>Ver perfil do docente</TooltipContent>
            </Tooltip>
            <Tooltip>
              <TooltipTrigger
                render={
                  <Button
                    type="button"
                    variant="destructive"
                    size="icon-sm"
                    aria-label={`Remover ${row.original.name}`}
                    disabled={removingProfessorId !== null}
                    onClick={() => onRemove(row.original)}
                  />
                }
              >
                {isRemoving ? (
                  <LoaderCircle
                    className="animate-spin"
                    aria-hidden="true"
                  />
                ) : (
                  <Trash2 aria-hidden="true" />
                )}
              </TooltipTrigger>
              <TooltipContent>
                {isRemoving ? "Removendo docente..." : "Remover docente"}
              </TooltipContent>
            </Tooltip>
          </div>
        )
      },
    }),
  ])
}
