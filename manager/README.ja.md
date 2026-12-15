# DFR Manager

[English](README.md) | 日本語

このリポジトリの視線連動 VRS を扱うデスクトップのマネージャーです。Go と
[MyGo](https://github.com/egoist/mygo)、
[Mayu](https://github.com/harukizmoe/mayu) (Material Design 3) で書いています。Linux 専用です。

- **パッチ** – マシンにある Proton (Steam のもの、ホームにある互換ツール、
  システムのパッケージのもの) を探し、どれにパッチ済みの DXVK が入っているかを示して、
  パッチを当てる、更新する、元に戻す、ができます。パッチはマネージャーに埋め込まれて
  いて、当てるボタンを押すと出る一覧 (VRS、VRS + Quad View、または別の DLL が入った
  フォルダか `.zip`) から、当てるものをその場で選びます。Proton のもとの `d3d11.dll` と `dxgi.dll` は、その隣の `.dfr-backup/` に
  残します。root が持つ Proton (pacman の `proton-cachyos` など) は `pkexec` を通して
  変えます。
- **コピーしてパッチ** – Proton を `<名前>-DFR` という名前でホームの互換ツールに
  コピーし、そのコピーにパッチを当てます。もとの Proton は変えません。コピーは、
  Steam を起動し直すと一覧に出ます。btrfs と XFS では、コピーはもととデータを共有する
  ので、容量をほとんど使いません。
- **DFR の設定** – 範囲、外側のシェーディングレート、デバッグ表示、視線の補正と、
  視線がないあいだ (ヘッドセットを外している、目を閉じている) 画面全体を外側の
  レートで描くかどうか。変更は実行中の設定ファイル (`/dev/shm/vrchat_dfr_config`) に
  書かれ、パッチ済みの DXVK には共有の視線ファイルを通して読み直すよう伝わるので、
  動いているゲームにすぐ反映されます。`/dev/shm` は再起動で空になるので、値は
  マネージャーが自分で持ち、起動時にファイルを書き直します。
- **視線ブリッジ** – `openxr-gaze-bridge` を起動・停止し、その出力と、共有ファイルに
  視線が届いているかを表示します。
- **SteamVR からの視線** – SteamVR がランタイムのとき (Steam Link など) は、
  マネージャーが SteamVR から左右それぞれの目の foveation center を読み、ブリッジ
  なしで共有の視線ファイルを書けます。視線のページで取得元に「SteamVR」を選び、
  SteamVR でアイトラッキングをほかのアプリと共有する設定をオンにしてください。
  アイドルレートがオンなら、ヘッドセットのドライバーが伝える場合に目の開き具合も
  読み、両目を閉じているあいだは視線を渡しません。寝ている人のゲームは外側の
  レートになります。
- **SteamVR のダッシュボードパネル** – 同じ実行中の設定を、SteamVR のダッシュボードの
  タブとして出します。方式が VRS なら VRS の設定、Quad View なら Quad View の設定に
  なります。上の 2 つのキーで方式を切り替えられます。SteamVR のレーザーで操作します。マネージャーは SteamVR が起動すると
  つながり、自分から起動することはありません。
- **起動オプション** – VRChat の起動オプションに入れる行を、コピーできる形で出します。
- **Quad View (実験的)** – DFR 設定のページで、VRS と Quad View のどちらで描くかを
  選びます。Quad View を選んだときの起動オプションは両方の方式を有効にするので、
  それで起動したゲームは、ウィンドウやダッシュボードのパネルで方式を変えるとその場で
  切り替わります。VRS の起動オプションで起動したゲームは、新しい起動オプションで
  起動し直す必要があります。Quad View には、「VRS + Quad View」の
  パッチが Proton に入っている必要があります。パッチ済みの Proton のどれにも入って
  いないときは、その旨を表示します。Quad View を選ぶと、同じページで 2 枚の解像度、細かく描く範囲、対象にする
  ゲームの描画先を変えられます。値は `/dev/shm/vrchat_qvfr_control` に書かれ、
  実行中のゲームは 1 秒以内に読み直します。ゲームの描画先の大きさは、SteamVR が
  動いていればそこから自動で取り込み、SteamVR で解像度を変えると追従します。オフに
  すると手動で指定します (SteamVR 以外のランタイムでは手動です)。くわしくは
  [Quad View](../docs/qvfr.md) を見てください。

ウィンドウを閉じてもマネージャーは通知領域に残るので、ブリッジとダッシュボードの
パネルは動き続けます。

## ビルドと実行

```bash
cd manager
go run .                       # または: CGO_ENABLED=0 go build -o dfr-manager .
go run . -overlay-preview      # ダッシュボードのパネルをデスクトップのウィンドウにも出す
go run . -gaze-probe           # SteamVR が視線として返すものを 3 秒間表示する (ヘッドセットをかぶって)
go test ./...
```

`go build` だけで作ったマネージャーには DLL が埋め込まれず、手動で選んだフォルダか
`.zip` からしかパッチを当てられません。埋め込むには、先に 2 つの DXVK をビルドし、
スクリプトでマネージャーをビルドします。スクリプトは DLL のシンボルを削って圧縮し
(1 ビルドあたり約 6 MB)、`pkg/dxvkembed/payload/` に置いてから
`dist/manager/dfr-manager` を作ります。

```bash
scripts/build-dxvk.sh && scripts/build-dxvk.sh --qvfr
scripts/build-manager.sh
```

Arch Linux では、同じマネージャーをパッケージにできます。作業ツリーと、
`dist/dxvk`、`dist/dxvk-qvfr` の DLL から作ります。

```bash
cd packaging/arch && makepkg -si
```

コマンド `dfr-manager` と、アプリケーションメニューの項目が入ります。手元で作ると
バージョンは PKGBUILD に置いてある値 (`0.0.0-1`) になります。リリースには、
そのリリースのバージョンのパッケージが付きます。視線ブリッジは入りません。

チェックアウトから動かすと、ビルド済みなら `dist/dxvk` と
`dist/gaze/openxr-gaze-bridge` を、DLL を手動で選ぶときの最初の場所とブリッジとして
使います。設定は
`~/.config/DFR-Manager/settings.json` に保存されます。

各ページのスクリーンショットは、
`GUI_SNAPSHOT_DIR=<dir> go test ./internal/...` でテストが書き出します。

## 構成

| パス | 内容 |
|---|---|
| `internal/app` | つなぎ込み: 設定、視線の監視、ブリッジ、ウィンドウ、トレイ、SteamVR のホスト |
| `internal/gui` | ウィンドウの各ページ |
| `internal/overlay` | ダッシュボードのパネルと、SteamVR のセッションのループ |
| `pkg/proton` | Proton の探索、パッチ済み DXVK の判定、パッチ、復元、コピー |
| `pkg/dxvkembed` | マネージャーに埋め込むパッチ済みの DLL |
| `pkg/dfrconfig` | 実行中の設定ファイルと起動オプション |
| `pkg/qvfrconfig` | 実験版の Quad View のビルドが読む設定ファイル |
| `pkg/gazeshm` | 共有の視線ファイル (`shared/gaze_shm.h`) の読み取り |
| `pkg/bridge` | `openxr-gaze-bridge` の実行 |
| `pkg/openvr` | `github.com/SayukiDev/openvr-go` を包む OpenVR のラッパー |

## 状況

ビルドでき、自動テストがあります (作り物のツリーでの Proton へのパッチ、復元、コピー、
設定ファイル、各ページ、パネルのキー)。ダッシュボードのパネルと SteamVR からの視線は、
Linux の SteamVR で Steam Link を通し、Pico 4 Pro と Galaxy XR で使っています。
目を閉じたときに視線なしとして扱う動作は、ヘッドセットではまだ確かめていません。
管理者権限 (`pkexec`) の経路は、実機での確認がまだ必要です。

パッチ済みの DXVK は `DXVK_GAZE_VRS=1` がなければ何もしません。生成された起動
オプションをゲームに設定するか、この用途のために置いた Proton なら、そのフォルダに
`user_settings.py` を置いてください。

```python
user_settings = {
    "DXVK_GAZE_VRS": "1",
    "DXVK_GAZE_FMT": "97",
}
```

## ライセンス

マネージャーは AGPL-3.0-only の `github.com/SayukiDev/openvr-go` をリンクしているので、
マネージャー全体は AGPL-3.0-only で配布されます。リポジトリのそれ以外の部分は、
最上位の `LICENSE` にあるライセンスのままです。

`scripts/build-manager.sh` でビルドしたマネージャーには、このリポジトリのパッチを当てた
[DXVK](https://github.com/doitsujin/dxvk) (zlib ライセンス) のビルドも入っています。
ソースは `patches/` と、`versions.env` にあるコミットです。
