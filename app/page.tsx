import { LoginPanel } from "./login-panel";

export default function Home() {
    return (
        <main className="mx-auto flex w-full max-w-xl flex-1 flex-col justify-center gap-6 px-6 py-16">
            <h1 className="text-5xl font-semibold tracking-tight">Setora</h1>
            <p className="text-lg">
                ライブのセットリストを作成・管理できます。
            </p>
            <LoginPanel />
        </main>
    );
}
