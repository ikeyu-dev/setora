"use client";

import { useEffect, useState } from "react";

import { SetlistWorkspace } from "./setlist-workspace";

const api = process.env.NEXT_PUBLIC_SETORA_API_URL ?? "http://127.0.0.1:8180";

type Profile = { id: string; display_name: string };
type State =
    | { status: "loading" | "signed-out" | "error" }
    | { status: "signed-in"; profile: Profile };

export function LoginPanel() {
    const [state, setState] = useState<State>({ status: "loading" });
    const [signingOut, setSigningOut] = useState(false);
    const [logoutError, setLogoutError] = useState(false);

    useEffect(() => {
        const controller = new AbortController();

        async function loadProfile() {
            try {
                const response = await fetch(new URL("/api/me", api), {
                    credentials: "include",
                    signal: controller.signal,
                });
                if (response.status === 401) {
                    setState({ status: "signed-out" });
                } else if (response.ok) {
                    const profile: Profile = await response.json();
                    setState({ status: "signed-in", profile });
                } else {
                    setState({ status: "error" });
                }
            } catch {
                if (!controller.signal.aborted) setState({ status: "error" });
            }
        }

        void loadProfile();
        return () => controller.abort();
    }, []);

    async function logout() {
        setSigningOut(true);
        setLogoutError(false);
        try {
            const response = await fetch(new URL("/auth/logout", api), {
                method: "POST",
                credentials: "include",
            });
            if (!response.ok) throw new Error("ログアウトに失敗しました");
            setState({ status: "signed-out" });
        } catch {
            setLogoutError(true);
        } finally {
            setSigningOut(false);
        }
    }

    if (state.status === "loading")
        return <p role="status">ログイン状態を確認中…</p>;

    if (state.status === "signed-in") {
        return (
            <div>
                <section className="flex items-center gap-4">
                    <p>{state.profile.display_name || state.profile.id}</p>
                    <button
                        className="rounded border px-4 py-2"
                        disabled={signingOut}
                        onClick={logout}
                    >
                        {signingOut ? "ログアウト中…" : "ログアウト"}
                    </button>
                    {logoutError && (
                        <p role="alert">ログアウトできませんでした。</p>
                    )}
                </section>
                <SetlistWorkspace api={api} />
            </div>
        );
    }

    return (
        <div className="space-y-3">
            {state.status === "error" && (
                <p role="alert">ログイン状態を確認できませんでした。</p>
            )}
            <a
                className="inline-block rounded bg-emerald-600 px-4 py-2 font-medium text-white"
                href={new URL("/auth/login", api).href}
            >
                Spotifyでログイン
            </a>
        </div>
    );
}
