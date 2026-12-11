import { useQuery } from "@tanstack/react-query";
import {
  getMaintenanceMappings,
  type ItemMapping,
  type ItemStatus,
  type ItemType,
  type MaintenanceMappingGroup,
} from "api/api";
import { ArrowRight } from "lucide-react";
import { Link } from "react-router";
import ItemStatusLabels from "~/components/primitives/ItemStatusLabels";
import MaintenanceTabs, { MaintenancePagination } from "./MaintenanceTabs";

export default function MappedEntries() {
  return (
    <MaintenanceTabs
      label="Mapped"
      showAll
      render={({ type, all, page, onPageChange }) => (
        <MappedList type={type} all={all} page={page} onPageChange={onPageChange} />
      )}
    />
  );
}

function MappedList({
  type,
  all,
  page,
  onPageChange,
}: {
  type: ItemType;
  all: boolean;
  page: number;
  onPageChange: (page: number) => void;
}) {
  const { data, error, isPending } = useQuery({
    queryKey: ["maintenance-mappings", type, all, page],
    queryFn: ({ signal }) => getMaintenanceMappings(type, page, all, signal),
    retry: false,
  });

  if (isPending) return <p role="status">Loading mapped {type}s…</p>;
  if (error) return <p className="error" role="alert">{error.message}</p>;
  if (!data?.items.length) return <p>No mapped {type}s.</p>;

  return (
    <>
      <ul className="card divide-y divide-(--color-bg-tertiary) px-3 sm:px-4 text-sm sm:text-base">
        {data.items.map((group) => (
          <li key={group.id} className="py-3 sm:py-4">
            <MappingGroup type={type} group={group} />
          </li>
        ))}
      </ul>
      <MaintenancePagination data={data} onPageChange={onPageChange} />
    </>
  );
}

function MappingGroup({ type, group }: { type: ItemType; group: MaintenanceMappingGroup }) {
  const primary = (
    <MappingLink type={type} id={group.id} title={group.title} status={group.status} />
  );
  const artistsBySource = new Map<number, ItemMapping[]>();
  for (const mapping of group.artist_mappings ?? []) {
    const mappings = artistsBySource.get(mapping.item_id) ?? [];
    mappings.push(mapping);
    artistsBySource.set(mapping.item_id, mappings);
  }

  return (
    <>
      {group.sources.length > 0 ? (
        <div className="grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-center gap-3 sm:gap-5">
          <ul aria-label="Mapped sources" className="space-y-2">
            {group.sources.map((source) => (
              <li key={source.item_id}>
                <MappingLink type={type} id={source.item_id} title={source.item_title} status={source.item_status} />
              </li>
            ))}
          </ul>
          <ArrowRight size={18} className="color-fg-tertiary" role="img" aria-label="Map to" />
          <div className="font-semibold">{primary}</div>
        </div>
      ) : (
        <div className="font-semibold">{primary}</div>
      )}
      {(group.album_mapping || artistsBySource.size > 0) && (
        <dl className="mt-3 space-y-2 text-sm color-fg-secondary">
          {group.album_mapping && (
            <div className="flex items-baseline gap-2">
              <dt className="shrink-0">Album</dt>
              <dd className="min-w-0"><MappingDirection type="album" mappings={[group.album_mapping]} /></dd>
            </div>
          )}
          {artistsBySource.size > 0 && (
            <div className="flex items-baseline gap-2">
              <dt className="shrink-0">Artist credits</dt>
              <dd className="min-w-0 space-y-1">
                {Array.from(artistsBySource, ([id, mappings]) => (
                  <MappingDirection key={id} type="artist" mappings={mappings} />
                ))}
              </dd>
            </div>
          )}
        </dl>
      )}
    </>
  );
}

function MappingDirection({ type, mappings }: { type: ItemType; mappings: ItemMapping[] }) {
  const source = mappings[0];
  return (
    <div className="flex flex-wrap items-baseline gap-x-2">
      <MappingLink type={type} id={source.item_id} title={source.item_title} status={source.item_status} />
      <span aria-label="Maps to" role="img">→</span>
      <span>
        {mappings.map((mapping, index) => (
          <span key={mapping.primary_id}>
            {index > 0 && ", "}
            <MappingLink type={type} id={mapping.primary_id} title={mapping.primary_title} status={mapping.primary_status} />
          </span>
        ))}
      </span>
    </div>
  );
}

function MappingLink({ type, id, title, status }: {
  type: ItemType;
  id: number;
  title: string;
  status: ItemStatus;
}) {
  return (
    <Link to={`/${type}/${id}`} className="wrap-anywhere underline decoration-(--color-fg-tertiary) underline-offset-2 hover:decoration-current">
      {title}
      <ItemStatusLabels status={status} />
    </Link>
  );
}
