import { useEffect, useState } from "react";

/**
 * Returns `value`, delayed by `delayMs` of no further changes — the
 * standard debounce-a-controlled-input pattern
 * (.claude/skills/react-patterns's "Custom hook for debounced search").
 * Generic and search-agnostic on purpose: useAssetSearch is its only caller
 * today, but nothing here is specific to Assets.
 *
 * Each call resets the pending timeout via the effect's cleanup, so only
 * the value from the last call in any delayMs window is ever committed —
 * exactly what keystroke-driven search needs to avoid firing a request per
 * character (ticket 11: "Debounce input so every keystroke is not a
 * request").
 */
export function useDebouncedValue<T>(value: T, delayMs: number): T {
  const [debounced, setDebounced] = useState(value);

  useEffect(() => {
    const timeoutId = setTimeout(() => setDebounced(value), delayMs);
    return () => clearTimeout(timeoutId);
  }, [value, delayMs]);

  return debounced;
}
