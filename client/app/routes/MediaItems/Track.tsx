import { Link, useLoaderData, type LoaderFunctionArgs } from "react-router";
import {
  getTrackMappings,
  mergeTracks,
  type Album,
  type Track,
} from "api/api";
import LastPlayed from "~/components/LastPlayed";
import MediaLayout from "./MediaLayout";
import ActivityGrid from "~/components/ActivityGrid";
import InterestGraph from "~/components/InterestGraph";

export async function clientLoader({ params }: LoaderFunctionArgs) {
  const res = await fetch(`/apis/web/v1/track/${params.id}`);
  if (!res.ok) {
    throw new Response("Failed to load track", { status: res.status });
  }
  const track: Track = await res.json();
  const [albumResponse, mappings] = await Promise.all([
    fetch(`/apis/web/v1/album/${track.album_id}`),
    getTrackMappings(track.id),
  ]);
  if (!albumResponse.ok) {
    throw new Response("Failed to load album for track", {
      status: albumResponse.status,
    });
  }
  const album: Album = await albumResponse.json();
  return { track, album, mappings };
}

export default function Track() {
  const { track, album, mappings } = useLoaderData<typeof clientLoader>();
  const mapping = mappings.find((m) => m.track_id === track.id);
  const primaryID = mapping?.primary_track_id ?? track.id;

  return (
    <MediaLayout
      type="Track"
      title={track.title}
      img={track.image}
      id={track.id}
      hidden={track.hidden}
      rank={track.all_time_rank}
      musicbrainzId={track.musicbrainz_id}
      timeListened={track.time_listened}
      listenCount={track.listen_count}
      firstListen={track.first_listen}
      imgItemId={track.album_id}
      mergeFunc={mergeTracks}
      trackMappings={mappings}
      mergeCleanerFunc={(r, id) => {
        r.albums = [];
        r.artists = [];
        for (let i = 0; i < r.tracks.length; i++) {
          if (r.tracks[i].id === id) {
            r.tracks.splice(i, 1);
          }
        }
        return r;
      }}
      subContent={
        <>
          {mapping && (
            <p>
              Mapped to{" "}
              <Link className="hover:underline" to={`/track/${primaryID}`}>
                {mapping.primary_track_title}
              </Link>
            </p>
          )}
          {track.artists.length > 0 && (
            <p>
              By{" "}
              {track.artists.map((artist, i) => (
                <span key={artist.id}>
                  {i > 0 && i !== track.artists.length - 1 && ", "}
                  {i === track.artists.length - 1 && track.artists.length > 1
                    ? " and "
                    : ""}
                  <Link className="hover:underline" to={`/artist/${artist.id}`}>
                    {artist.name}
                  </Link>
                </span>
              ))}
            </p>
          )}
          <p>
            Appears on{" "}
            <Link className="hover:underline" to={`/album/${track.album_id}`}>
              {album.title}
            </Link>
          </p>
        </>
      }
    >
      <div className="flex flex-col gap-10 md:gap-20 mt-14">
        <div className="min-w-[350px] flex-1">
          <LastPlayed limit={11} trackId={primaryID} showNowPlaying />
        </div>
        <div className="flex flex-wrap gap-10">
          <InterestGraph type="track" id={primaryID} />
          <ActivityGrid configurable trackId={primaryID} />
        </div>
      </div>
    </MediaLayout>
  );
}
