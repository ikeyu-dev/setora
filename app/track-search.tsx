"use client";

import { useEffect, useState } from "react";

export type Track = {
    id: string;
    name: string;
    artists: string[];
    album: string;
    duration_ms: number;
    spotify_url: string;
    image_url: string;
};

type Results = { tracks: Track[]; next_offset: number | null };
type SearchState =
    | { status: "loading" }
    | { status: "error"; message: string }
    | { status: "ready"; results: Results };

export function duration(ms: number) {
    const seconds = Math.floor(ms / 1000);
    return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
}

export function TrackSearch({
    api,
    onAdd,
    added,
}: {
    api: string;
    onAdd?: (track: Track) => void;
    added?: ReadonlySet<string>;
}) {
    const [query, setQuery] = useState("");
    const [offset, setOffset] = useState(0);
    const [state, setState] = useState<SearchState>({ status: "loading" });
    const term = query.trim();

    useEffect(() => {
        if (!term) return;

        const controller = new AbortController();
        const timer = setTimeout(async () => {
            const url = new URL("/api/spotify/search", api);
            url.searchParams.set("q", term);
            url.searchParams.set("offset", String(offset));

            try {
                const response = await fetch(url, {
                    credentials: "include",
                    signal: controller.signal,
                });
                if (!response.ok) {
                    const message =
                        response.status === 401
                            ? "Spotifyに再ログインしてください。"
                            : response.status === 429
                              ? "Spotifyの利用制限に達しました。時間をおいて再試行してください。"
                              : "楽曲を取得できませんでした。";
                    if (!controller.signal.aborted)
                        setState({ status: "error", message });
                    return;
                }
                const results: Results = await response.json();
                if (!controller.signal.aborted)
                    setState({ status: "ready", results });
            } catch {
                if (!controller.signal.aborted) {
                    setState({
                        status: "error",
                        message: "通信に失敗しました。",
                    });
                }
            }
        }, 350);

        return () => {
            clearTimeout(timer);
            controller.abort();
        };
    }, [api, term, offset]);

    function changePage(next: number) {
        setState({ status: "loading" });
        setOffset(next);
    }

    return (
        <section className="mt-8 space-y-4">
            <label
                className="block font-medium"
                htmlFor="track-query"
            >
                楽曲検索
            </label>
            <input
                className="w-full rounded border px-3 py-2"
                id="track-query"
                value={query}
                maxLength={200}
                placeholder="曲名・アーティスト名"
                onChange={(event) => {
                    const value = event.target.value;
                    if (value.trim() !== term || offset !== 0) changePage(0);
                    setQuery(value);
                }}
            />
            {term && state.status === "loading" && <p role="status">検索中…</p>}
            {term && state.status === "error" && (
                <p role="alert">{state.message}</p>
            )}
            {term && state.status === "ready" && (
                <>
                    {state.results.tracks.length === 0 && (
                        <p>楽曲が見つかりませんでした。</p>
                    )}
                    <ul className="divide-y">
                        {state.results.tracks.map((track) => (
                            <li
                                className="py-3"
                                key={track.id}
                            >
                                <a
                                    className="font-medium underline"
                                    href={
                                        track.spotify_url ||
                                        `https://open.spotify.com/track/${encodeURIComponent(track.id)}`
                                    }
                                >
                                    {track.name}
                                </a>
                                {track.image_url && (
                                    <a
                                        href={
                                            track.spotify_url ||
                                            `https://open.spotify.com/track/${encodeURIComponent(track.id)}`
                                        }
                                        className="float-left mr-3"
                                    >
                                        {/* eslint-disable-next-line @next/next/no-img-element -- Spotify artwork URLs come from the API */}
                                        <img
                                            src={track.image_url}
                                            alt=""
                                            width={48}
                                            height={48}
                                        />
                                    </a>
                                )}
                                <p>
                                    {track.artists.join("、")} · {track.album} ·{" "}
                                    {duration(track.duration_ms)}
                                </p>
                                {onAdd && (
                                    <button
                                        className="rounded border px-2 py-1"
                                        onClick={() => onAdd(track)}
                                    >
                                        {added?.has(track.id)
                                            ? "もう一度追加"
                                            : "追加"}
                                    </button>
                                )}
                            </li>
                        ))}
                    </ul>
                    <div className="flex gap-4">
                        {offset > 0 && (
                            <button onClick={() => changePage(offset - 10)}>
                                前へ
                            </button>
                        )}
                        {state.results.next_offset !== null && (
                            <button onClick={() => changePage(offset + 10)}>
                                次へ
                            </button>
                        )}
                    </div>
                    <p className="text-sm">
                        楽曲情報はSpotifyから提供されています。
                    </p>
                </>
            )}
        </section>
    );
}
