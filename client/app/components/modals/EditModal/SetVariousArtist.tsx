import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getAlbum } from "api/api";
import { useRevalidator } from "react-router";
import SubHeader from "~/components/primitives/SubHeader";

interface Props {
  id: number;
}

export default function SetVariousArtists({ id }: Props) {
  const queryClient = useQueryClient();
  const { revalidate } = useRevalidator();
  const albumQueryKey = ["get-album", id];

  const { isPending, isError, data, error } = useQuery({
    queryKey: albumQueryKey,
    queryFn: () => getAlbum(id),
  });

  const update = useMutation({
    scope: { id: `album-various-artists-${id}` },
    mutationFn: async (isVariousArtists: boolean) => {
      const response = await fetch(`/apis/web/v1/album/${id}`, {
        method: "PATCH",
        body: JSON.stringify({ is_various_artists: isVariousArtists }),
        headers: {
          "Content-Type": "application/json",
        },
      });
      if (!response.ok) {
        const { error } = await response.json();
        throw new Error(error);
      }
    },
    onSuccess: async () => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: albumQueryKey }),
        queryClient.invalidateQueries({ queryKey: ["top/albums"] }),
        queryClient.invalidateQueries({ queryKey: ["maintenance-items"] }),
        revalidate(),
      ]);
    },
  });

  if (isError) {
    return <p className="error">Error: {error.message}</p>;
  }
  if (isPending) {
    return <p>Loading...</p>;
  }

  return (
    <div className="w-full">
      <SubHeader>Mark as Various Artists</SubHeader>
      <div className="flex flex-col gap-4">
        <select
          name="mark-various-artists"
          id="mark-various-artists"
          className="w-30 px-3 py-2 rounded-md"
          disabled={update.isPending}
          value={String(
            update.isPending ? update.variables : data.is_various_artists,
          )}
          onChange={(e) => update.mutate(e.target.value === "true")}
        >
          <option value="true">True</option>
          <option value="false">False</option>
        </select>
        {update.error && (
          <p className="error" role="alert">{update.error.message}</p>
        )}
        {update.isSuccess && (
          <p className="success" role="status">Successfully updated album</p>
        )}
      </div>
    </div>
  );
}
