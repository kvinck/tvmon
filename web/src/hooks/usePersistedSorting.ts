import { useLocalStorage } from "@mantine/hooks";
import { SortingState } from "@tanstack/react-table";

/** Table sorting that survives page reloads, stored per table in localStorage. */
export function usePersistedSorting(table: string, defaultValue: SortingState) {
  return useLocalStorage<SortingState>({
    key: `tvmon-sort-${table}`,
    defaultValue,
    getInitialValueInEffect: false,
  });
}
