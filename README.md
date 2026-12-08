# Setora

Spotifyの楽曲を使って、ライブのセットリストを作成・管理するアプリです。

## ローカル起動

1. `backend/.env.example` を参考に `backend/.env` を用意します。
2. Spotify DashboardのRedirect URIおよび `REDIRECT_URI` に `http://127.0.0.1:8180/auth/spotify/callback` を設定します。
3. `SPOTIFY_ID` と `SPOTIFY_SECRET` をGo側の環境変数に設定します。`FRONTEND_ORIGIN` は `http://127.0.0.1:3000` に設定します。
4. リポジトリ直下で `docker compose up --build -d` と `npm run dev` を実行します。

Setoraは `http://127.0.0.1:3000`、Swagger UIは `http://127.0.0.1:8181` で開きます。Next.jsの開発サーバーが別のポートで起動した場合は、`FRONTEND_ORIGIN` をそのポートに合わせます。Echo APIの公開URLを変える場合は、Next.jsの `NEXT_PUBLIC_SETORA_API_URL` も設定します。

## 開発状況

- [x] Spotify認可、メモリ上のセッション、プロフィール、ログアウト
- [x] セッション中のSpotifyトークン更新と楽曲検索
- [x] PostgreSQLに保存するセトリ、曲順、タグ、演奏時間
- [x] Spotifyへのエクスポート（既存ログインは再認可が必要）
- [x] Spotify Web Playback SDKによる再生（開発用フラグで有効化）
- [ ] 共有と公開条件の確認

ローカルのセッションはGoプロセスを再起動すると消えます。

個人での再生を試す場合は、Go側の `SPOTIFY_PLAYBACK_ENABLED=true` とNext.js側の `NEXT_PUBLIC_SPOTIFY_PLAYBACK_ENABLED=true` を設定します。両方を再起動し、Spotifyで再認可してから保存済みセトリを再生します。Spotify Premiumと対応ブラウザーが必要です。SDKにはアクセストークンを渡し、リフレッシュトークンとクライアントシークレットはGo側で扱います。

## 動作確認

- `go -C backend test -mod=readonly ./...` でセッションと検索APIを確認します。検索テストはSpotifyへの通信をモックします。
- 専用のテスト用PostgreSQLを用意し、`SETORA_TEST_DATABASE_URL` を設定して同じテストを実行すると、セトリCRUD、所有者によるアクセス制御、曲順、タグ、同時更新の競合も確認できます。
- ローカルでSpotifyにログインし、曲を検索してセトリを保存します。画面をリロードしたあとに、保存した曲順とタグが復元されることを確認します。
- 「Spotifyへエクスポート」を実行し、作成された非公開プレイリストに曲が保存順で追加されることを確認します。
- 再生を有効化した環境では、対応ブラウザーでSetoraプレイヤーを接続し、セトリを再生します。曲送り、シーク、音量を確認します。

公開運用ではHTTPS、セッション永続化、DBの認証情報管理、Spotifyの利用枠を確認します。共有は将来の機能として扱います。
