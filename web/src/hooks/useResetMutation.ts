import { useMutation, useQueryClient } from "@tanstack/react-query";
import { resetAssets } from "../api/reset";
import { queryKeys } from "../api/queryKeys";

/**
 * Drives the reset button through TanStack Query's mutation state, mirroring
 * useImportMutation. A successful reset invalidates the Asset queries so the
 * explorer reflects the now-empty register without a manual reload.
 */
export function useResetMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: resetAssets,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: queryKeys.assets.all });
    },
  });
}
