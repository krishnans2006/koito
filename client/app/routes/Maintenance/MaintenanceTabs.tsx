import { Tabs, TabsContent, TabsList, TabsTrigger } from "@radix-ui/react-tabs";
import type { ItemType, PaginatedResponse } from "api/api";
import type { ReactNode } from "react";
import { useSearchParams } from "react-router";

export const itemLabels = { artist: "Artist", album: "Album", track: "Track" } as const;
const itemTypes = ["artist", "album", "track"] as const;
const itemTabs = itemTypes.map((type) => ({
  value: type,
  type,
  label: `${itemLabels[type]}s`,
  all: false,
}));
const allTabs = [
  ...itemTabs,
  { value: "all-albums", type: "album", label: "All Albums", all: true },
  { value: "all-tracks", type: "track", label: "All Tracks", all: true },
] as const;

interface TabListProps {
  type: ItemType;
  all: boolean;
  page: number;
  onPageChange: (page: number) => void;
}

export default function MaintenanceTabs({
  label,
  showAll,
  render,
}: {
  label: string;
  showAll?: boolean;
  render: (props: TabListProps) => ReactNode;
}) {
  const [params, setParams] = useSearchParams();
  const tabs = showAll ? allTabs : itemTabs;
  const tab = tabs.find((tab) => tab.value === params.get("type")) ?? tabs[0];
  const requestedPage = Number(params.get("page"));
  const page = Number.isSafeInteger(requestedPage) && requestedPage > 0
    ? requestedPage
    : 1;

  return (
    <Tabs
      value={tab.value}
      onValueChange={(type) => setParams({ type }, { preventScrollReset: true })}
    >
      <TabsList
        aria-label={`${label} items`}
        className={`flex w-fit flex-wrap sm:gap-x-10 sm:text-base sm:px-6 card mb-4 ${showAll ? "gap-x-2 px-2 text-xs" : "gap-x-4 px-3 text-sm"}`}
      >
        {tabs.map(({ value, type, label: tabLabel, all }) => (
          <TabsTrigger
            key={value}
            value={value}
            aria-label={all ? `All ${label.toLowerCase()} ${type}s` : `${label} ${type}s`}
            className="uppercase period-selector py-2"
          >
            {tabLabel}
          </TabsTrigger>
        ))}
      </TabsList>
      {tabs.map(({ value, type, all }) => (
        <TabsContent key={value} value={value}>
          {render({
            type, all, page,
            onPageChange: (page) => setParams({ type: value, page: String(page) }),
          })}
        </TabsContent>
      ))}
    </Tabs>
  );
}

export function MaintenancePagination({
  data,
  onPageChange,
}: {
  data: PaginatedResponse<unknown>;
  onPageChange: (page: number) => void;
}) {
  const { current_page, has_next_page, total_record_count, items_per_page } = data;
  const lastPage = Math.ceil(total_record_count / items_per_page);
  if (lastPage <= 1) return null;

  return (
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
  );
}
