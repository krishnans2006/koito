import { apiFetch, deleteItem, type ItemType } from "api/api";
import { useQuery } from "@tanstack/react-query";
import { AsyncButton } from "../AsyncButton";
import { Modal } from "./Modal";
import { useNavigate } from "react-router";
import { useState } from "react";
import SubHeader from "../primitives/SubHeader";

interface Props {
  open: boolean;
  setOpen: (open: boolean) => void;
  title: string;
  id: number;
  type: ItemType;
}

export default function DeleteModal({ open, setOpen, title, id, type }: Props) {
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string>();
  const navigate = useNavigate();
  const impact = useQuery({
    queryKey: ["delete-impact", type, id],
    queryFn: () => apiFetch<{ listen_count: number }>(`/apis/web/v1/${type}/${id}/delete-impact`),
    enabled: open,
    retry: false,
  });

  const doDelete = async () => {
    setLoading(true);
    setError(undefined);
    try {
      const response = await deleteItem(type, id);
      if (!response.ok) throw Error("Could not delete this item.");
      navigate(-1);
    } catch {
      setError("Could not delete this item.");
      setLoading(false);
    }
  };

  return (
    <Modal isOpen={open} onClose={() => setOpen(false)}>
      <SubHeader>Delete "{title}"?</SubHeader>
      <p>This action is irreversible.</p>
      <p role="status">
        {impact.isFetching ? "Counting stored scrobbles…" : impact.data
          ? `This will remove ${impact.data.listen_count.toLocaleString()} stored ${impact.data.listen_count === 1 ? "scrobble" : "scrobbles"}, including any displayed under a mapping.`
          : "The stored scrobble count is unavailable."}
      </p>
      {error && <p className="error" role="alert">{error}</p>}
      <div className="flex flex-col mt-3 items-center">
        <AsyncButton loading={loading} disabled={impact.isFetching} onClick={doDelete} danger>
          Yes, Delete It
        </AsyncButton>
      </div>
    </Modal>
  );
}
