import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
    title: "Setora",
    description: "ライブのセットリストを作成・管理する",
};

export default function RootLayout({ children }: LayoutProps<"/">) {
    return (
        <html
            lang="ja"
            className="h-full antialiased"
        >
            <body className="min-h-full flex flex-col">{children}</body>
        </html>
    );
}
