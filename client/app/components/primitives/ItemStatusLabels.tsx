import type { ItemStatus } from "api/api";

export default function ItemStatusLabels({ status }: { status?: ItemStatus }) {
  if (!status) return null;
  const labelClass = "ml-2 whitespace-nowrap text-xs font-normal text-(--color-fg-secondary)";

  return (
    <>
      {status.mapped && <span className={labelClass}>Mapped</span>}
      {status.hidden_from_guests && (
        <span className={labelClass} title="Hidden from guests">Hidden</span>
      )}
      {status.orphaned && <span className={labelClass}>Orphaned</span>}
      {status.no_displayed_tracks && <span className={labelClass}>No displayed tracks</span>}
    </>
  );
}
