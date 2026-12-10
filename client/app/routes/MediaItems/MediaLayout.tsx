import ItemStatusLabels from "~/components/primitives/ItemStatusLabels";
import React, { useEffect, useState } from "react";
import { average } from "color.js";
import {
  mapItem,
  setItemHidden,
  type ImageList,
  type SearchResponse,
  type ItemMapping,
  type ItemStatus,
  type ItemType,
} from "api/api";
import ImageDropHandler from "~/components/ImageDropHandler";
import {
  Edit,
  Eye,
  EyeOff,
  ImageIcon,
  Link2,
  Merge,
  Plus,
  Trash,
} from "lucide-react";
import { useAppContext } from "~/providers/AppProvider";
import MergeModal from "~/components/modals/MergeModal";
import ImageReplaceModal from "~/components/modals/ImageReplaceModal";
import DeleteModal from "~/components/modals/DeleteModal";
import EditModal from "~/components/modals/EditModal/EditModal";
import AddListenModal from "~/components/modals/AddListenModal";
import MbzIcon from "~/components/icons/MbzIcon";
import { timeListenedString } from "~/utils/utils";
import { Link } from "react-router";
import useWindowWidth from "~/hooks/useWindowWidth";

export function MediaGraphs({ children }: { children: React.ReactNode }) {
  return (
    <div className="@container/graphs">
      <div className="grid grid-cols-1 items-start justify-items-center gap-8 md:gap-10 @[1240px]/graphs:grid-cols-[550px_minmax(0,1fr)] @[1240px]/graphs:justify-items-start @[1240px]/graphs:gap-6 @[1240px]/graphs:[&_.card]:h-[200px]">
        {children}
      </div>
    </div>
  );
}

export type MergeFunc = (
  from: number,
  to: number,
  replaceImage: boolean,
) => Promise<Response>;
export type MergeSearchCleanerFunc = (
  r: SearchResponse,
  id: number,
) => SearchResponse;

interface Props {
  type: "Track" | "Album" | "Artist";
  title: string;
  img: ImageList;
  id: number;
  hidden?: boolean;
  status: ItemStatus;
  rank: number;
  musicbrainzId: string;
  listenCount: number;
  timeListened: number;
  firstListen: number; // unix
  imgItemId: number;
  mergeFunc: MergeFunc;
  mappings: ItemMapping[];
  mergeCleanerFunc: MergeSearchCleanerFunc;
  children: React.ReactNode;
  subContent: React.ReactNode;
}

export default function MediaLayout(props: Props) {
  const [bgColor, setBgColor] = useState<string>("(--color-bg)");
  const [itemAction, setItemAction] = useState<"merge" | "map" | null>(null);
  const [deleteModalOpen, setDeleteModalOpen] = useState(false);
  const [imageModalOpen, setImageModalOpen] = useState(false);
  const [renameModalOpen, setRenameModalOpen] = useState(false);
  const [addListenModalOpen, setAddListenModalOpen] = useState(false);
  const [savingVisibility, setSavingVisibility] = useState(false);
  const [visibilityError, setVisibilityError] = useState("");
  const { user } = useAppContext();
  const itemType = props.type.toLowerCase() as ItemType;
  const mappings = props.mappings.filter((mapping) => mapping.item_id === props.id);
  const VisibilityIcon = props.hidden ? Eye : EyeOff;
  const visibilityAction = props.hidden ? "Show to guests" : "Hide from guests";

  async function toggleVisibility() {
    setSavingVisibility(true);
    setVisibilityError("");
    try {
      const response = await setItemHidden(
        itemType,
        props.id,
        !props.hidden,
      );
      if (!response.ok) {
        const { error } = await response.json();
        throw new Error(error);
      }
      window.location.reload();
    } catch (error) {
      setVisibilityError(
        error instanceof Error ? error.message : "Could not update visibility",
      );
      setSavingVisibility(false);
    }
  }

  useEffect(() => {
    average(props.img.xs, { amount: 1 }).then((color) => {
      setBgColor(`rgba(${color[0]},${color[1]},${color[2]},0.2)`);
    });
  }, [props.img]);

  const replaceImageCallback = () => {
    window.location.reload();
  };

  const title = `${props.title} - Koito`;

  const mobileIconSize = 22;
  const normalIconSize = 30;

  let vw = useWindowWidth();

  let iconSize = vw > 768 ? normalIconSize : mobileIconSize;

  const mobileTopMarginClass =
    user || props.musicbrainzId != null ? "mt-12" : "mt-4";

  const headersizeclass =
    props.title.length > 28 ? "text-2xl lg:text-5xl" : "text-3xl lg:text-7xl";

  return (
    <main
      className="w-full flex flex-col grow"
      style={{
        background: `linear-gradient(to bottom, ${bgColor}, transparent 800px)`,
      }}
    >
      <ImageDropHandler
        itemType={props.type.toLowerCase() === "artist" ? "artist" : "album"}
        onComplete={replaceImageCallback}
      />
      <title>{title}</title>
      <meta property="og:title" content={title} />
      <meta name="description" content={title} />
      <div
        className={`mx-auto w-19/20 sm:w-auto sm:mx-10 sm:ml-10 ${mobileTopMarginClass} sm:mt-12`}
      >
        <div className="flex gap-8 flex-wrap md:flex-nowrap relative sm:mb-6">
          <div className="flex flex-col justify-around">
            <img
              fetchPriority="high"
              style={{ zIndex: 5 }}
              src={props.img.large}
              srcSet={`${props.img.large} 1x, ${props.img.xl} 2x`}
              sizes="(max-width: 480px) 280px, 385px"
              alt={props.title}
              className="md:w-[385px] rounded-(--border-radius) border w-[280px] h-[280px] h-auto"
            />
          </div>
          <div className="flex flex-col items-start">
            <h3>{props.type}</h3>
            <div className="flex">
              <h5
                className={`mt-2 sm:mt-4 mb-1 sm:mb-3 font-semibold ${headersizeclass}`}
              >
                {props.title}
                <ItemStatusLabels status={props.status} />
                <span className="text-xl font-medium text-(--color-fg-secondary) pl-2">
                  {props.rank !== 0 && "#" + props.rank}
                </span>
              </h5>
            </div>
            <div className="flex flex-col gap-1.5 items-start">
              {mappings.length > 0 && (
                <p>
                  Mapped to{" "}
                  {mappings.map((mapping, index) => (
                    <span key={mapping.primary_id}>
                      {index > 0 && ", "}
                      <Link className="hover:underline" to={`/${itemType}/${mapping.primary_id}`}>
                        {mapping.primary_title}
                        <ItemStatusLabels status={mapping.primary_status} />
                      </Link>
                    </span>
                  ))}
                </p>
              )}
              {props.subContent}
              {visibilityError && (
                <p className="error" role="alert">{visibilityError}</p>
              )}
              {props.listenCount > 0 && (
                <p>
                  {props.listenCount} play{props.listenCount > 1 ? "s" : ""}
                </p>
              )}
              {props.timeListened !== 0 && (
                <p title={Math.floor(props.timeListened / 60 / 60) + " hours"}>
                  {timeListenedString(props.timeListened)}
                </p>
              )}
              {props.firstListen > 0 && (
                <p title={new Date(props.firstListen * 1000).toLocaleString()}>
                  Listening since{" "}
                  {new Date(props.firstListen * 1000).toLocaleDateString()}
                </p>
              )}
            </div>
          </div>
          <div className="absolute left-1 sm:right-10 sm:left-auto -top-9 sm:top-0 flex gap-3 items-center">
            {props.musicbrainzId && (
              <Link
                title="View on MusicBrainz"
                target="_blank"
                to={`https://musicbrainz.org/${props.type.toLowerCase()}/${
                  props.musicbrainzId
                }`}
              >
                <MbzIcon size={iconSize} hover />
              </Link>
            )}
            {user && (
              <>
                {props.type === "Track" && (
                  <>
                    <button
                      title="Add Listen"
                      className="hover:cursor-pointer"
                      onClick={() => setAddListenModalOpen(true)}
                    >
                      <Plus
                        size={iconSize}
                        className="hover:stroke-(--color-fg-secondary)"
                      />
                    </button>
                    <AddListenModal
                      open={addListenModalOpen}
                      setOpen={setAddListenModalOpen}
                      trackid={props.id}
                    />
                  </>
                )}
                <button
                  title="Edit Item"
                  className="hover:cursor-pointer"
                  onClick={() => setRenameModalOpen(true)}
                >
                  <Edit
                    size={iconSize}
                    className="hover:stroke-(--color-fg-secondary)"
                  />
                </button>

                {props.type !== "Track" && (
                  <button
                    title="Replace Image"
                    className="hover:cursor-pointer"
                    onClick={() => setImageModalOpen(true)}
                  >
                    <ImageIcon
                      size={iconSize}
                      className="hover:stroke-(--color-fg-secondary)"
                    />
                  </button>
                )}
                <button
                  title="Merge Items"
                  className="hover:cursor-pointer"
                  onClick={() => setItemAction("merge")}
                >
                  <Merge
                    size={iconSize}
                    className="hover:stroke-(--color-fg-secondary)"
                  />
                </button>
                <button
                  title={`Map ${props.type}s`}
                  className="hover:cursor-pointer"
                  onClick={() => setItemAction("map")}
                >
                  <Link2
                    size={iconSize}
                    className="hover:stroke-(--color-fg-secondary)"
                  />
                </button>
                <button
                  type="button"
                  title={visibilityAction}
                  aria-label={visibilityAction}
                  className="hover:cursor-pointer disabled:opacity-50"
                  disabled={savingVisibility}
                  onClick={toggleVisibility}
                >
                  <VisibilityIcon
                    size={iconSize}
                    className="hover:stroke-(--color-fg-secondary)"
                  />
                </button>
                <button
                  title="Delete Item"
                  className="hover:cursor-pointer"
                  onClick={() => setDeleteModalOpen(true)}
                >
                  <Trash
                    size={iconSize}
                    className="hover:stroke-(--color-fg-secondary)"
                  />
                </button>
                <EditModal
                  open={renameModalOpen}
                  setOpen={setRenameModalOpen}
                  type={props.type.toLowerCase()}
                  id={props.id}
                />
                <ImageReplaceModal
                  open={imageModalOpen}
                  setOpen={setImageModalOpen}
                  id={props.imgItemId}
                  musicbrainzId={props.musicbrainzId}
                  type={props.type === "Track" ? "Album" : props.type}
                />
                {itemAction && (
                  <MergeModal
                    key={`${props.id}-${itemAction}`}
                    currentTitle={props.title}
                    mergeFunc={
                      itemAction === "map"
                        ? (from, to) => mapItem(itemType, from, to)
                        : props.mergeFunc
                    }
                    mappings={itemAction === "map" ? props.mappings : undefined}
                    mergeCleanerFunc={props.mergeCleanerFunc}
                    type={props.type}
                    currentId={props.id}
                    onClose={() => setItemAction(null)}
                  />
                )}
                <DeleteModal
                  open={deleteModalOpen}
                  setOpen={setDeleteModalOpen}
                  title={props.title}
                  id={props.id}
                  type={itemType}
                />
              </>
            )}
          </div>
        </div>
        {props.children}
      </div>
    </main>
  );
}
