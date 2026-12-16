import { useId } from "react"
import {
  useTable,
  type ColumnDef,
  type PaginationState,
  type ReactTable,
  type RowData,
  type Updater,
} from "@tanstack/react-table"
import {
  ChevronLeft,
  ChevronRight,
  ChevronsLeft,
  ChevronsRight,
} from "lucide-react"
import { Button } from "../../components/ui/button"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../../components/ui/select"
import { Skeleton } from "../../components/ui/skeleton"
import {
  Table,
  TableBody,
  TableCaption,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "../../components/ui/table"
import { features, type DataTableFeatures } from "./data-table-features"

const DEFAULT_PAGE_SIZE_OPTIONS = [10, 20, 25]

export interface ServerPaginationProps {
  /** Página atual (1-based). */
  page: number
  pageSize: number
  total: number
  onPageChange: (page: number) => void
  onPageSizeChange: (pageSize: number) => void
}

interface DataTableProps<TData extends RowData> {
  columns: ColumnDef<DataTableFeatures, TData>[]
  data: TData[]
  caption?: string
  emptyMessage?: string
  pageSizeOptions?: number[]
  loading?: boolean
  /** Quando informado, a paginação é controlada pelo servidor. */
  serverPagination?: ServerPaginationProps
}

function TableCellSkeleton({ columnId }: { columnId: string }) {
  if (columnId === "actions") {
    return (
      <div className="flex items-center justify-end gap-2">
        <Skeleton className="size-7 rounded-[min(var(--radius-md),12px)]" />
        <Skeleton className="size-7 rounded-[min(var(--radius-md),12px)]" />
      </div>
    )
  }
  if (columnId === "available") {
    return <Skeleton className="h-[2.125rem] w-16 rounded-full" />
  }
  if (columnId === "activeTopics") {
    return <Skeleton className="h-4 w-8" />
  }
  if (columnId === "lastUpdate") {
    return <Skeleton className="h-4 w-6" />
  }
  return <Skeleton className="h-4 w-full max-w-40" />
}

interface DataTablePaginationProps<TData extends RowData> {
  table: ReactTable<DataTableFeatures, TData>
  pageSizeOptions: number[]
}

function DataTablePagination<TData extends RowData>({
  table,
  pageSizeOptions,
}: DataTablePaginationProps<TData>) {
  const pageSizeSelectId = useId()
  const { pageIndex, pageSize } = table.state.pagination
  const pageCount = Math.max(1, table.getPageCount())
  const rowCount = table.getRowCount()
  const firstRow = rowCount === 0 ? 0 : pageIndex * pageSize + 1
  const lastRow = Math.min(rowCount, (pageIndex + 1) * pageSize)

  return (
    <nav
      aria-label="Paginação de docentes"
      className="flex flex-col gap-3 px-1 py-3 sm:flex-row sm:items-center sm:justify-between"
    >
      <p className="text-sm text-muted-foreground" aria-live="polite">
        {rowCount === 0
          ? "Nenhum docente para exibir."
          : `Mostrando ${firstRow}–${lastRow} de ${rowCount} ${rowCount === 1 ? "docente" : "docentes"}.`}
      </p>
      <div className="flex flex-wrap items-center gap-4 sm:gap-6">
        <div className="flex items-center gap-2">
          <label
            htmlFor={pageSizeSelectId}
            className="text-sm font-medium whitespace-nowrap"
          >
            Itens por página
          </label>
          <Select
            value={String(pageSize)}
            onValueChange={(value) => {
              if (value) table.setPageSize(Number(value))
            }}
          >
            <SelectTrigger
              id={pageSizeSelectId}
              className="h-8 w-[4.5rem]"
              aria-label="Itens por página"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent side="top">
              {pageSizeOptions.map((option) => (
                <SelectItem key={option} value={String(option)}>
                  {option}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <p className="text-sm font-medium whitespace-nowrap">
          Página {pageIndex + 1} de {pageCount}
        </p>
        <div className="flex items-center gap-1.5">
          <Button
            type="button"
            variant="outline"
            size="icon-sm"
            aria-label="Primeira página"
            onClick={() => table.setPageIndex(0)}
            disabled={!table.getCanPreviousPage()}
          >
            <ChevronsLeft />
          </Button>
          <Button
            type="button"
            variant="outline"
            size="icon-sm"
            aria-label="Página anterior"
            onClick={() => table.previousPage()}
            disabled={!table.getCanPreviousPage()}
          >
            <ChevronLeft />
          </Button>
          <Button
            type="button"
            variant="outline"
            size="icon-sm"
            aria-label="Próxima página"
            onClick={() => table.nextPage()}
            disabled={!table.getCanNextPage()}
          >
            <ChevronRight />
          </Button>
          <Button
            type="button"
            variant="outline"
            size="icon-sm"
            aria-label="Última página"
            onClick={() => table.setPageIndex(pageCount - 1)}
            disabled={!table.getCanNextPage()}
          >
            <ChevronsRight />
          </Button>
        </div>
      </div>
    </nav>
  )
}

export function DataTable<TData extends RowData>({
  columns,
  data,
  caption,
  emptyMessage = "Nenhum resultado encontrado.",
  pageSizeOptions = DEFAULT_PAGE_SIZE_OPTIONS,
  loading = false,
  serverPagination,
}: DataTableProps<TData>) {
  const serverPaginationState: PaginationState | undefined = serverPagination
    ? {
        pageIndex: Math.max(0, serverPagination.page - 1),
        pageSize: Math.max(1, serverPagination.pageSize),
      }
    : undefined
  const table = useTable({
    features,
    data,
    columns,
    ...(serverPagination && serverPaginationState
      ? {
          manualPagination: true,
          rowCount: serverPagination.total,
          pageCount: Math.max(
            1,
            Math.ceil(serverPagination.total / serverPaginationState.pageSize),
          ),
          state: { pagination: serverPaginationState },
          onPaginationChange: (updater: Updater<PaginationState>) => {
            const current = serverPaginationState
            const next = typeof updater === "function" ? updater(current) : updater
            if (next.pageSize !== current.pageSize) {
              serverPagination.onPageSizeChange(next.pageSize)
              return
            }
            if (next.pageIndex !== current.pageIndex) {
              serverPagination.onPageChange(next.pageIndex + 1)
            }
          },
        }
      : {}),
  })
  const skeletonRowCount = loading
    ? serverPaginationState?.pageSize ?? table.state.pagination.pageSize
    : 0

  return (
    <div
      className="teacher-data-table mt-6 rounded-md border border-[#321e4b] bg-white"
      role="region"
      aria-label="Docentes, temas ofertados e disponibilidade"
      aria-busy={loading}
      tabIndex={0}
    >
      <Table>
        {caption && <TableCaption className="sr-only">{caption}</TableCaption>}
        <TableHeader>
          {table.getHeaderGroups().map((headerGroup) => (
            <TableRow
              key={headerGroup.id}
              className="border-[#321e4b] hover:bg-transparent"
            >
              {headerGroup.headers.map((header) => (
                <TableHead
                  key={header.id}
                  className={
                    header.column.id === "actions"
                      ? "px-4 py-3 text-right font-bold text-[#321e4b]"
                      : "px-4 py-3 font-bold text-[#321e4b]"
                  }
                >
                  {header.isPlaceholder ? null : (
                    <table.FlexRender header={header} />
                  )}
                </TableHead>
              ))}
            </TableRow>
          ))}
        </TableHeader>
        <TableBody>
          {loading ? (
            Array.from({ length: skeletonRowCount }, (_, rowIndex) => (
              <TableRow
                key={`skeleton-row-${rowIndex}`}
                className="hover:bg-transparent"
              >
                {table.getVisibleLeafColumns().map((column) => (
                  <TableCell
                    key={`skeleton-${rowIndex}-${column.id}`}
                    className={
                      column.id === "actions"
                        ? "px-4 py-3 text-right"
                        : "px-4 py-3 whitespace-normal"
                    }
                  >
                    <TableCellSkeleton columnId={column.id} />
                  </TableCell>
                ))}
              </TableRow>
            ))
          ) : table.getRowModel().rows.length ? (
            table.getRowModel().rows.map((row) => (
              <TableRow key={row.id}>
                {row.getVisibleCells().map((cell) => (
                  <TableCell
                    key={cell.id}
                    className={
                      cell.column.id === "actions"
                        ? "px-4 py-3 text-right"
                        : "px-4 py-3 whitespace-normal"
                    }
                  >
                    <table.FlexRender cell={cell} />
                  </TableCell>
                ))}
              </TableRow>
            ))
          ) : (
            <TableRow>
              <TableCell
                colSpan={columns.length}
                className="h-24 px-4 text-center text-muted-foreground whitespace-normal"
              >
                {emptyMessage}
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>
      <div className="border-t border-[#d5d0dc]">
        {loading ? (
          <div className="flex flex-col gap-3 px-1 py-3 sm:flex-row sm:items-center sm:justify-between">
            <Skeleton className="h-4 w-48" />
            <Skeleton className="h-8 w-64" />
          </div>
        ) : (
          <DataTablePagination
            table={table}
            pageSizeOptions={pageSizeOptions}
          />
        )}
      </div>
    </div>
  )
}
