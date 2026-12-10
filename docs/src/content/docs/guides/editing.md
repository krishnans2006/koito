---
title: Editing Data
description: How to edit artist, album, and track information in your Koito instance.
---

In order to start editing information on your Koito instance, you need to be logged in. See the [Setting up the Scrobber](/guides/scrobbler) guide if you need to log in for the first time.

Once logged in, navigate to the page of the item you want to edit. For this example, we will use the fantastic Korean dream pop group OurR's track [Bloom](https://www.youtube.com/watch?v=USHrBJRmF-o).
When you are logged in and on an artist, album, or track page, you will see the editing options on the top right.

![A Koito page for the track Bloom by OurR, showing the editing options](../../../assets/ourr_bloom.png)

#### Editing

The first option from the left is the edit menu. The edit menu lets you edit things like aliases, artists, and MusicBrainz IDs.

![a menu showing editing options](../../../assets/edit_menu.png)

In the alias manager section, we can add and remove aliases, as well as set an alias as "primary" to use it as the display name of the item. Secondary track aliases help you find a track in search. Track title matching during scrobble submission uses the primary title. Adding a track alias leaves the scrobbles on their original tracks.

We can also add and remove artist associations, as well as update the MusicBrainz ID of the item. Note that MusicBrainz IDs for items must be unique among other items of the same type (artists, albums, and tracks).

For artists and albums, similar editing options will be shown.

#### Editing Images

The easiest way to replace an image is to simply drag an image file from your computer onto the page of the artist, album, or track you want to change the image for. This only works when you are logged in.

The other way to replace images is using the Replace Image option, which is the second editing option in the list, to provide a URL to the image you want to use.

Note that you can only edit images on an artist or album page, as the image shown for a track is the same as the image of the album it belongs to.

#### Mapping Items

Open **Map Tracks**, **Map Albums**, or **Map Artists** on the page you want to use as primary. Search for the other item, select it, and confirm the mapping. You can reverse the direction before saving.

To give an album a corrected title, open **Map Albums** on the original album, choose **Create primary album**, and enter the title. The new album gets the original album's artist credits. Tracks from the original album display under the primary album automatically.

To replace a combined artist credit, open **Map Artists** on the original artist and choose **Create or map primary artists**. Enter one artist per row and add rows as needed. Koito reuses artists with matching names or MusicBrainz IDs. Each target artist is credited on all affected tracks and albums, and each play counts once per credited artist. Use **Unmap** next to a target to remove that credit mapping. Removing the last target restores the original credit.

To create a primary track, open **Map Tracks** on the original track and choose **Create primary track**. Leave the album and artist fields blank to keep the original credits. Artist credits entered for the track apply to the track and to any new album created by the form. The new track starts with no scrobbles of its own and can be selected as the primary for additional mappings.

All three forms accept MusicBrainz IDs. An existing ID selects the corresponding item in Koito. To create an item with a new ID, enter its name or title alongside the ID.

Koito groups existing and future scrobbles under the primary item in history, activity, and rankings. An album mapping moves the displayed tracks to the primary album. An artist mapping updates the displayed credits on their tracks and albums. When all three mappings apply, Koito uses the primary track first, then resolves its album and artist credits. Each play keeps the duration and stored track of the version you listened to.

Before saving an album or artist mapping, check the preview for the tracks and plays it affects. The play count includes scrobbles mapped into those tracks. Tracks whose primary takes them elsewhere are listed with links to their mappings. You can save a mapping that affects zero plays today for future scrobbles.

The original item's page is still available by its ID. Open the mapping menu and click **Unmap** next to a mapping to restore the original display. Remove an item's mappings before merging it into another item. A primary item can receive permanent merges and keep its mappings. Mappings are stored in the SQLite database. Koito's JSON scrobble export contains the original plays, so re-create the mappings after importing that export into another instance.

If you remove the last mapping from a primary track with no plays of its own, it drops out of ordinary search. Album and artist search use active tracks and their credits. You can still open the stored items by ID or find them in the mapping editor.

#### Merging Items

Koito allows you to merge two items, which means that all of that item's children (for artists: albums, tracks and listens; for albums: tracks and listens; etc.) will be assigned to a different item, and the old item will be deleted.

For this example, we will use the incredible track [Tsumugu](https://www.youtube.com/watch?v=NDwqZIXOvKw) by the Japanese artist とた (Tota). Here we can see there two versions of the track, one in Japanese and one romanized. I only want to keep the Japanese one. So, just navigate to the page for the Japanese-titled track, open the Merge Items menu (the third editing option), search for the track we want to be merged, and click "Merge Items". A text will appear in the UI to clarify which track is the primary and which will be merged into it.

![a menu preparing for the track Tsumugu to be merged into 紡ぐ](../../../assets/merge.png)

If we wanted to merge the other way, and only keep the romanized track, just click the "Reverse merge order" checkbox.

If you are ever confused which item will be kept and which will be dissolved, just remember that by default, **the page you are on is the item that will be kept**.

Once merged, the stored listen activity for Tsumugu is assigned to 紡ぐ. Future scrobbles go through normal track matching and can recreate the old track.

![an activity heatmap showing more listens than were previously there](../../../assets/merged_activity.png)

You can also search for items when merging by their ID using the format `id:1234`.

:::danger

Merge operations are irreversible. Make sure you have the right items selected before you merge them.

:::

#### Hiding Items

When logged in, use **Hide from guests** on an artist, album, or track page. Guests won't see the item in search, history, charts, or activity. Logged-in users still see the full history. To undo it, choose **Show to guests** on the same page.

Hiding an album also hides its tracks. Hiding an artist hides every album and track they are credited on, including the other tracks on those albums. If you hide a mapped track, album, or artist, its plays are removed from the public group. Hiding the primary item hides the entire group.

Hide applies to existing and future scrobbles and preserves the original records. The **All Time Stats** card may still include hidden activity in its totals. Rankings and other views with item names follow guest visibility even when set to **All Time**.

#### Deleting Items

To delete an item, click the trash icon in the editing options. The confirmation shows how many stored scrobbles will be deleted, including any displayed under a mapping. An album labeled **No displayed tracks** can still hold the original tracks for scrobbles displayed elsewhere.

:::danger

Deleting items is irreversible.

:::
