import { useMutation, useQueryClient } from "@tanstack/react-query";
import { uploadImport } from "../api/imports";
import { queryKeys } from "../api/queryKeys";

/**
 * Drives the upload workflow through TanStack Query's mutation state
 * (isPending/isError/data) rather than tracking it by hand — this is what
 * "progress is visible while the request is in flight" renders from (see
 * ImportForm). A completed Import invalidates the Asset queries so the
 * explorer (tickets 09+) reflects new data without a manual reload.
 */
export function useImportMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: uploadImport,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: queryKeys.assets.all });
    },
  });
}
