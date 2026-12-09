import ItemStatusLabels from "./primitives/ItemStatusLabels";
import React from "react";
import { Link } from "react-router";

import type { SimpleArtists } from "api/api";

type ArtistLinksProps = {
  artists: SimpleArtists[];
  linked?: boolean;
};

const ArtistLinks: React.FC<ArtistLinksProps> = ({ artists, linked = true }) => {
  return (
    <>
      {artists.map((artist, index) => (
        <span key={artist.id} className="color-fg-secondary">
          {linked ? (
            <Link
              className="hover:text-(--color-fg-tertiary)"
              to={`/artist/${artist.id}`}
            >
              {artist.name}
            </Link>
          ) : artist.name}
          <ItemStatusLabels status={artist} />
          {index < artists.length - 1 ? ", " : ""}
        </span>
      ))}
    </>
  );
};

export default ArtistLinks;
