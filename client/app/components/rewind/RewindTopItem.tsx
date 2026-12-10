import { Link } from "react-router";
import ItemStatusLabels from "../primitives/ItemStatusLabels";
import type { ItemStatus, ItemType, Ranked } from "api/api";
import Image from "../primitives/Image";

type TopItemProps<T> = {
  title: string;
  itemType: ItemType;
  imageSrc: string;
  items: Ranked<T>[];
  getLabel: (item: T) => string;
  includeTime?: boolean;
};

export function RewindTopItem<
  T extends ItemStatus & {
    id: string | number;
    listen_count: number;
    time_listened: number;
  },
>({ title, itemType, imageSrc, items, getLabel, includeTime }: TopItemProps<T>) {
  const [top, ...rest] = items;

  if (!top) return null;

  const topLabel = getLabel(top.item);
  const topLink = `/${itemType}/${top.item.id}`;
  const titlesizeclass =
    topLabel.length > 28 ? "text-xl lg:text-2xl" : "text-2xl lg:text-4xl";

  // const titlesizeclass = true ? "text-xl lg:text-2xl" : "text-2xl lg:text-4xl";

  return (
    <div className="flex flex-col sm:flex-row gap-5">
      <Link
        to={topLink}
        className="rewind-top-item-image min-w-[210px] self-start"
      >
        <Image size={210} src={imageSrc} alt={topLabel} />
      </Link>

      <div className="flex flex-col gap-1">
        <h5 className="-mb-1 uppercase text-(--color-fg-secondary)">{title}</h5>

        <div className="flex items-center gap-2">
          <div className="flex flex-col items-start mb-2">
            <h5
              className={`${titlesizeclass} font-semibold mb-2 mt-2 max-w-100 wrap-normal`}
            >
              <Link to={topLink} className="hover:underline">
                {topLabel}
              </Link>
              <ItemStatusLabels status={top.item} />
            </h5>
            <span className="text-(--color-fg-secondary) -mt-2 text-sm">
              {`${top.item.listen_count} plays`}
              {includeTime
                ? ` (${Math.floor(top.item.time_listened / 60)} minutes)`
                : ``}
            </span>
          </div>
        </div>

        {rest.map((e) => (
          <div key={e.item.id} className="text-sm max-w-90 wrap-normal">
            <Link to={`/${itemType}/${e.item.id}`} className="hover:underline">
              {getLabel(e.item)}
            </Link>
            <ItemStatusLabels status={e.item} />
            <span className="text-(--color-fg-secondary)">
              {` - ${e.item.listen_count} plays`}
              {includeTime
                ? ` (${Math.floor(e.item.time_listened / 60)} minutes)`
                : ``}
            </span>
          </div>
        ))}
      </div>
    </div>
  );
}
