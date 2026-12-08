import { Suspense } from "react";
import { LoginPanel } from "./login-panel";

const errors: Record<string, string> = {
    expired: "ログインの有効時間が切れました。最初からやり直してください。",
    denied: "Spotifyの認可がキャンセルされました。",
    failed: "Spotifyの認証に失敗しました。もう一度お試しください。",
    profile: "Spotifyのプロフィールを取得できませんでした。",
};

async function AuthMessage({
    searchParams,
}: Pick<PageProps<"/">, "searchParams">) {
    const { auth_error: code } = await searchParams;
    const message =
        typeof code === "string" && Object.hasOwn(errors, code)
            ? errors[code]
            : undefined;
    return message ? <p role="alert">{message}</p> : null;
}

export default function Home({ searchParams }: PageProps<"/">) {
    return (
        <main className="mx-auto flex w-full max-w-5xl flex-1 flex-col gap-6 px-6 py-16">
            <h1 className="text-5xl font-semibold tracking-tight">Setora</h1>
            <p className="text-lg">
                ライブのセットリストを作成・管理できます。
            </p>
            <Suspense>
                <AuthMessage searchParams={searchParams} />
            </Suspense>
            <LoginPanel />
        </main>
    );
}
