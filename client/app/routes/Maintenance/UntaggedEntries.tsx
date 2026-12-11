import { Tabs, TabsContent, TabsList, TabsTrigger } from "@radix-ui/react-tabs";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  getUntaggedItems,
  mapItem,
  type ItemType,
  type SearchResponse,
  type UntaggedItem,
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
const queryKey = ["untagged-items"];

export default function UntaggedEntries() {
  const [params, setParams] = useSearchParams();
  const type = itemTypes.find((type) => type === params.get("type")) ?? "artist";
  const requestedPage = Number(params.get("page"));
  const page = Number.isSafeInteger(requestedPage) && requestedPage > 0
    ? requestedPage
    : 1;

  return (
    <section>
      <SubHeader>Untagged entries</SubHeader>
      <Tabs
        value={type}
        onValueChange={(type) => setParams({ type }, { preventScrollReset: true })}
      >
        <TabsList
          aria-label="Untagged entries"
          className="flex w-fit flex-wrap gap-4 sm:gap-10 text-sm sm:text-base px-3 sm:px-6 card mb-4"
        >
          {itemTypes.map((type) => (
            <TabsTrigger
              key={type}
              value={type}
              aria-label={`Untagged ${type}s`}
              className="uppercase period-selector py-2"
            >
              {itemLabels[type]}s
            </TabsTrigger>
          ))}
        </TabsList>
        {itemTypes.map((type) => (
          <TabsContent key={type} value={type}>
            <UntaggedList
              key={page}
              type={type}
              page={page}
              onPageChange={(page) => setParams({ type, page: String(page) })}
            />
          </TabsContent>
        ))}
      </Tabs>
    </section>
  );
}

function UntaggedList({
  type,
  page,
  onPageChange,
}: {
  type: ItemType;
  page: number;
  onPageChange: (page: number) => void;
}) {
  const queryClient = useQueryClient();
  const [selected, setSelected] = useState<{
    item: UntaggedItem;
    action: "edit" | "map";
  }>();
  const { data, error, isPending } = useQuery({
    queryKey: [...queryKey, type, page],
    queryFn: ({ signal }) => getUntaggedItems(type, page, signal),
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
    void queryClient.invalidateQueries({ queryKey });
  };

  if (isPending) return <p role="status">Loading untagged {type}s…</p>;
  if (error) return <p className="error" role="alert">{error.message}</p>;
  if (!data?.items.length) return <p>No untagged {type}s.</p>;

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
                disabled={item.has_mapped_sources}
                onClick={() => setSelected({ item, action: "map" })}
              >
                Map
              </button>
            </div>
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
