import { useQuery } from "@tanstack/react-query";
import { apiFetch, type InterestBucket } from "api/api";
import { useId, useState } from "react";
import {
  Area,
  AreaChart,
  CartesianGrid,
  ReferenceDot,
  Tooltip,
  XAxis,
  type TooltipPayload,
} from "recharts";
import CardHeader from "./primitives/CardHeader";

interface Props {
  buckets?: number;
  type: string;
  id: number;
}

interface ChartBucket {
  start: number;
  end: number;
  time: number;
  count: number;
}

type ChartPoint =
  | ChartBucket
  | { time: number; count: number; label: string; date: number };

const title = "Interest over time";
const bucketPresets = [8, 16, 24, 32, 48, 64, 80, 96];
const cardClass = "card h-[185px] sm:h-[200px] px-4 pt-4 pb-3 sm:px-6 sm:pt-5";
const graphClass = "w-full max-w-[550px] @max-[1240px]/graphs:max-w-[900px]";
const color = "var(--color-primary)";
const hour = 60 * 60 * 1000;
const day = 24 * hour;
const maxGuides = 4;
const fullDate = new Intl.DateTimeFormat(undefined, { dateStyle: "medium" });
const fullDateTime = new Intl.DateTimeFormat(undefined, {
  dateStyle: "medium",
  timeStyle: "medium",
});

const getInterest = (args: { buckets: number; type: string; id: number }) =>
  apiFetch<InterestBucket[]>(
    `/apis/web/v1/${args.type.toLowerCase()}/${args.id}/interest`,
    args,
  );

function timeAxis(start: number, end: number) {
  const spacing = (end - start) / maxGuides;
  const boundary = new Date(start);
  boundary.setHours(0, 0, 0, 0);
  let advance: () => number;
  let options: Intl.DateTimeFormatOptions;

  if (spacing >= 365 * day) {
    const years = Math.ceil(spacing / (365 * day));
    boundary.setMonth(0, 1);
    boundary.setFullYear(Math.floor(boundary.getFullYear() / years) * years);
    advance = () => boundary.setFullYear(boundary.getFullYear() + years);
    options = { year: "numeric" };
  } else if (spacing >= 28 * day) {
    const months = Math.ceil(spacing / (30 * day));
    boundary.setDate(1);
    boundary.setMonth(Math.floor(boundary.getMonth() / months) * months);
    advance = () => boundary.setMonth(boundary.getMonth() + months);
    options = { month: "short", year: "numeric" };
  } else if (spacing >= day / 2) {
    const days = Math.ceil(spacing / day);
    advance = () => boundary.setDate(boundary.getDate() + days);
    options = { month: "short", day: "numeric" };
  } else {
    const hours = Math.max(1, Math.ceil(spacing / hour));
    boundary.setHours(Math.floor(new Date(start).getHours() / hours) * hours);
    advance = () => boundary.setHours(boundary.getHours() + hours);
    options = { hour: "numeric", minute: "2-digit" };
  }

  const ticks = [start];
  for (
    let tick = advance();
    tick < end && ticks.length <= maxGuides;
    tick = advance()
  ) {
    if (tick > start) ticks.push(tick);
  }

  const guideDate = new Intl.DateTimeFormat(undefined, options);
  return {
    ticks,
    formatTick: (tick: number) =>
      (tick === start ? fullDate : guideDate).format(tick),
  };
}

function InterestTooltip({
  active,
  payload,
}: {
  active: boolean;
  payload: TooltipPayload;
}) {
  const point = payload[0]?.payload as ChartPoint | undefined;
  if (!active || !point) return null;

  const endpoint = "label" in point;
  const date = endpoint
    ? fullDate.format(point.date)
    : formatBucketDates(point);
  const detail = endpoint
    ? point.label
    : `${point.count.toLocaleString()} ${point.count === 1 ? "scrobble" : "scrobbles"}`;

  return (
    <div
      role="status"
      className="max-w-56 rounded-(--border-radius) border border-(--color-bg-tertiary) bg-(--color-bg) px-3 py-2 text-xs shadow-md"
    >
      <p className="text-(--color-fg-secondary)">{date}</p>
      <p className="mt-0.5 font-medium tabular-nums">{detail}</p>
    </div>
  );
}

function formatBucketDates({ start, end }: ChartBucket) {
  const formatter = end - start < day ? fullDateTime : fullDate;
  // The API's end timestamp is exclusive and scrobbles have second precision.
  return formatter.formatRange(start, end - 1000);
}

function InterestChart({ data }: { data: InterestBucket[] }) {
  const gradientId = useId();
  const buckets: ChartBucket[] = data.map((bucket) => {
    const start = Date.parse(bucket.bucket_start);
    const end = Date.parse(bucket.bucket_end);
    return {
      start,
      end,
      time: start + (end - start) / 2,
      count: bucket.listen_count,
    };
  });
  const first = buckets[0];
  const last = buckets[buckets.length - 1];
  const { start } = first;
  const { end } = last;
  const lastIncludedSecond = end - 1000;
  const endLabel =
    fullDate.format(lastIncludedSecond) === fullDate.format(Date.now())
      ? "Today"
      : "End of range";
  const chartData: ChartPoint[] = [
    { time: start, count: first.count, label: "First listen", date: start },
    ...buckets,
    { time: end, count: last.count, label: endLabel, date: lastIncludedSecond },
  ];
  const { ticks, formatTick } = timeAxis(start, end);

  return (
    <AreaChart
      responsive
      className="size-full"
      aria-label={title}
      data={chartData}
      margin={{ top: 6, right: 6, bottom: 0, left: 6 }}
    >
      <defs>
        <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
          <stop offset="5%" stopColor={color} stopOpacity={0.5} />
          <stop offset="95%" stopColor={color} stopOpacity={0} />
        </linearGradient>
      </defs>
      <XAxis
        dataKey="time"
        type="number"
        scale="time"
        domain={[start, end]}
        ticks={ticks}
        tickFormatter={formatTick}
        interval="preserveStart"
        minTickGap={20}
        axisLine={false}
        tickLine={false}
        tickMargin={9}
        height={27}
        tick={{ fill: "var(--color-fg-secondary)", fontSize: 11 }}
      />
      <CartesianGrid
        horizontal={false}
        syncWithTicks
        stroke="var(--color-fg-secondary)"
        strokeOpacity={0.18}
      />
      <Tooltip
        content={InterestTooltip}
        cursor={false}
        isAnimationActive={false}
        offset={12}
      />
      <Area
        dataKey="count"
        type="monotoneX"
        stroke={color}
        fill={`url(#${gradientId})`}
        strokeWidth={2}
        isAnimationActive={false}
        dot={false}
        activeDot={{
          r: 4,
          fill: color,
          stroke: "var(--color-bg-secondary)",
          strokeWidth: 2,
        }}
      />
      <ReferenceDot
        x={start}
        y={first.count}
        r={3}
        fill={color}
        stroke="none"
      />
    </AreaChart>
  );
}

export default function InterestGraph({
  buckets: defaultBuckets = 24,
  type,
  id,
}: Props) {
  const [selectedBuckets, setSelectedBuckets] = useState<number>();
  const buckets = selectedBuckets ?? defaultBuckets;
  const args = { buckets, type, id };
  const { isPending, isError, isPlaceholderData, data, error } = useQuery({
    queryKey: ["interest", args],
    queryFn: () => getInterest(args),
    placeholderData: (previousData, previousQuery) => {
      const previousArgs = previousQuery?.queryKey[1];
      if (
        typeof previousArgs === "object" &&
        previousArgs.type === type &&
        previousArgs.id === id
      ) {
        return previousData;
      }
    },
  });

  if (isPending) {
    return <InterestGraphSkeleton />;
  }

  return (
    <div className={graphClass}>
      <div className="flex items-center justify-between gap-2 pr-2">
        <CardHeader isOffset>{title}</CardHeader>
        <label className="mb-1 flex items-center gap-2 text-xs color-fg-secondary">
          Detail
          <select
            className="rounded border border-(--color-bg-tertiary) px-1.5 py-0.5"
            value={buckets}
            onChange={(event) => setSelectedBuckets(Number(event.target.value))}
          >
            {!bucketPresets.includes(defaultBuckets) && (
              <option value={defaultBuckets}>{defaultBuckets}</option>
            )}
            {bucketPresets.map((preset) => (
              <option key={preset} value={preset}>
                {preset}
              </option>
            ))}
          </select>
        </label>
      </div>
      <div className={cardClass} aria-busy={isPlaceholderData}>
        {!isError && data.some((bucket) => bucket.listen_count > 0) ? (
          <InterestChart data={data} />
        ) : (
          <p
            className={`grid h-full place-items-center text-sm ${isError ? "error" : "color-fg-secondary"}`}
          >
            {isError ? `Error: ${error.message}` : "No scrobbles yet"}
          </p>
        )}
      </div>
    </div>
  );
}

export function InterestGraphSkeleton() {
  return (
    <div className={graphClass}>
      <CardHeader isOffset>{title}</CardHeader>
      <div className={`${cardClass} grid place-items-center`}>
        <div className="w-full h-3/4 bg rounded-(--border-radius) animate-pulse" />
      </div>
    </div>
  );
}
