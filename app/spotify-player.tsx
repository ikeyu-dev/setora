"use client";

import { useEffect, useRef, useState } from "react";
import { duration } from "./track-search";

type PlayingTrack = {
    name: string;
    uri: string;
    artists: { name: string }[];
    album: { images: { url: string }[] };
};
type PlaybackState = {
    paused: boolean;
    duration: number;
    position: number;
    track_window: { current_track: PlayingTrack };
};
type Player = {
    addListener(
        event: string,
        handler: (event: { device_id?: string }) => void,
    ): boolean;
    connect(): Promise<boolean>;
    disconnect(): void;
    activateElement(): Promise<void>;
    getCurrentState(): Promise<PlaybackState | null>;
    togglePlay(): Promise<void>;
    previousTrack(): Promise<void>;
    nextTrack(): Promise<void>;
    seek(position: number): Promise<void>;
    setVolume(volume: number): Promise<void>;
};
type PlayerOptions = {
    name: string;
    volume: number;
    getOAuthToken: (callback: (token: string) => void) => void;
};

declare global {
    interface Window {
        Spotify?: { Player: new (options: PlayerOptions) => Player };
        onSpotifyWebPlaybackSDKReady?: () => void;
    }
}

let sdk: Promise<NonNullable<Window["Spotify"]>> | undefined;
function loadSDK() {
    if (window.Spotify) return Promise.resolve(window.Spotify);
    sdk ??= new Promise((resolve, reject) => {
        const script = document.createElement("script");
        const timeout = window.setTimeout(fail, 15000);
        function fail() {
            window.clearTimeout(timeout);
            script.remove();
            delete window.onSpotifyWebPlaybackSDKReady;
            sdk = undefined;
            reject(new Error("Spotifyプレイヤーを読み込めませんでした。"));
        }
        window.onSpotifyWebPlaybackSDKReady = () => {
            if (!window.Spotify) return fail();
            window.clearTimeout(timeout);
            delete window.onSpotifyWebPlaybackSDKReady;
            resolve(window.Spotify);
        };
        script.src = "https://sdk.scdn.co/spotify-player.js";
        script.async = true;
        script.onerror = fail;
        document.head.append(script);
    });
    return sdk;
}

export function SpotifyPlayer({
    api,
    playlistID,
    canPlay,
}: {
    api: string;
    playlistID: string;
    canPlay: boolean;
}) {
    const player = useRef<Player | null>(null);
    const alive = useRef(false);
    const [device, setDevice] = useState("");
    const [connecting, setConnecting] = useState(false);
    const [state, setState] = useState<PlaybackState | null>(null);
    const [message, setMessage] = useState("");
    const [volume, setVolume] = useState(50);
    const [starting, setStarting] = useState(false);

    useEffect(() => {
        alive.current = true;
        return () => {
            alive.current = false;
            player.current?.disconnect();
            player.current = null;
        };
    }, []);

    useEffect(() => {
        if (!device) return;
        let cancelled = false;
        const timer = window.setInterval(() => {
            void player.current
                ?.getCurrentState()
                .then((next) => {
                    if (!cancelled) setState(next);
                })
                .catch(() => {
                    if (!cancelled)
                        setMessage("再生状態を取得できませんでした。");
                });
        }, 750);
        return () => {
            cancelled = true;
            window.clearInterval(timer);
        };
    }, [device]);

    async function connect() {
        setConnecting(true);
        setMessage("");
        try {
            const { Player: Spotify } = await loadSDK();
            if (!alive.current) return;
            player.current?.disconnect();
            const current = new Spotify({
                name: "Setora",
                volume: volume / 100,
                getOAuthToken(callback) {
                    void fetch(new URL("/api/spotify/playback-token", api), {
                        credentials: "include",
                    })
                        .then((response) => {
                            if (!response.ok) throw new Error();
                            return response.json() as Promise<{
                                access_token: string;
                            }>;
                        })
                        .then(({ access_token }) => {
                            if (alive.current && player.current === current)
                                callback(access_token);
                        })
                        .catch(() => {
                            if (!alive.current || player.current !== current)
                                return;
                            setMessage(
                                "再生を有効化し、Spotifyに再ログインしてください。",
                            );
                            setConnecting(false);
                        });
                },
            });
            player.current = current;
            current.addListener("ready", ({ device_id }) => {
                if (player.current !== current) return;
                setDevice(device_id ?? "");
                setConnecting(false);
            });
            current.addListener("not_ready", () => {
                if (player.current !== current) return;
                setDevice("");
                setState(null);
                setConnecting(false);
            });
            for (const event of [
                "initialization_error",
                "authentication_error",
                "account_error",
                "playback_error",
                "autoplay_failed",
            ]) {
                current.addListener(event, () => {
                    if (player.current !== current) return;
                    setMessage(
                        "Spotify Premium、ブラウザーの再生許可、Spotifyのログイン状態を確認してください。",
                    );
                    setConnecting(false);
                });
            }
            if (!(await current.connect()))
                throw new Error("Spotifyに接続できませんでした。");
        } catch (error) {
            if (!alive.current) return;
            setConnecting(false);
            setMessage(
                error instanceof Error
                    ? error.message
                    : "Spotifyに接続できませんでした。",
            );
        }
    }

    async function playSetlist() {
        if (!player.current || !device || starting) return;
        setStarting(true);
        setMessage("");
        try {
            await player.current.activateElement();
            const response = await fetch(
                new URL(
                    `/api/playlists/${encodeURIComponent(playlistID)}/play`,
                    api,
                ),
                {
                    method: "POST",
                    headers: { "Content-Type": "application/json" },
                    credentials: "include",
                    body: JSON.stringify({ device_id: device }),
                },
            );
            if (!response.ok) {
                const error = await response.json().catch(() => null);
                throw new Error(
                    error?.message ?? "再生を開始できませんでした。",
                );
            }
        } catch (error) {
            setMessage(
                error instanceof Error
                    ? error.message
                    : "再生を開始できませんでした。",
            );
        } finally {
            setStarting(false);
        }
    }

    function control(run: (current: Player) => Promise<void>) {
        if (player.current)
            void run(player.current).catch(() =>
                setMessage("再生操作に失敗しました。"),
            );
    }

    const track = state?.track_window.current_track;
    return (
        <aside
            aria-label="Spotifyプレイヤー"
            className="sticky bottom-0 space-y-3 border-t bg-background p-4"
        >
            {message && <p role="status">{message}</p>}
            {!device && (
                <button
                    disabled={connecting}
                    className="rounded border px-3 py-2"
                    onClick={connect}
                >
                    {connecting ? "接続中…" : "Spotifyプレイヤーを接続"}
                </button>
            )}
            {device && (
                <button
                    disabled={!canPlay || starting}
                    className="rounded border px-3 py-2"
                    onClick={playSetlist}
                >
                    {starting ? "再生を開始中…" : "保存済みセトリを再生"}
                </button>
            )}
            {device && state && track && (
                <>
                    <a
                        className="flex items-center gap-3 underline"
                        href={`https://open.spotify.com/track/${encodeURIComponent(track.uri.split(":").at(-1) ?? "")}`}
                    >
                        {track.album.images[0]?.url && (
                            // eslint-disable-next-line @next/next/no-img-element -- Spotify artwork comes from the SDK
                            <img
                                src={track.album.images[0].url}
                                alt=""
                                width={48}
                                height={48}
                            />
                        )}
                        {track.name} ·{" "}
                        {track.artists.map((artist) => artist.name).join("、")}{" "}
                        · Spotify
                    </a>
                    <div className="flex gap-4">
                        <button
                            onClick={() => control((p) => p.previousTrack())}
                        >
                            前曲
                        </button>
                        <button onClick={() => control((p) => p.togglePlay())}>
                            {state.paused ? "再開" : "一時停止"}
                        </button>
                        <button onClick={() => control((p) => p.nextTrack())}>
                            次曲
                        </button>
                    </div>
                    <label>
                        再生位置 {duration(state.position)} /{" "}
                        {duration(state.duration)}
                        <input
                            className="ml-2"
                            type="range"
                            min={0}
                            max={state.duration}
                            value={Math.min(state.position, state.duration)}
                            onChange={(event) => {
                                const position = event.target.valueAsNumber;
                                setState({ ...state, position });
                                control((p) => p.seek(position));
                            }}
                        />
                    </label>
                </>
            )}
            {device && (
                <label className="block">
                    音量
                    <input
                        className="ml-2"
                        type="range"
                        min={0}
                        max={100}
                        value={volume}
                        onChange={(event) => {
                            const next = event.target.valueAsNumber;
                            setVolume(next);
                            control((p) => p.setVolume(next / 100));
                        }}
                    />
                </label>
            )}
        </aside>
    );
}
