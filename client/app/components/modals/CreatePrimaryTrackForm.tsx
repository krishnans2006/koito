import { useState, type FormEvent } from "react";
import { createPrimaryTrack } from "api/api";

const inputClass = "fg bg rounded p-2 w-full";

export default function CreatePrimaryTrackForm({
  sourceId,
  title,
  onCancel,
}: {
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
      const track = await createPrimaryTrack(sourceId, {
        title: field("title"),
        mbid: field("recording-mbid") || undefined,
        album: {
          name: field("album"),
          mbid: field("album-mbid") || undefined,
        },
        artists,
      });
      window.location.assign(`/track/${track.id}`);
    } catch (error) {
      setError(error instanceof Error ? error.message : "Could not create the primary track");
      setSaving(false);
    }
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-3">
      <label>
        Track title
        <input autoFocus required name="title" defaultValue={title} className={inputClass} />
      </label>
      <label>
        MusicBrainz recording ID (optional)
        <input name="recording-mbid" className={inputClass} />
      </label>
      <fieldset className="flex flex-col gap-2">
        <legend>Album</legend>
        <label>
          Album title
          <input name="album" placeholder="Keep the original album" className={inputClass} />
        </label>
        <label>
          MusicBrainz release ID (optional)
          <input name="album-mbid" className={inputClass} />
        </label>
      </fieldset>
      <fieldset className="flex flex-col gap-2">
        <legend>Artist credits</legend>
        <p>Leave these fields blank to keep the original credits.</p>
        {Array.from({ length: artistFields }, (_, i) => (
          <div key={i} className="grid gap-2 sm:grid-cols-2">
            <label>
              Artist {i + 1}
              <input name={`artist-${i}`} className={inputClass} />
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
      <div className="flex items-center gap-3">
        <button type="submit" className="large-button" disabled={saving}>
          {saving ? "Creating…" : "Create and map"}
        </button>
        <button type="button" className="underline" disabled={saving} onClick={onCancel}>
          Back
        </button>
      </div>
      {error && <p className="error" role="alert">{error}</p>}
    </form>
  );
}
