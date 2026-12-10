import { useLoaderData, type LoaderFunctionArgs } from "react-router";
import TopTracks from "~/components/TopTracks";
import { getMappings, mergeArtists, type Artist } from "api/api";
import LastPlayed from "~/components/LastPlayed";
import MediaLayout from "./MediaLayout";
import ArtistAlbums from "~/components/ArtistAlbums";
import ActivityGrid from "~/components/ActivityGrid";
import { timeListenedString } from "~/utils/utils";
import InterestGraph from "~/components/InterestGraph";
import MediaItemNote from "~/components/MediaItemNote";

export async function clientLoader({ params }: LoaderFunctionArgs) {
  const [res, mappings] = await Promise.all([
    fetch(`/apis/web/v1/artist/${params.id}`),
    getMappings("artist", Number(params.id)),
  ]);
  if (!res.ok) {
    throw new Response("Failed to load artist", { status: res.status });
  }
  const artist: Artist = await res.json();
  return { artist, mappings };
}

export default function Artist() {
  const { artist, mappings } = useLoaderData<typeof clientLoader>();
  const primaryID =
    mappings.find((m) => m.item_id === artist.id)?.primary_id ?? artist.id;
  const period = "all_time";

  let index = artist.aliases.indexOf(artist.name);
  if (index !== -1) {
    artist.aliases.splice(index, 1);
  }

  return (
    <MediaLayout
      type="Artist"
      title={artist.name}
      img={artist.image}
      id={artist.id}
      hidden={artist.hidden}
      status={artist}
      rank={artist.all_time_rank}
      musicbrainzId={artist.musicbrainz_id}
      timeListened={artist.time_listened}
      listenCount={artist.listen_count}
      firstListen={artist.first_listen}
      imgItemId={artist.id}
      mergeFunc={mergeArtists}
      mappings={mappings}
      mergeCleanerFunc={(r, id) => {
        r.albums = [];
        r.tracks = [];
        for (let i = 0; i < r.artists.length; i++) {
          if (r.artists[i].id === id) {
            r.artists.splice(i, 1);
          }
        }
        return r;
      }}
      subContent={<></>}
    >
      <div className="flex flex-col gap-14">
        <div className="flex flex-col gap-10 md:gap-12 mt-8 max-w-[1400px]">
          <div className="flex gap-10 md:gap-20 flex-wrap xl:flex-nowrap items-start">
            <TopTracks
              limit={8}
              period={period}
              artistId={primaryID}
              showSeeMore
              className="max-w-[750px] lg:max-w-[450px]"
            />
            <div className="min-w-[350px] flex-1">
              <LastPlayed
                limit={11}
                artistId={primaryID}
                showNowPlaying
                showSeeMore
              />
            </div>
          </div>
          <div className="grid grid-cols-1 items-start gap-10 xl:grid-cols-[550px_minmax(0,1fr)] xl:gap-6">
            <InterestGraph type="artist" id={primaryID} />
            <ActivityGrid
              key={artist.id}
              artistId={primaryID}
              firstListen={artist.listen_count ? artist.first_listen : undefined}
            />
          </div>
        </div>
        <ArtistAlbums
          artistId={primaryID}
          name={artist.name}
          period="all_time"
        />
      </div>
    </MediaLayout>
  );
}
