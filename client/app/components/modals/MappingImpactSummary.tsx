import { useQuery } from "@tanstack/react-query";
import { previewMapping, type ItemType, type MappingPreviewRequest } from "api/api";
import { Link } from "react-router";

export function useMappingPreview(type: ItemType, sourceId: number, request?: MappingPreviewRequest) {
  return useQuery({
    queryKey: ["mapping-preview", type, sourceId, request],
    queryFn: ({ signal }) => previewMapping(type, sourceId, request ?? {}, signal),
    enabled: request !== undefined,
    retry: false,
  });
}

export function mappingGroupSuffix(type: ItemType, count = 0) {
  return count > 0 ? ` and ${count.toLocaleString()} other ${type}${count === 1 ? "" : "s"}` : "";
}

export default function MappingImpactSummary({
  preview,
  onClose,
}: {
  preview: ReturnType<typeof useMappingPreview>;
  onClose: () => void;
}) {
  if (preview.isFetching) return <p role="status">Checking mapping impact…</p>;
  if (preview.isError) return <p className="error" role="status">{preview.error.message}</p>;
  if (!preview.data) return null;

  const { track_count, listen_count, mapped_away } = preview.data;
  return (
    <div className="space-y-2" aria-live="polite">
      <p>
        This mapping affects {track_count.toLocaleString()} {track_count === 1 ? "track" : "tracks"} and{" "}
        {listen_count.toLocaleString()} existing {listen_count === 1 ? "play" : "plays"}.
      </p>
      {mapped_away.length > 0 && (
        <details open={mapped_away.length <= 5}>
          <summary className="cursor-pointer">
            {mapped_away.length.toLocaleString()} {mapped_away.length === 1 ? "track follows its primary elsewhere" : "tracks follow their primaries elsewhere"}
          </summary>
          <ul className="ml-4 list-disc">
            {mapped_away.map((track) => (
              <li key={track.id}>
                <Link className="underline" to={`/track/${track.id}`} onClick={onClose}>{track.title}</Link>
                {" → "}
                <Link className="underline" to={`/track/${track.primary_id}`} onClick={onClose}>{track.primary_title}</Link>
              </li>
            ))}
          </ul>
        </details>
      )}
    </div>
  );
}
