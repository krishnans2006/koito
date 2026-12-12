import type { ItemStatus } from "api/api";
import { EyeOff, Link2, ListX, Unlink, type LucideIcon } from "lucide-react";

function StatusIcon({ icon: Icon, label }: { icon: LucideIcon; label: string }) {
  return (
    <span
      className="ml-1.5 inline-flex align-middle text-(--color-fg-secondary)"
      role="img"
      aria-label={label}
      title={label}
    >
      <Icon size={14} aria-hidden="true" />
    </span>
  );
}

export default function ItemStatusLabels({ status }: { status?: ItemStatus }) {
  if (!status) return null;

  return (
    <>
      {status.mapped && <StatusIcon icon={Link2} label="Mapped" />}
      {status.hidden_from_guests && (
        <StatusIcon icon={EyeOff} label="Hidden from guests" />
      )}
      {status.orphaned && <StatusIcon icon={Unlink} label="Orphaned" />}
      {status.no_displayed_tracks && (
        <StatusIcon icon={ListX} label="No displayed tracks" />
      )}
    </>
  );
}
