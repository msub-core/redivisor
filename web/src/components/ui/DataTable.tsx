import type { ReactNode } from 'react';

import { cn } from '@/lib/cn';

export interface Column<T> {
  key: string;
  header: ReactNode;
  /** Cell renderer. Receives the row + the row index. */
  cell: (row: T, index: number) => ReactNode;
  /** Tailwind width utility, e.g. "w-24" or "w-1/3". */
  width?: string;
  align?: 'left' | 'right' | 'center';
}

interface DataTableProps<T> {
  columns: Column<T>[];
  rows: T[];
  /** Stable React key per row. */
  rowKey: (row: T, index: number) => string | number;
  /** Optional row click handler — when set, rows become focusable. */
  onRowClick?: (row: T) => void;
  /** Rendered when rows is empty. */
  empty?: ReactNode;
  className?: string;
}

const alignClass = {
  left: 'text-left',
  right: 'text-right',
  center: 'text-center',
};

// DataTable is a thin generic table that handles the chrome — hairline
// rows, uppercase column headers, hover highlight — without trying to
// be a data-grid. Callers control rendering of every cell via Column.cell.
export function DataTable<T>({
  columns,
  rows,
  rowKey,
  onRowClick,
  empty,
  className,
}: DataTableProps<T>) {
  if (rows.length === 0 && empty) {
    return <>{empty}</>;
  }

  return (
    <table className={cn('w-full border-collapse text-sm', className)}>
      <thead>
        <tr>
          {columns.map((col) => (
            <th
              key={col.key}
              scope="col"
              className={cn(
                'border-b border-[var(--color-border)] px-5 py-2.5 ' +
                  'text-[10px] font-medium tracking-wider text-[var(--color-fg-faint)] uppercase',
                col.width,
                alignClass[col.align ?? 'left'],
              )}
            >
              {col.header}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {rows.map((row, i) => (
          <tr
            key={rowKey(row, i)}
            onClick={onRowClick ? () => onRowClick(row) : undefined}
            className={cn(
              'border-b border-[var(--color-border)] last:border-b-0',
              onRowClick && 'cursor-pointer hover:bg-[var(--color-muted)]',
            )}
          >
            {columns.map((col) => (
              <td
                key={col.key}
                className={cn(
                  'px-5 py-2.5',
                  col.width,
                  alignClass[col.align ?? 'left'],
                )}
              >
                {col.cell(row, i)}
              </td>
            ))}
          </tr>
        ))}
      </tbody>
    </table>
  );
}
