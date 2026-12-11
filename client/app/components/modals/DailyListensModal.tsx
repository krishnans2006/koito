import { useInfiniteQuery } from "@tanstack/react-query";
import { useEffect, useId, useRef } from "react";
import { apiFetch, type Listen, type PaginatedResponse } from "api/api";
import { useAppContext } from "~/providers/AppProvider";
import ListensTable from "../ListensTable";
import { Modal } from "./Modal";

interface Props {
  day: number;
  scope: {
    artist_id?: number;
    album_id?: number;
    track_id?: number;
  };
  onClose: () => void;
}

const dateFormat = new Intl.DateTimeFormat(undefined, {
  dateStyle: "full",
  timeZone: "UTC",
});

export default function DailyListensModal({ day, scope, onClose }: Props) {
  const { user, timeZone } = useAppContext();
  const headingId = useId();
  const headingRef = useRef<HTMLHeadingElement>(null);
  const date = new Date(day).toISOString().slice(0, 10);
  const timeFormat = new Intl.DateTimeFormat(undefined, {
    timeStyle: "medium",
    timeZone,
  });
  const args = { ...scope, date, limit: 50 };
  const {
    data,
    isPending,
    isError,
    hasNextPage,
    isFetchingNextPage,
    fetchNextPage,
    refetch,
  } = useInfiniteQuery({
    queryKey: ["daily-listens", args, timeZone, user?.id],
    queryFn: ({ pageParam }) =>
      apiFetch<PaginatedResponse<Listen>>("/apis/web/v1/listens", {
        ...args,
        page: pageParam,
      }),
    initialPageParam: 1,
    getNextPageParam: (page) =>
      page.has_next_page ? page.current_page + 1 : undefined,
    gcTime: 0,
  });

  useEffect(() => {
    const trigger = document.activeElement;
    headingRef.current?.focus({ preventScroll: true });
    return () => {
      if (trigger instanceof HTMLElement && trigger.isConnected) {
        trigger.focus({ preventScroll: true });
      }
    };
  }, []);

  const total = data?.pages[0]?.total_record_count;
  const listens = data?.pages.flatMap((page) => page.items) ?? [];
  return (
    <Modal isOpen onClose={onClose} labelledBy={headingId} maxW={900}>
      <h2
        id={headingId}
        ref={headingRef}
        tabIndex={-1}
        className="pr-6 text-2xl sm:text-3xl"
      >
        {dateFormat.format(day)}
      </h2>
      {isPending && (
        <p className="color-fg-secondary mt-2" role="status">
          Loading listens…
        </p>
      )}
      {total !== undefined && (
        <p className="color-fg-secondary mt-2" role="status">
          {total === 0
            ? "No plays on this day."
            : `${total} ${total === 1 ? "play" : "plays"}`}
        </p>
      )}
      <div className="max-h-[60dvh] overflow-y-auto overscroll-contain [scrollbar-color:var(--color-bg-tertiary)_transparent]">
        {listens.length > 0 && (
          <ListensTable listens={listens} timeFormat={timeFormat} />
        )}
        {isError && (
          <p className="error mt-2" role="alert">
            {data ? "Couldn’t load more listens." : "Couldn’t load listens."}
          </p>
        )}
        {isError && !data && (
          <button type="button" className="default" onClick={() => void refetch()}>
            Retry
          </button>
        )}
        {hasNextPage && (
          <button
            type="button"
            className="default mx-auto block"
            onClick={() => void fetchNextPage()}
            disabled={isFetchingNextPage}
          >
            {isFetchingNextPage ? "Loading…" : "Load more"}
          </button>
        )}
      </div>
    </Modal>
  );
}
