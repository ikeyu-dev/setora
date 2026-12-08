"use client";

import { SpotifyPlayer } from "./spotify-player";
import { useEffect, useState } from "react";
import { duration, TrackSearch, type Track } from "./track-search";

type Entry = { entry_id: string; track_id: string; tags: string[] };
type Playlist = {
    id: string;
    name: string;
    description: string;
    revision: number;
    updated_at: string;
    tracks: Entry[];
};

const empty = {
    id: "",
    name: "",
    description: "",
    revision: 0,
    updated_at: "",
    tracks: [],
};

async function request(api: string, path: string, options: RequestInit = {}) {
    const response = await fetch(new URL(path, api), {
        ...options,
        credentials: "include",
    });
    if (!response.ok) {
        const error = await response.json().catch(() => null);
        throw new Error(error?.message ?? "操作を完了できませんでした。");
    }
    return response;
}

export function SetlistWorkspace({ api }: { api: string }) {
    const [list, setList] = useState<Playlist[]>([]);
    const [draft, setDraft] = useState<Playlist | null>(null);
    const [metadata, setMetadata] = useState<Record<string, Track>>({});
    const [dirty, setDirty] = useState(false);
    const [busy, setBusy] = useState(false);
    const [exportLink, setExportLink] = useState("");
    const [message, setMessage] = useState("");
    const [dragging, setDragging] = useState<string | null>(null);
    const [tag, setTag] = useState<Record<string, string>>({});

    useEffect(() => {
        const controller = new AbortController();
        request(api, "/api/playlists", { signal: controller.signal })
            .then((response) => response.json())
            .then(setList)
            .catch((error: Error) => {
                if (!controller.signal.aborted) setMessage(error.message);
            });
        return () => controller.abort();
    }, [api]);

    useEffect(() => {
        if (!dirty) return;
        function beforeUnload(event: BeforeUnloadEvent) {
            event.preventDefault();
        }
        window.addEventListener("beforeunload", beforeUnload);
        return () => window.removeEventListener("beforeunload", beforeUnload);
    }, [dirty]);

    function select(item: Playlist) {
        if (dirty && !window.confirm("未保存の変更を破棄しますか？")) return;
        setDraft(item);
        setDirty(false);
        setTag({});
        setMessage("");
    }

    const missing = draft
        ? [...new Set(draft.tracks.map((entry) => entry.track_id))]
              .filter((id) => !metadata[id])
              .join(",")
        : "";
    useEffect(() => {
        if (!missing) return;
        const controller = new AbortController();
        async function loadTracks() {
            const loaded: Record<string, Track> = {};
            for (const id of missing.split(",")) {
                try {
                    const response = await request(
                        api,
                        `/api/spotify/tracks/${encodeURIComponent(id)}`,
                        {
                            signal: controller.signal,
                        },
                    );
                    loaded[id] = await response.json();
                } catch {
                    if (!controller.signal.aborted)
                        setMessage(
                            "Spotifyの一部の曲情報を取得できませんでした。",
                        );
                    break;
                }
            }
            if (!controller.signal.aborted && Object.keys(loaded).length) {
                setMetadata((previous) => ({ ...previous, ...loaded }));
            }
        }
        void loadTracks();
        return () => controller.abort();
    }, [api, missing]);

    function edit(changes: Partial<Playlist>) {
        setDraft((current) => (current ? { ...current, ...changes } : current));
        setDirty(true);
    }

    async function save() {
        if (!draft || busy) return;
        setBusy(true);
        setMessage("");
        try {
            const path = draft.id
                ? `/api/playlists/${encodeURIComponent(draft.id)}`
                : "/api/playlists";
            const response = await request(api, path, {
                method: draft.id ? "PATCH" : "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({
                    name: draft.name,
                    description: draft.description,
                    tracks: draft.tracks,
                    revision: draft.revision,
                }),
            });
            const saved: Playlist = await response.json();
            setList((previous) => [
                saved,
                ...previous.filter((item) => item.id !== saved.id),
            ]);
            setDraft(saved);
            setDirty(false);
            setMessage("保存しました。");
        } catch (error) {
            setMessage(
                error instanceof Error
                    ? error.message
                    : "保存できませんでした。",
            );
        } finally {
            setBusy(false);
        }
    }

    async function remove() {
        if (
            !draft?.id ||
            busy ||
            !window.confirm(`「${draft.name}」を削除しますか？`)
        )
            return;
        setBusy(true);
        setMessage("");
        try {
            await request(
                api,
                `/api/playlists/${encodeURIComponent(draft.id)}`,
                { method: "DELETE" },
            );
            setList((previous) =>
                previous.filter((item) => item.id !== draft.id),
            );
            setDraft(null);
            setDirty(false);
        } catch (error) {
            setMessage(
                error instanceof Error
                    ? error.message
                    : "削除できませんでした。",
            );
        } finally {
            setBusy(false);
        }
    }

    async function exportSpotify() {
        if (!draft?.id || busy || dirty || !draft.tracks.length) return;
        setBusy(true);
        setMessage("");
        setExportLink("");
        try {
            const response = await fetch(
                new URL(
                    `/api/playlists/${encodeURIComponent(draft.id)}/export/spotify`,
                    api,
                ),
                {
                    method: "POST",
                    credentials: "include",
                },
            );
            const result = await response.json();
            if (result.spotify_url) {
                setExportLink(result.spotify_url);
                setMessage(
                    response.ok
                        ? `Spotifyに${result.added}曲を追加しました。`
                        : `Spotifyプレイリストは作成済みです。追加を確認できた曲: ${result.added}/${result.total}。`,
                );
            } else {
                setMessage(result.message ?? "エクスポートできませんでした。");
            }
        } catch {
            setMessage(
                "エクスポート結果を確認できませんでした。Spotify側の一覧を確認してください。",
            );
        } finally {
            setBusy(false);
        }
    }

    function move(index: number, target: number) {
        if (!draft || target < 0 || target >= draft.tracks.length) return;
        const tracks = [...draft.tracks];
        const [entry] = tracks.splice(index, 1);
        tracks.splice(target, 0, entry);
        edit({ tracks });
    }

    const reusedTags = [
        ...new Set(draft?.tracks.flatMap((entry) => entry.tags)),
    ];

    function updateTags(entry: Entry, tags: string[]) {
        if (draft)
            edit({
                tracks: draft.tracks.map((item) =>
                    item.entry_id === entry.entry_id ? { ...item, tags } : item,
                ),
            });
    }

    return (
        <section className="space-y-4">
            <h2 className="text-2xl font-semibold">セットリスト</h2>
            <button
                className="rounded border px-3 py-2"
                disabled={busy}
                onClick={() => select(empty)}
            >
                新規作成
            </button>
            <ul className="divide-y">
                {list.map((item) => (
                    <li
                        key={item.id}
                        className="py-2"
                    >
                        <button
                            disabled={busy}
                            className="underline"
                            onClick={() => select(item)}
                        >
                            {item.name}
                        </button>
                        <span className="ml-3">
                            {item.tracks.length}曲 ·{" "}
                            {new Date(item.updated_at).toLocaleString("ja-JP")}
                        </span>
                    </li>
                ))}
            </ul>
            {message && <p role="status">{message}</p>}
            {exportLink && (
                <a
                    href={exportLink}
                    className="underline"
                >
                    作成したSpotifyプレイリストを開く
                </a>
            )}
            {draft && (
                <div className="grid gap-8 md:grid-cols-2">
                    <fieldset disabled={busy}>
                        <TrackSearch
                            api={api}
                            added={
                                new Set(
                                    draft.tracks.map((entry) => entry.track_id),
                                )
                            }
                            onAdd={(track) => {
                                if (draft.tracks.length >= 200) {
                                    setMessage(
                                        "セトリには200曲まで登録できます。",
                                    );
                                    return;
                                }
                                setMetadata((previous) => ({
                                    ...previous,
                                    [track.id]: track,
                                }));
                                edit({
                                    tracks: [
                                        ...draft.tracks,
                                        {
                                            entry_id: crypto.randomUUID(),
                                            track_id: track.id,
                                            tags: [],
                                        },
                                    ],
                                });
                            }}
                        />
                    </fieldset>
                    <fieldset
                        className="space-y-4"
                        disabled={busy}
                    >
                        <label className="block">
                            名前
                            <input
                                className="block w-full rounded border px-2 py-1"
                                value={draft.name}
                                maxLength={100}
                                onChange={(event) =>
                                    edit({ name: event.target.value })
                                }
                            />
                        </label>
                        <label className="block">
                            説明
                            <textarea
                                className="block w-full rounded border px-2 py-1"
                                value={draft.description}
                                maxLength={2000}
                                onChange={(event) =>
                                    edit({ description: event.target.value })
                                }
                            />
                        </label>
                        <p>
                            合計{" "}
                            {duration(
                                draft.tracks.reduce(
                                    (total, entry) =>
                                        total +
                                        (metadata[entry.track_id]
                                            ?.duration_ms ?? 0),
                                    0,
                                ),
                            )}
                            {missing && "（取得済みの曲のみ）"}
                        </p>
                        <ol className="list-decimal space-y-4 pl-5">
                            {draft.tracks.map((entry, index) => {
                                const track = metadata[entry.track_id];
                                const input = tag[entry.entry_id] ?? "";
                                return (
                                    <li
                                        key={entry.entry_id}
                                        className="space-y-2"
                                        onDragOver={(event) => {
                                            if (dragging)
                                                event.preventDefault();
                                        }}
                                        onDrop={(event) => {
                                            event.preventDefault();
                                            const from = draft.tracks.findIndex(
                                                (item) =>
                                                    item.entry_id === dragging,
                                            );
                                            if (from >= 0 && from !== index)
                                                move(from, index);
                                            setDragging(null);
                                        }}
                                    >
                                        <span
                                            draggable={!busy}
                                            className="mr-2 cursor-grab"
                                            aria-hidden="true"
                                            onDragStart={(event) => {
                                                event.dataTransfer.effectAllowed =
                                                    "move";
                                                event.dataTransfer.setData(
                                                    "text/plain",
                                                    entry.entry_id,
                                                );
                                                setDragging(entry.entry_id);
                                            }}
                                            onDragEnd={() => setDragging(null)}
                                        >
                                            ⠿
                                        </span>
                                        <a
                                            className="underline"
                                            href={
                                                track?.spotify_url ||
                                                `https://open.spotify.com/track/${entry.track_id}`
                                            }
                                        >
                                            {track?.name ?? entry.track_id}
                                        </a>
                                        {track && (
                                            <p>
                                                {track.artists.join("、")} ·{" "}
                                                {duration(track.duration_ms)}
                                            </p>
                                        )}
                                        <div className="flex flex-wrap gap-3">
                                            <button
                                                disabled={index === 0}
                                                onClick={() =>
                                                    move(index, index - 1)
                                                }
                                            >
                                                上へ
                                            </button>
                                            <button
                                                disabled={
                                                    index ===
                                                    draft.tracks.length - 1
                                                }
                                                onClick={() =>
                                                    move(index, index + 1)
                                                }
                                            >
                                                下へ
                                            </button>
                                            <button
                                                onClick={() =>
                                                    edit({
                                                        tracks: draft.tracks.filter(
                                                            (item) =>
                                                                item.entry_id !==
                                                                entry.entry_id,
                                                        ),
                                                    })
                                                }
                                            >
                                                曲を削除
                                            </button>
                                        </div>
                                        <ul className="flex flex-wrap gap-2">
                                            {entry.tags.map((value) => (
                                                <li key={value}>
                                                    <button
                                                        className="rounded border px-2"
                                                        aria-label={`タグ「${value}」を削除`}
                                                        onClick={() =>
                                                            updateTags(
                                                                entry,
                                                                entry.tags.filter(
                                                                    (item) =>
                                                                        item !==
                                                                        value,
                                                                ),
                                                            )
                                                        }
                                                    >
                                                        {value} ×
                                                    </button>
                                                </li>
                                            ))}
                                        </ul>
                                        <label>
                                            タグ{" "}
                                            <input
                                                className="rounded border px-2"
                                                value={input}
                                                maxLength={50}
                                                list="setlist-tags"
                                                onChange={(event) =>
                                                    setTag({
                                                        ...tag,
                                                        [entry.entry_id]:
                                                            event.target.value,
                                                    })
                                                }
                                            />
                                        </label>
                                        <button
                                            className="ml-2"
                                            disabled={
                                                !input.trim() ||
                                                entry.tags.includes(
                                                    input.trim(),
                                                ) ||
                                                entry.tags.length >= 20
                                            }
                                            onClick={() => {
                                                updateTags(entry, [
                                                    ...entry.tags,
                                                    input.trim(),
                                                ]);
                                                setTag({
                                                    ...tag,
                                                    [entry.entry_id]: "",
                                                });
                                            }}
                                        >
                                            追加
                                        </button>
                                    </li>
                                );
                            })}
                        </ol>
                        <datalist id="setlist-tags">
                            {reusedTags.map((value) => (
                                <option
                                    key={value}
                                    value={value}
                                />
                            ))}
                        </datalist>
                        <div className="flex items-center gap-4">
                            <button
                                className="rounded border px-4 py-2"
                                disabled={!draft.name.trim()}
                                onClick={save}
                            >
                                保存
                            </button>
                            {draft.id && <button onClick={remove}>削除</button>}
                            {draft.id && (
                                <button
                                    disabled={
                                        dirty || draft.tracks.length === 0
                                    }
                                    onClick={exportSpotify}
                                >
                                    Spotifyへエクスポート
                                </button>
                            )}
                            {dirty && <span>未保存の変更あり</span>}
                        </div>
                    </fieldset>
                </div>
            )}
            {process.env.NEXT_PUBLIC_SPOTIFY_PLAYBACK_ENABLED === "true" && (
                <SpotifyPlayer
                    api={api}
                    playlistID={draft?.id ?? ""}
                    canPlay={Boolean(
                        draft?.id && draft.tracks.length && !dirty,
                    )}
                />
            )}
        </section>
    );
}
