import { useState, type FormEvent } from "react";
import { createPrimaryItem, type ItemType } from "api/api";

const inputClass = "fg bg rounded p-2 w-full";

export default function CreatePrimaryItemForm({
  type,
  sourceId,
  title,
  onCancel,
}: {
  type: ItemType;
  sourceId: number;
  title: string;
  onCancel: () => void;
}) {
  const [artistFields, setArtistFields] = useState(1);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string>();

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(undefined);
    setSaving(true);
    const data = new FormData(event.currentTarget);
    const field = (name: string) => String(data.get(name) ?? "").trim();
    const artists = Array.from({ length: artistFields }, (_, i) => ({
      name: field(`artist-${i}`),
      mbid: field(`artist-mbid-${i}`) || undefined,
    })).filter(({ name, mbid }) => name || mbid);

    try {
      const { ids } = await createPrimaryItem(type, sourceId, {
        name: field("name") || undefined,
        mbid: field("mbid") || undefined,
        album: type === "track" ? { name: field("album"), mbid: field("album-mbid") || undefined } : undefined,
        artists: type === "album" ? undefined : artists,
      });
      if (type === "artist") {
        window.location.reload();
      } else {
        window.location.assign(`/${type}/${ids[0]}`);
      }
    } catch (error) {
      setError(error instanceof Error ? error.message : `Could not create the primary ${type}`);
      setSaving(false);
    }
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-3">
      {type !== "artist" && (
        <>
          <label>
            {type === "track" ? "Track title" : "Album title"}
            <input autoFocus name="name" defaultValue={type === "track" ? title : undefined} className={inputClass} />
          </label>
          <label>
            MusicBrainz {type === "track" ? "recording" : "release"} ID (optional)
            <input name="mbid" className={inputClass} />
          </label>
        </>
      )}
      {type === "track" && (
        <fieldset className="flex flex-col gap-2">
          <legend>Album</legend>
          <label>
            Album title
            <input
              name="album"
              placeholder="Keep the original album"
              className={inputClass}
            />
          </label>
          <label>
            MusicBrainz release ID (optional)
            <input name="album-mbid" className={inputClass} />
          </label>
        </fieldset>
      )}
      {type !== "album" && (
        <fieldset className="flex flex-col gap-2">
          <legend>Artist credits</legend>
          <p>
            {type === "track"
              ? "Leave these fields blank to keep the original credits."
              : "Enter one artist per row. Koito reuses artists with matching names or MusicBrainz IDs."}
          </p>
          {Array.from({ length: artistFields }, (_, i) => (
            <div key={i} className="grid gap-2 sm:grid-cols-2">
              <label>
                Artist {i + 1}
                <input autoFocus={type === "artist" && i === 0} name={`artist-${i}`} className={inputClass} />
              </label>
              <label>
                MusicBrainz artist ID (optional)
                <input name={`artist-mbid-${i}`} className={inputClass} />
              </label>
            </div>
          ))}
          <button type="button" className="self-start underline" onClick={() => setArtistFields((count) => count + 1)}>
            Add another artist
          </button>
        </fieldset>
      )}
      <div className="flex items-center gap-3">
        <button type="submit" className="large-button" disabled={saving}>
          {saving ? "Saving…" : "Create and map"}
        </button>
        <button type="button" className="underline" disabled={saving} onClick={onCancel}>
          Back
        </button>
      </div>
      {error && <p className="error" role="alert">{error}</p>}
    </form>
  );
}
