import { useQuery } from "@tanstack/react-query";
import {
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  ChevronUp,
} from "lucide-react";
import { useLayoutEffect, useRef, useState, type CSSProperties } from "react";
import { apiFetch, type ListenActivityResponse } from "api/api";
import { useAppContext } from "~/providers/AppProvider";
import CardHeader from "./primitives/CardHeader";

interface Props {
  artistId?: number;
  albumId?: number;
  trackId?: number;
  firstListen?: number; // Unix seconds
  paginateYears?: boolean;
}

const DAY_MS = 86_400_000;
const CELL_HEIGHT = "h-(--activity-cell-height)";
const ROW_GAP = "gap-y-0.5 md:gap-y-[3px]";
const YEAR_BUTTON_WIDTH = 80;
const YEAR_BUTTON_HEIGHT = 28;
const ARROW_BUTTON_WIDTH = 28;
const YEAR_GAP = 4;
const WEEKDAYS = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
const dateFormat = new Intl.DateTimeFormat(undefined, { timeZone: "UTC" });

// Use UTC for calendar arithmetic, starting from the local date.
function calendarDay(date: Date) {
  return Date.UTC(date.getFullYear(), date.getMonth(), date.getDate());
}

function blendAmount(listens: number, target: number) {
  return 0.1 + (Math.min(listens, target) / target) * 0.9;
}

export default function ActivityGrid({
  artistId = 0,
  albumId = 0,
  trackId = 0,
  firstListen,
  paginateYears = false,
}: Props) {
  const { firstActivity } = useAppContext();
  const sectionRef = useRef<HTMLElement>(null);
  const [selectorWidth, setSelectorWidth] = useState<number | null>(null);
  const [chartHeight, setChartHeight] = useState(0);
  const horizontalYears = selectorWidth !== null;
  const [year, setYear] = useState<number | null>(null);
  const [yearPage, setYearPage] = useState(0);
  const [hover, setHover] = useState<{
    label: string;
    x: number;
    y: number;
  } | null>(null);

  useLayoutEffect(() => {
    const section = sectionRef.current;
    if (!section) return;
    const chart = section.firstElementChild;
    const measure = () => {
      setSelectorWidth(
        getComputedStyle(section).flexDirection === "column"
          ? section.clientWidth
          : null,
      );
      if (paginateYears && chart)
        setChartHeight(chart.getBoundingClientRect().height);
    };
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(section);
    if (paginateYears && chart) observer.observe(chart);
    return () => observer.disconnect();
  }, [paginateYears]);

  const now = new Date();
  const currentYear = now.getFullYear();
  const today = calendarDay(now);
  let firstPlay = firstActivity;
  if (artistId || albumId || trackId) {
    firstPlay =
      firstListen === undefined ? undefined : new Date(firstListen * 1000);
  }
  const firstYear = firstPlay?.getFullYear() ?? currentYear;
  const years = Array.from(
    { length: Math.max(1, currentYear - firstYear + 1) },
    (_, index) => currentYear - index,
  );
  const yearOptions = [null, ...years];
  const yearButtonSpace = YEAR_BUTTON_WIDTH + YEAR_GAP;
  const arrowSpace = ARROW_BUTTON_WIDTH + YEAR_GAP;
  const yearSlots = horizontalYears
    ? Math.floor((selectorWidth + YEAR_GAP) / yearButtonSpace)
    : Math.max(
        3,
        Math.floor((chartHeight + YEAR_GAP) / (YEAR_BUTTON_HEIGHT + YEAR_GAP)),
      );
  const firstPageSize = horizontalYears
    ? Math.max(
        1,
        Math.floor((selectorWidth + YEAR_GAP - arrowSpace) / yearButtonSpace),
      )
    : yearSlots - 1;
  const yearsPerPage = horizontalYears
    ? Math.max(
        1,
        Math.floor(
          (selectorWidth + YEAR_GAP - 2 * arrowSpace) / yearButtonSpace,
        ),
      )
    : yearSlots - 2;
  const pageYears =
    (horizontalYears || paginateYears) && yearOptions.length > yearSlots;
  const lastPageSize = horizontalYears ? firstPageSize : yearsPerPage;
  const lastYearPage =
    1 +
    Math.max(
      0,
      Math.ceil(
        (yearOptions.length - firstPageSize - lastPageSize) / yearsPerPage,
      ),
    );
  const currentYearPage = pageYears ? Math.min(yearPage, lastYearPage) : 0;
  const hasNewerYears = currentYearPage > 0;
  const firstOption = hasNewerYears
    ? firstPageSize + (currentYearPage - 1) * yearsPerPage
    : 0;
  const pageSize = !hasNewerYears
    ? firstPageSize
    : currentYearPage === lastYearPage
      ? lastPageSize
      : yearsPerPage;
  const endOption = firstOption + pageSize;
  const hasOlderYears = pageYears && endOption < yearOptions.length;
  const visibleYears = pageYears
    ? yearOptions.slice(firstOption, endOption)
    : yearOptions;

  const tomorrow = new Date(today + DAY_MS);
  const start =
    year === null
      ? Date.UTC(
          tomorrow.getUTCFullYear() - 1,
          tomorrow.getUTCMonth(),
          tomorrow.getUTCDate(),
        )
      : Date.UTC(year, 0, 1);
  const end = year === null ? tomorrow.getTime() : Date.UTC(year + 1, 0, 1);

  const args = {
    step: "day",
    range: year === null ? (end - start) / DAY_MS : undefined,
    year: year ?? undefined,
    artist_id: artistId || undefined,
    album_id: albumId || undefined,
    track_id: trackId || undefined,
  };
  const { isPending, isError, data, error } = useQuery({
    queryKey: ["listen-activity", args, end],
    queryFn: () =>
      apiFetch<ListenActivityResponse>("/apis/web/v1/listen-activity", args),
  });

  const locale = new Intl.Locale(navigator.language) as Intl.Locale & {
    getWeekInfo?: () => { firstDay: number };
  };
  const firstDay = (locale.getWeekInfo?.().firstDay ?? 1) % 7;
  const leadingDays = (new Date(start).getUTCDay() - firstDay + 7) % 7;
  const gridStart = start - leadingDays * DAY_MS;
  const weekCount = Math.ceil((end - gridStart) / (7 * DAY_MS));

  const listenMap = new Map(
    data?.activity?.map(({ start_time, listens }) => [
      calendarDay(new Date(start_time)),
      listens,
    ]),
  );

  let target = 100;
  if (trackId) {
    target = 5;
  } else if (albumId) {
    target = 10;
  } else if (artistId) {
    target = 20;
  }

  const tooltipOnLeft =
    hover && hover.x >= document.documentElement.clientWidth / 2;

  return (
    <section
      ref={sectionRef}
      className="flex w-[800px] min-w-0 max-w-full flex-col gap-2 sm:flex-row sm:items-start @max-[1240px]/graphs:w-[900px] @max-[1240px]/graphs:flex-col @max-[1240px]/graphs:items-stretch"
    >
      <div className="min-w-0 sm:flex-1">
        <CardHeader isOffset>Activity</CardHeader>
        <div className="card flex min-w-0 flex-col p-4 sm:p-5">
          <div
            role="region"
            aria-label={`Listening activity for ${year ?? "the past year"}`}
            aria-busy={isPending}
            className="@container/cells my-auto pb-2"
          >
            <div
              className="flex justify-center gap-[8px] [--activity-cell-size:9px] [--activity-week-gap:1px] sm:[--activity-cell-size:10px] sm:@max-[1240px]/graphs:[--activity-cell-size:11px] md:[--activity-week-gap:2px]"
              style={
                {
                  "--activity-cell-limit":
                    "clamp(6px, 2dvh, var(--activity-cell-size))",
                  // The weekday labels and the gap beside them take 32px.
                  "--activity-cell-height": `clamp(6px, calc((100cqw - 32px - ${weekCount - 1} * var(--activity-week-gap)) / ${weekCount}), var(--activity-cell-limit))`,
                } as CSSProperties
              }
            >
              <div
                aria-hidden="true"
                className={`grid w-[24px] shrink-0 grid-rows-7 text-right text-[10px] leading-none text-(--color-fg-secondary) ${ROW_GAP}`}
              >
                {WEEKDAYS.map((_, row) => (
                  <div
                    key={row}
                    className={`flex items-center justify-end ${CELL_HEIGHT}`}
                  >
                    {row % 2 === 0 && WEEKDAYS[(firstDay + row) % 7]}
                  </div>
                ))}
              </div>
              <div
                className={`grid min-w-0 flex-1 auto-cols-fr grid-flow-col grid-rows-7 gap-x-(--activity-week-gap) ${ROW_GAP}`}
                style={{
                  maxWidth: `calc(${weekCount} * var(--activity-cell-limit) + ${weekCount - 1} * var(--activity-week-gap))`,
                }}
                onPointerMove={(event) => {
                  const label =
                    event.target instanceof HTMLElement
                      ? event.target.getAttribute("aria-label")
                      : null;
                  setHover(
                    label && event.pointerType !== "touch"
                      ? { label, x: event.clientX, y: event.clientY }
                      : null,
                  );
                }}
                onPointerLeave={() => setHover(null)}
              >
                {Array.from({ length: weekCount * 7 }, (_, index) => {
                  const day = gridStart + index * DAY_MS;
                  if (day < start || day >= end || day > today || isError) {
                    return <div key={day} className={CELL_HEIGHT} />;
                  }
                  if (isPending) {
                    return (
                      <div
                        key={day}
                        className={`${CELL_HEIGHT} rounded-[2px] bg animate-pulse`}
                      />
                    );
                  }

                  const listens = listenMap.get(day) ?? 0;
                  const detail = `${dateFormat.format(day)} · ${listens} ${listens === 1 ? "play" : "plays"}`;
                  return (
                    <div
                      key={day}
                      role="img"
                      aria-label={detail}
                      className={`${CELL_HEIGHT} rounded-[2px] ${
                        listens > 0
                          ? "bg-(--color-primary)"
                          : "ring-1 ring-inset ring-(--color-bg-tertiary)"
                      }`}
                      style={{
                        opacity: listens > 0 ? blendAmount(listens, target) : 1,
                      }}
                    />
                  );
                })}
              </div>
            </div>
          </div>
          {hover && !isPending && !isError && (
            <div
              aria-hidden="true"
              className="pointer-events-none fixed z-50 w-max max-w-[calc(50vw-10px)] rounded-lg border border-(--color-bg-tertiary) bg-(--color-bg) px-3 py-2 text-center color-fg"
              style={{
                left: hover.x + (tooltipOnLeft ? -10 : 10),
                top: hover.y >= 64 ? hover.y - 8 : hover.y + 8,
                translate: `${tooltipOnLeft ? "-100%" : "0"} ${hover.y >= 64 ? "-100%" : "0"}`,
              }}
            >
              {hover.label}
            </div>
          )}
          {isError && (
            <p className="error text-sm" role="alert">
              {error.message}
            </p>
          )}
          <div className="mt-2 flex flex-wrap items-center justify-between gap-2 text-[11px] text-(--color-fg-secondary)">
            <span>
              Streak ·{" "}
              <span className="text-(--color-primary)">
                {data?.streak ?? "—"}
              </span>
            </span>
            <div className="flex items-center gap-2">
              <span>Less</span>
              <div className="grid grid-cols-5 gap-1" aria-hidden="true">
                {[1, 2, 3, 4, 5].map((level) => (
                  <div
                    key={level}
                    style={{ opacity: blendAmount(level, 5) }}
                    className="size-[8px] rounded-[3px] bg-(--color-primary) sm:size-[9px]"
                  />
                ))}
              </div>
              <span>More</span>
            </div>
          </div>
        </div>
      </div>
      <div
        role="group"
        aria-label="Activity year"
        className={`flex shrink-0 justify-center ${
          horizontalYears
            ? "gap-[4px]"
            : `flex-col gap-1 ${paginateYears ? "w-20" : ""}`
        }`}
      >
        {hasNewerYears && (
          <button
            type="button"
            aria-label="Show newer years"
            className={`flex items-center justify-center rounded-(--border-radius) py-1.5 text-(--color-fg-secondary) hover:bg-(--color-bg-tertiary) ${horizontalYears ? "w-[28px]" : ""}`}
            onClick={() => setYearPage(currentYearPage - 1)}
          >
            {horizontalYears ? (
              <ChevronLeft size={16} />
            ) : (
              <ChevronUp size={16} />
            )}
          </button>
        )}
        {visibleYears.map((option) => (
          <button
            key={option ?? "past-year"}
            type="button"
            aria-pressed={year === option}
            className={`shrink-0 whitespace-nowrap rounded-(--border-radius) px-3 py-1.5 text-xs ${horizontalYears ? "w-[80px]" : "text-left"} ${
              year === option
                ? "bg-(--color-primary) text-(--color-bg)"
                : "text-(--color-fg-secondary) hover:bg-(--color-bg-tertiary)"
            }`}
            onClick={() => {
              setHover(null);
              setYear(option);
            }}
          >
            {option ?? "Past Year"}
          </button>
        ))}
        {hasOlderYears && (
          <button
            type="button"
            aria-label="Show older years"
            className={`flex items-center justify-center rounded-(--border-radius) py-1.5 text-(--color-fg-secondary) hover:bg-(--color-bg-tertiary) ${horizontalYears ? "w-[28px]" : ""}`}
            onClick={() => setYearPage(currentYearPage + 1)}
          >
            {horizontalYears ? (
              <ChevronRight size={16} />
            ) : (
              <ChevronDown size={16} />
            )}
          </button>
        )}
      </div>
    </section>
  );
}
