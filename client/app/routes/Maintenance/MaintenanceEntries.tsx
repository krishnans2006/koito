import { Tabs, TabsContent, TabsList, TabsTrigger } from "@radix-ui/react-tabs";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  getMaintenanceItems,
  mapItem,
  type ItemType,
  type SearchResponse,
  type MaintenanceItem,
  type MaintenanceView,
} from "api/api";
import { useCallback, useState } from "react";
import { useSearchParams } from "react-router";
import ArtistLinks from "~/components/ArtistLinks";
import UpdateMbzID from "~/components/modals/EditModal/UpdateMbzID";
import MergeModal from "~/components/modals/MergeModal";
import { Modal } from "~/components/modals/Modal";
import MediaItem from "~/components/primitives/MediaItem";
import SubHeader from "~/components/primitives/SubHeader";

const itemTypes = ["artist", "album", "track"] as const;
const itemLabels = { artist: "Artist", album: "Album", track: "Track" } as const;
const itemTabs = itemTypes.map((type) => ({
  value: type,
  type,
  label: `${itemLabels[type]}s`,
  directlyHidden: type !== "artist",
}));
const hiddenTabs = [
  ...itemTabs,
  { value: "all-albums", type: "album", label: "All Albums", directlyHidden: false },
  { value: "all-tracks", type: "track", label: "All Tracks", directlyHidden: false },
] as const;

export default function MaintenanceEntries({ view }: { view: MaintenanceView }) {
  const [params, setParams] = useSearchParams();
  const tabs = view === "hidden" ? hiddenTabs : itemTabs;
  const tab = tabs.find((tab) => tab.value === params.get("type")) ?? tabs[0];
  const requestedPage = Number(params.get("page"));
  const page = Number.isSafeInteger(requestedPage) && requestedPage > 0
    ? requestedPage
    : 1;

  const label = view === "hidden" ? "Hidden" : "Untagged";

  return (
    <Tabs
      value={tab.value}
      onValueChange={(type) => setParams({ type }, { preventScrollReset: true })}
    >
      <TabsList
        aria-label={`${label} items`}
        className="flex w-fit flex-wrap gap-x-4 sm:gap-x-10 text-sm sm:text-base px-3 sm:px-6 card mb-4"
      >
        {tabs.map(({ value, type, label: tabLabel }) => (
          <TabsTrigger
            key={value}
            value={value}
            aria-label={value === type ? `${label} ${type}s` : `All hidden ${type}s`}
            className="uppercase period-selector py-2"
          >
            {tabLabel}
          </TabsTrigger>
        ))}
      </TabsList>
      {tabs.map(({ value, type, directlyHidden }) => (
        <TabsContent key={value} value={value}>
          <MaintenanceList
            key={page}
            view={view}
            type={type}
            directlyHidden={view === "hidden" && directlyHidden}
            page={page}
            onPageChange={(page) => setParams({ type: value, page: String(page) })}
          />
        </TabsContent>
      ))}
    </Tabs>
  );
}

function MaintenanceList({
  view,
  type,
  directlyHidden,
  page,
  onPageChange,
}: {
  view: MaintenanceView;
  type: ItemType;
  directlyHidden: boolean;
  page: number;
  onPageChange: (page: number) => void;
}) {
  const queryClient = useQueryClient();
  const [selected, setSelected] = useState<{
    item: MaintenanceItem;
    action: "edit" | "map";
  }>();
  const { data, error, isPending } = useQuery({
    queryKey: ["maintenance-items", view, type, directlyHidden, page],
    queryFn: ({ signal }) => getMaintenanceItems(view, type, page, signal, directlyHidden),
    retry: false,
  });

  const cleanSearch = useCallback(
    (results: SearchResponse, id: number): SearchResponse => {
      const key = `${type}s` as const;
      return {
        artists: [],
        albums: [],
        tracks: [],
        [key]: results[key]?.filter((item) => item.id !== id && !item.mapped) ?? [],
      };
    },
    [type],
  );

  const close = () => setSelected(undefined);
  const onSuccess = () => {
    close();
    void queryClient.invalidateQueries({ queryKey: ["maintenance-items"] });
  };

  if (isPending) return <p role="status">Loading {view} {type}s…</p>;
  if (error) return <p className="error" role="alert">{error.message}</p>;
  if (!data?.items.length) return <p>No {directlyHidden ? "directly hidden" : view} {type}s.</p>;

  const { current_page, has_next_page, total_record_count, items_per_page } = data;
  const lastPage = Math.ceil(total_record_count / items_per_page);
  const actionClasses =
    "bg border rounded-md px-3 py-1.5 hover-bg-secondary disabled:opacity-50";

  return (
    <>
      <ul className="card divide-y divide-(--color-bg-tertiary) px-3 sm:px-4">
        {data.items.map((item) => (
          <li
            key={item.id}
            className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 py-3"
          >
            <MediaItem
              className="flex-1 min-w-[200px]"
              image={item.image}
              size="sm"
              title={item.title}
              status={item}
              alt={item.title}
              link={`/${type}/${item.id}`}
              subtitle={
                item.is_various_artists
                  ? "Various Artists"
                  : item.artists && <ArtistLinks artists={item.artists} />
              }
              meta={
                item.has_mapped_sources ? (
                  <>
                    {item.album_title && <div>{item.album_title}</div>}
                    Primary for existing mappings
                  </>
                ) : item.album_title
              }
              lazy
            />
            {view === "untagged" && (
              <div className="flex gap-2">
                <button
                  type="button"
                  aria-label={`Edit ${item.title}`}
                  className={actionClasses}
                  onClick={() => setSelected({ item, action: "edit" })}
                >
                  Edit
                </button>
                <button
                  type="button"
                  aria-label={`Map ${item.title}`}
                  className={actionClasses}
                  onClick={() => setSelected({ item, action: "map" })}
                >
                  Map
                </button>
              </div>
            )}
          </li>
        ))}
      </ul>
      {lastPage > 1 && (
        <div className="flex justify-center items-center gap-3 mt-3">
          <button
            type="button"
            className="default"
            disabled={current_page <= 1}
            onClick={() => onPageChange(current_page - 1)}
          >
            Prev
          </button>
          <span>Page {current_page} of {lastPage}</span>
          <button
            type="button"
            className="default"
            disabled={!has_next_page}
            onClick={() => onPageChange(current_page + 1)}
          >
            Next
          </button>
        </div>
      )}
      {selected?.action === "edit" && (
        <Modal isOpen onClose={close}>
          <SubHeader>{selected.item.title}</SubHeader>
          <UpdateMbzID type={type} id={selected.item.id} onSuccess={onSuccess} />
        </Modal>
      )}
      {selected?.action === "map" && (
        <MergeModal
          type={itemLabels[type]}
          currentId={selected.item.id}
          currentTitle={selected.item.title}
          mergeFunc={(from, to) => mapItem(type, from, to)}
          mergeCleanerFunc={cleanSearch}
          mappings={[]}
          mapFromCurrent
          onClose={close}
          onSuccess={onSuccess}
        />
      )}
    </>
  );
}
