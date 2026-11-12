import { Group, Table, TableTrProps, UnstyledButton } from "@mantine/core";
import { IconChevronDown, IconChevronUp, IconSelector } from "@tabler/icons-react";
import { flexRender, Header, Row, RowData, Table as TanStackTable } from "@tanstack/react-table";
import { ReactNode } from "react";

declare module "@tanstack/react-table" {
  // TanStack requires these exact type parameters for module augmentation.
  // eslint-disable-next-line @typescript-eslint/no-unused-vars
  interface ColumnMeta<TData extends RowData, TValue> {
    /** Right-aligns numeric columns so digits line up. */
    numeric?: boolean;
  }
}

interface DataTableProps<TData> {
  table: TanStackTable<TData>;
  /** Width below which the table scrolls horizontally instead of squeezing. */
  minWidth?: number;
  rowProps?: (row: Row<TData>) => TableTrProps;
  /** Shown as a single full-width row when there are no rows. */
  emptyMessage?: ReactNode;
}

function SortableHeader<TData>({ header }: { header: Header<TData, unknown> }) {
  const label = flexRender(header.column.columnDef.header, header.getContext());
  if (!header.column.getCanSort()) return label;
  const sorted = header.column.getIsSorted();
  let Icon = IconSelector;
  if (sorted === "asc") Icon = IconChevronUp;
  if (sorted === "desc") Icon = IconChevronDown;
  return (
    <UnstyledButton onClick={header.column.getToggleSortingHandler()} fw={600} fz="sm">
      <Group gap={4} wrap="nowrap" justify={header.column.columnDef.meta?.numeric ? "flex-end" : "flex-start"}>
        {label}
        <Icon size={14} stroke={1.5} opacity={sorted ? 1 : 0.5} aria-hidden />
      </Group>
    </UnstyledButton>
  );
}

/** Mantine presentation for a TanStack table, with clickable sort headers. */
export default function DataTable<TData>({ table, minWidth = 0, rowProps, emptyMessage }: DataTableProps<TData>) {
  const rows = table.getRowModel().rows;
  return (
    <Table.ScrollContainer minWidth={minWidth}>
      <Table highlightOnHover verticalSpacing="xs">
        <Table.Thead>
          {table.getHeaderGroups().map((group) => (
            <Table.Tr key={group.id}>
              {group.headers.map((header) => {
                const sorted = header.column.getIsSorted();
                let ariaSort: "ascending" | "descending" | undefined;
                if (sorted === "asc") ariaSort = "ascending";
                if (sorted === "desc") ariaSort = "descending";
                return (
                  <Table.Th
                    key={header.id}
                    aria-sort={ariaSort}
                    ta={header.column.columnDef.meta?.numeric ? "right" : undefined}
                  >
                    {header.isPlaceholder ? null : <SortableHeader header={header} />}
                  </Table.Th>
                );
              })}
            </Table.Tr>
          ))}
        </Table.Thead>
        <Table.Tbody>
          {emptyMessage !== undefined && rows.length === 0 ?
            <Table.Tr>
              <Table.Td colSpan={table.getVisibleLeafColumns().length} c="dimmed">
                {emptyMessage}
              </Table.Td>
            </Table.Tr>
          : rows.map((row) => (
              <Table.Tr key={row.id} {...rowProps?.(row)}>
                {row.getVisibleCells().map((cell) => (
                  <Table.Td key={cell.id} ta={cell.column.columnDef.meta?.numeric ? "right" : undefined}>
                    {flexRender(cell.column.columnDef.cell, cell.getContext())}
                  </Table.Td>
                ))}
              </Table.Tr>
            ))
          }
        </Table.Tbody>
      </Table>
    </Table.ScrollContainer>
  );
}
