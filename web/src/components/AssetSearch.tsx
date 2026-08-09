import { useId, useState } from "react";
import { useAssetSearch } from "../hooks/useAssetSearch";
import { useDebouncedValue } from "../hooks/useDebouncedValue";
import { ALL_ASSET_TYPES } from "../api/assets";
import { StatusBadge } from "./StatusBadge";
import { formatAssetType } from "../lib/assetLabels";

/**
 * Search (ticket 11): find an Asset by a fragment of its Asset ID or Asset
 * Name without knowing where it sits in the hierarchy.
 *
 * The matching happens on the server, never here. Under lazy loading the
 * client only holds the branches the user has already expanded, so a
 * client-side filter would silently search a fraction of the register and
 * report "no matches" for Assets that exist — the failure would look like
 * an empty result rather than a bug.
 *
 * Selecting a result calls the same onSelectAsset the tree calls, so the
 * details panel updates identically whether an Asset was reached by walking
 * the tree or by searching for it. Making the tree itself expand to reveal
 * the result is ticket 12's job, not this component's.
 */
const DEBOUNCE_MS = 250;

export interface AssetSearchProps {
  onSelectAsset: (assetId: string) => void;
  selectedId: string | null;
}

export function AssetSearch({ onSelectAsset, selectedId }: AssetSearchProps) {
  const [query, setQuery] = useState("");
  const [assetType, setAssetType] = useState("");
  const debouncedQuery = useDebouncedValue(query, DEBOUNCE_MS);
  const searchQuery = useAssetSearch(debouncedQuery, assetType);

  const queryId = useId();
  const typeId = useId();
  const hasQuery = debouncedQuery.trim().length > 0;

  return (
    <search className="asset-search">
      <div className="asset-search__controls">
        <label htmlFor={queryId}>Search Assets</label>
        <input
          id={queryId}
          type="search"
          value={query}
          placeholder="Asset ID or name"
          onChange={(event) => setQuery(event.target.value)}
        />

        <label htmlFor={typeId}>Asset Type</label>
        <select
          id={typeId}
          value={assetType}
          onChange={(event) => setAssetType(event.target.value)}
        >
          <option value="">Any</option>
          {ALL_ASSET_TYPES.map((type) => (
            <option key={type} value={type}>
              {formatAssetType(type)}
            </option>
          ))}
        </select>
      </div>

      <SearchResults
        hasQuery={hasQuery}
        isPending={searchQuery.isPending}
        isError={searchQuery.isError}
        results={searchQuery.data}
        selectedId={selectedId}
        onSelectAsset={onSelectAsset}
        onRetry={() => searchQuery.refetch()}
      />
    </search>
  );
}

interface SearchResultsProps {
  hasQuery: boolean;
  isPending: boolean;
  isError: boolean;
  results?: { assetId: string; assetType: string; assetName: string; operationalStatus: string }[];
  selectedId: string | null;
  onSelectAsset: (assetId: string) => void;
  onRetry: () => void;
}

function SearchResults({
  hasQuery,
  isPending,
  isError,
  results,
  selectedId,
  onSelectAsset,
  onRetry,
}: SearchResultsProps) {
  // Nothing typed yet is not an empty result — saying "no Assets match"
  // before the user has searched for anything would be false.
  if (!hasQuery) {
    return null;
  }

  if (isError) {
    return (
      <div className="asset-search__status asset-search__status--error" role="alert">
        <p>Search failed. The API may be unreachable.</p>
        <button type="button" onClick={onRetry}>
          Retry
        </button>
      </div>
    );
  }

  if (isPending) {
    return (
      <p className="asset-search__status" role="status">
        Searching…
      </p>
    );
  }

  // An empty result and a failure are different facts and must not look the
  // same: one means "this Asset is not in the register", the other means
  // "we could not find out".
  if (!results || results.length === 0) {
    return (
      <p className="asset-search__status" role="status">
        No Assets match that search.
      </p>
    );
  }

  return (
    <ul className="asset-search__results" aria-label="Search results">
      {results.map((result) => (
        <li key={result.assetId}>
          <button
            type="button"
            aria-current={result.assetId === selectedId ? "true" : undefined}
            onClick={() => onSelectAsset(result.assetId)}
          >
            <span className="asset-search__name">{result.assetName}</span>
            <span className="asset-search__meta">{result.assetId}</span>
            <StatusBadge status={result.operationalStatus} />
          </button>
        </li>
      ))}
    </ul>
  );
}
