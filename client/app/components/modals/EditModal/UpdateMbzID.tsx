import { updateMbzId } from "api/api";
import { useState } from "react";
import { AsyncButton } from "~/components/AsyncButton";
import SubHeader from "~/components/primitives/SubHeader";

interface Props {
  type: string;
  id: number;
  onSuccess?: () => void;
}

export default function UpdateMbzID({ type, id, onSuccess }: Props) {
  const [err, setError] = useState<string | undefined>();
  const [input, setInput] = useState("");
  const [loading, setLoading] = useState(false);
  const [success, setSuccess] = useState("");

  const handleUpdateMbzID = async () => {
    setError(undefined);
    setSuccess("");
    const mbid = input.trim();
    if (mbid === "") {
      setError("no input");
      return;
    }
    setLoading(true);
    try {
      const response = await updateMbzId(type, id, mbid);
      if (!response.ok) {
        const { error } = await response.json();
        throw new Error(error);
      }
      if (onSuccess) {
        onSuccess();
      } else {
        setSuccess("successfully updated MusicBrainz ID");
      }
    } catch (error) {
      setError(
        error instanceof Error ? error.message : "Could not update MusicBrainz ID",
      );
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="w-full">
      <SubHeader>Update MusicBrainz ID</SubHeader>
      <div className="flex gap-2 max-w-[500px]">
        <input
          type="text"
          aria-label="MusicBrainz ID"
          placeholder="Update MusicBrainz ID"
          className="fg bg rounded-md p-3 grow min-w-0"
          value={input}
          onChange={(e) => setInput(e.target.value)}
        />
        <AsyncButton loading={loading} onClick={handleUpdateMbzID}>
          Submit
        </AsyncButton>
      </div>
      {err && <p className="error" role="alert">{err}</p>}
      {success && <p className="success" role="status">{success}</p>}
    </div>
  );
}
