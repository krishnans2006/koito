import ItemStatusLabels from "../primitives/ItemStatusLabels";
import { useDeferredValue, useEffect, useState } from "react";
import { Modal } from "./Modal";
import {
  search,
  unmapItem,
  type SearchResponse,
  type ItemMapping,
  type ItemType,
} from "api/api";
import SearchResults from "./SearchModal/SearchResults";
import type {
  MergeFunc,
  MergeSearchCleanerFunc,
} from "~/routes/MediaItems/MediaLayout";
import { Link, useNavigate } from "react-router";
import SubHeader from "../primitives/SubHeader";
import { AsyncButton } from "../AsyncButton";
import CreatePrimaryItemForm from "./CreatePrimaryItemForm";
import MappingImpactSummary, { mappingGroupSuffix, useMappingPreview } from "./MappingImpactSummary";

interface Props {
  onClose: () => void;
  onSuccess?: () => void;
  mappings?: ItemMapping[];
  mapFromCurrent?: boolean;
  type: "Artist" | "Album" | "Track";
  currentId: number;
  currentTitle: string;
  mergeFunc: MergeFunc;
  mergeCleanerFunc: MergeSearchCleanerFunc;
}

export default function MergeModal(props: Props) {
  const [query, setQuery] = useState(props.currentTitle);
  const [data, setData] = useState<SearchResponse>();
  const deferredQuery = useDeferredValue(query);
  const [mergeTarget, setMergeTarget] = useState<{ title: string; id: number }>(
    { title: "", id: 0 },
  );
  const [mergeOrderReversed, setMergeOrderReversed] = useState(false);
  const [replaceImage, setReplaceImage] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | undefined>();
  const [creatingPrimary, setCreatingPrimary] = useState(false);
  const navigate = useNavigate();
  const isMapping = props.mappings !== undefined;
  const type = props.type.toLowerCase() as ItemType;
  const action = isMapping ? "Map" : "Merge";
  const primary = props.mappings?.[0];
  const canCreatePrimary = isMapping && (type === "artist" ||
    !props.mappings?.some((mapping) => mapping.item_id === props.currentId));

  const toggleSelect = ({ title, id }: { title: string; id: number }) => {
    setMergeTarget({ title, id });
    setError(undefined);
  };

  const current = { id: props.currentId, title: props.currentTitle };
  const fromCurrent = props.mapFromCurrent || mergeOrderReversed;
  const from = fromCurrent ? current : mergeTarget;
  const to = fromCurrent ? mergeTarget : current;
  const showPreview = isMapping && mergeTarget.id !== 0 && !creatingPrimary;
  const preview = useMappingPreview(type, from.id, showPreview ? { primary_id: to.id } : undefined);

  const runAction = async (
    request: () => Promise<Response>,
    destination?: number,
  ) => {
    setError(undefined);
    setLoading(true);
    try {
      const response = await request();
      if (!response.ok) {
        const { error } = await response.json();
        throw new Error(error);
      }
      if (props.onSuccess) {
        props.onSuccess();
      } else if (destination && destination !== props.currentId) {
        const path = `/${type}/${destination}`;
        if (isMapping) {
          window.location.assign(path);
        } else {
          navigate(path);
          props.onClose();
        }
      } else {
        window.location.reload();
      }
    } catch (error) {
      setError(error instanceof Error ? error.message : "Request failed");
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (!deferredQuery) {
      setData(undefined);
      return;
    }
    let cancelled = false;
    search(deferredQuery, type)
      .then((results) => {
        if (!cancelled) setData(props.mergeCleanerFunc(results, props.currentId));
      })
      .catch(() => {
        if (!cancelled) setData(undefined);
      });
    return () => {
      cancelled = true;
    };
  }, [deferredQuery, type, props.currentId, props.mergeCleanerFunc]);

  if (creatingPrimary) {
    return (
      <Modal isOpen onClose={props.onClose}>
        <SubHeader>{type === "artist" ? "Create or map primary artists" : `Create primary ${type}`}</SubHeader>
        <CreatePrimaryItemForm
          type={type}
          sourceId={props.currentId}
          title={props.currentTitle}
          onCancel={() => setCreatingPrimary(false)}
          onClose={props.onClose}
          onSuccess={props.onSuccess}
        />
      </Modal>
    );
  }

  return (
    <Modal isOpen onClose={props.onClose}>
      <SubHeader>
        {props.mapFromCurrent ? `Map ${props.currentTitle}` : `${action} ${props.type}s`}
      </SubHeader>
      {isMapping && (
        <p className="mb-4">
          {type === "artist"
            ? "Apply artist credits to past and future plays. Use Unmap to remove a credit mapping."
            : `Group past and future plays under the primary ${type}. Use Unmap to remove an individual mapping.`}
        </p>
      )}
      <div className="flex flex-col items-center">
        <input
          type="text"
          autoFocus
          value={query}
          placeholder={`Search for a ${type}`}
          className="w-full mx-auto fg bg rounded p-2"
          onFocus={(e) => e.target.select()}
          onChange={(e) => setQuery(e.target.value)}
        />
        <SearchResults
          selectorMode
          data={data}
          onSelect={toggleSelect}
        />
        {mergeTarget.id !== 0 ? (
          <div className="flex flex-col items-center">
            <p className="mt-5 mb-5" aria-live={isMapping ? "polite" : undefined}>
              <strong>
                <Link
                  className="underline"
                  to={`/${type}/${from.id}`}
                  onClick={props.onClose}
                >
                  {from.title}
                </Link>
              </strong>
              {isMapping && mappingGroupSuffix(type, preview.data?.source_count)}
              {" "}will be {isMapping ? "mapped to" : "merged into"}{" "}
              <strong>
                <Link
                  className="underline"
                  to={`/${type}/${to.id}`}
                  onClick={props.onClose}
                >
                  {to.title}
                </Link>
              </strong>
            </p>
            {showPreview && (
              <div className="mb-4 self-stretch">
                <MappingImpactSummary preview={preview} onClose={props.onClose} />
              </div>
            )}
            <AsyncButton
              onClick={() =>
                runAction(() => props.mergeFunc(from.id, to.id, replaceImage), to.id)
              }
              loading={loading}
              disabled={showPreview && (preview.isFetching || !preview.isSuccess)}
            >
              {isMapping ? `Map ${props.type}s` : "Merge Items"}
            </AsyncButton>
            {!props.mapFromCurrent && (
              <div className="flex items-center gap-2 mt-3">
                <input
                  type="checkbox"
                  id="reverse-merge-order"
                  checked={mergeOrderReversed}
                  onChange={() => setMergeOrderReversed(!mergeOrderReversed)}
                />
                <label htmlFor="reverse-merge-order">
                  {isMapping ? `Map this ${type} to the selected ${type}` : "Reverse merge order"}
                </label>
              </div>
            )}
            {!isMapping && type !== "track" && (
              <div className="flex items-center gap-2 mt-3">
                <input
                  type="checkbox"
                  id="replace-image"
                  checked={replaceImage}
                  onChange={() => setReplaceImage(!replaceImage)}
                />
                <label htmlFor="replace-image">Replace image</label>
              </div>
            )}
          </div>
        ) : null}
      </div>
      {canCreatePrimary && (
        <button
          type="button"
          className="mt-4 underline"
          disabled={loading}
          onClick={() => setCreatingPrimary(true)}
        >
          {type === "artist" ? "Create or map primary artists" : `Create primary ${type}`}
        </button>
      )}
      {primary && (
        <div className="mt-5">
          {type === "artist" ? <SubHeader>Artist mappings</SubHeader> : (
            <SubHeader>
              {props.type}s mapped to{" "}
              <Link
                className="underline"
                to={`/${type}/${primary.primary_id}`}
                onClick={props.onClose}
              >
                {primary.primary_title}
                <ItemStatusLabels status={primary.primary_status} />
              </Link>
            </SubHeader>
          )}
          <ul className="space-y-2">
            {props.mappings?.map((mapping) => (
              <li
                key={`${mapping.item_id}-${mapping.primary_id}`}
                className="flex flex-wrap items-center justify-between gap-2"
              >
                <span>
                  <Link
                    className="underline"
                    to={`/${type}/${mapping.item_id}`}
                    onClick={props.onClose}
                  >
                    {mapping.item_title}
                    <ItemStatusLabels status={mapping.item_status} />
                  </Link>
                  {type === "artist" && (
                    <>
                      {" → "}
                      <Link className="underline" to={`/artist/${mapping.primary_id}`} onClick={props.onClose}>
                        {mapping.primary_title}
                        <ItemStatusLabels status={mapping.primary_status} />
                      </Link>
                    </>
                  )}
                </span>
                <button
                  type="button"
                  className="fg bg rounded p-2 hover:underline"
                  disabled={loading}
                  aria-label={`Unmap ${mapping.item_title} from ${mapping.primary_title}`}
                  onClick={() =>
                    runAction(() =>
                      unmapItem(type, mapping.item_id, mapping.primary_id)
                    )
                  }
                >
                  Unmap
                </button>
              </li>
            ))}
          </ul>
        </div>
      )}
      {error && <div className="error" role="alert">{error}</div>}
    </Modal>
  );
}
