# WiVRn / SteamVR + DXVK 視線連動 VRS

[English](README.md) | 日本語

Linux の VRChat 向けの、視線に連動する可変レートシェーディング (VRS) の実験です。
WiVRn でも SteamVR でも動き、DXVK を使うほかのアプリケーションにも使えます。
Arch で Pico 4 Pro と Galaxy XR を使って試しています。

パッチを当てた DXVK が、共有メモリ (`/dev/shm/vrchat_dfr_gaze`) から左右それぞれの目の
視線の中心を読み、その周りに Vulkan の fragment shading rate アタッチメントを作ります。
視線がそこへ届く経路は 2 つあります。

| ランタイム | 視線を書き込むもの | 視線の読み方 |
|---|---|---|
| WiVRn / Monado (xrizer と併用) | `openxr-gaze-bridge` (別のネイティブプロセス) | 標準の OpenXR: `XR_EXT_eye_gaze_interaction` と `XR_MND_headless` |
| SteamVR (Steam Link など) | [DFR Manager](#マネージャー-gui) | OpenVR: `IVRSystem::GetEyeTrackedFoveationCenter` |

WiVRn の視線出力パッチも、xrizer の変更も要りません。

もとの WiVRn 出力による受け渡しは、上のハードウェアで試したものです。
OpenXR ブリッジはビルドと自動テストまでで、実際の HMD と VRChat での確認はまだです。
SteamVR の経路は、Linux の SteamVR で Steam Link を通し、Pico 4 Pro と Galaxy XR で
VRChat に使っています。それ以外では試していません。

VRChat は同じくらいの大きさのパスをいくつも描くので、VRS は RGBA16F のシーンパス
(`fmt=97`) だけに絞り、Y を反転する必要があります。そうしないと視線の中心が
いくつも現れます。これらは試してうまくいった値で、どこでも必要なものではありません。

> [!WARNING]
> 実験的なものです。自己責任で使ってください。これは非公式の改造で、VRChat、WiVRn、DXVK のいずれからも承認されておらず、関係もありません。Proton の `d3d11.dll` と `dxgi.dll` を置き換えるので、VRChat の規約やアンチチートが改造されたクライアントを別扱いする可能性があります。どう扱われるかは確かめていません。試したのは RTX 3060 Ti と Pico 4 Pro だけです。  
> VRChat の MSAA / アンチエイリアシングと併用しないことも勧めます。GPU によっては、MSAA のサンプル数を上げると使える VRS の粗いレートの上限が下がります。画質を上げたいときは、描画解像度を上げてください。

## インストール

**DXVK** - Proton の `d3d11.dll` と `dxgi.dll` を置き換えます。  
**! Proton のファイルを置き換えます (もとのファイルは `.backup/` に退避されます)。**

    ./scripts/install-dxvk.sh --dxvk-from ./dxvk-gaze-vrs.zip "/path/to/Proton"  


`--dxvk-from` を省くと、`dist/dxvk` にあるローカルのビルドを使います。インストーラーは
もとのファイルを `.backup/` に退避し、この 2 つのファイルにしか触りません。
Proton が更新されると上書きされるので、そのあとで入れ直してください。

**視線ブリッジ** — Linux のホストでビルドして動かします。

```bash
# Arch の依存パッケージ: base-devel git meson ninja mingw-w64-gcc glslang openxr
bash scripts/setup-dev.sh
bash scripts/build-dxvk.sh

# アイトラッキングを有効にして、HMD をいつもの WiVRn サーバーにつなぐ。
./dist/gaze/openxr-gaze-bridge --verbose
```

プレイ中はブリッジを動かしたままにします。ランタイムや HMD が使えないあいだは、
2 秒ごとに OpenXR へつなぎ直します。Ctrl-C で止まります。対応する WiVRn の
サーバーとヘッドセット側のクライアントは要りますが、サーバーに視線出力の
パッチは要りません。必要なら、ブリッジのプロセスに `XR_RUNTIME_JSON` で WiVRn の
OpenXR ランタイムのマニフェストを指定してください。

ブリッジは 250 Hz で読みます。OpenXR がくれるのは両目を合わせた 1 本の視線で、
それを左右それぞれの目の位置と FOV で別々に投影します。既定では注視点を無限遠と
みなします。`--distance 1` は視線の 1 メートル先を注視点とみなしますが、これは
近似で、輻輳を測った値ではありません。読む頻度、サンプルの古さの上限、出力先、
時間を区切った診断のオプションは `--help` で見られます。

## マネージャー (GUI)

[`manager/`](manager/README.ja.md) は、この文書の手順をウィンドウから行う
デスクトップアプリです。Proton を探して、埋め込まれたパッチ済みの DXVK を当てたり
戻したりし (もとを変えずにコピーへ当てることもできます)、
視線ブリッジを動かすか自分で SteamVR から視線を読み、ゲームの実行中に VRS の設定を
変え、SteamVR のダッシュボードに設定パネルを足します。

    cd manager && go run .

リリースには、ビルド済みの `dfr-manager-linux-x86_64.zip` も入っています。
`pkexec` (polkit) が要るのは root が持つ Proton を変えるときだけで、ウィンドウを
閉じても動かし続けるにはトレイ (`libayatana-appindicator`) が要ります。全体の中での
位置づけは [マネージャーの設計](docs/manager.md) を見てください。

## 実験版: Quad View

パッチ済み DXVK には 2 つ目のビルド (`dxvk-gaze-vrs-qvfr.zip`、または
`dist/dxvk-qvfr`) があります。片目を「粗い全体」と「視線まわりの細かい部分」の
2 枚に分けて描く Quad View を加えたもので、
[ReinaS-64892/dxvk](https://github.com/ReinaS-64892/dxvk/tree/qv-dfr) の
`qv-dfr` ブランチを取り込んでいます。`DXVK_QVFR=1` を付けない限り働きません。
作者の計測では通常の描画より遅く、このリポジトリからはヘッドセットでの確認を
していません。ふだんは上の VRS のビルドを使ってください。試す場合は
[Quad View](docs/qvfr.md) を見てください。マネージャーには両方のビルドが入っていて、
どちらの設定も変えられます。

## SteamVR (Steam Link)

SteamVR がランタイムのときは、ブリッジを動かす必要がありません。マネージャーが
SteamVR から左右それぞれの目の foveation center (アイトラッキングによる中心) を読み、
視線ファイルを自分で書きます。

1. VRChat を動かす Proton にパッチ済みの DXVK を入れます (マネージャーの
   *パッチ* ページか、`scripts/install-dxvk.sh`)。
2. SteamVR の Steam Link の設定で、アイトラッキングのデータを PC のほかのアプリと
   共有する設定をオンにします。既定ではオフです。
3. マネージャーで視線のページを開き、視線の取得元に **SteamVR** を選びます。
   プレイ中はマネージャーを動かしたままにします。ウィンドウを閉じてもトレイに残ります。
4. マネージャーの *パッチ* ページにある起動オプション (少なくとも
   `DXVK_GAZE_VRS=1 DXVK_GAZE_FMT=97`) を VRChat に設定して、起動します。

`dfr-manager -gaze-probe` は、SteamVR が視線として返すものを 3 秒間表示します。
ゲームを起動せずに、ヘッドセット側を確かめられます。

この経路で知っておくこと:

- **視線を書くのはマネージャーです。** マネージャーが動いていないか、SteamVR が
  起動していなければ、誰も視線を書かず、ゲームはフルレートで描きます。マネージャーは
  SteamVR が起動するとつながり、自分から SteamVR を起動することはありません。
- **頭から外すと視線はありません。** ヘッドセットがスタンバイのあいだと、上の共有が
  オフのとき、SteamVR は視線を返しません。そのとき DXVK はフルレートで描くので、
  VRS もデバッグ用の枠も出ません。「何も起きない」ときは、まず視線を確かめてください。
- **アイドルレートがオンなら、目を閉じているあいだも視線なしとして扱います。**
  `DXVK_GAZE_IDLE=1` のとき、マネージャーは目がどれだけ開いているかも読みます。
  両目がまばたきより長く閉じていると視線を渡すのをやめるので、寝ているあいだは
  画面全体が外側のレートになります。片目でも開けば範囲は元に戻ります。ドライバーが
  目の開き具合を SteamVR に伝えるヘッドセット (OpenVR 2.18.4 以降の SteamVR) が
  必要で、そうでなければ何も変わりません。ヘッドセットではまだ確かめていません。
- **VRS は指定しない限りオフです。** パッチ済みの DXVK は `DXVK_GAZE_VRS=1` が
  なければ何もしません。起動オプションはゲームごとです。この用途のために置いた
  Proton なら、そのフォルダの `user_settings.py` で、その Proton で動かすすべての
  ゲームに設定できます ([マネージャーの README](manager/README.ja.md) を参照)。
- **視線ファイルに書けるのは 1 つだけです。** マネージャーと `openxr-gaze-bridge` は
  同じ排他ロックを取ります。SteamVR を選ぶ前に、ほかで起動したブリッジを止めて
  ください。ファイルが握られているあいだ、マネージャーはエラーを表示します。
- **SteamVR 専用です。** xrizer と OpenComposite はこの呼び出しを実装していないので、
  WiVRn / Monado ではブリッジを使ってください。SteamVR がどのヘッドセットで答えるかは
  SteamVR とそのドライバー次第です。試したのは Steam Link の Pico 4 Pro と
  Galaxy XR だけです。
- **視線のレイではなく、SteamVR の foveation center です。** 値は SteamVR が目ごとに
  計算した、正規化デバイス座標のものです。ブリッジの `--distance` や投影は関係
  ありません。VRChat では、ここでも `DXVK_GAZE_FLIP_Y=1` がうまくいく値でした。
  はっきり描かれる範囲が見ている場所とずれるときは、視線ドットをオンにして、
  視線の補正をその場で調整してください。
- **遅延は測っていません。** 視線は 4 ms ごとに読まれ、DXVK はフレームごとに最新の
  値を使います。Steam Link 自体のアイトラッキングの遅延にどれだけ上乗せされるかは
  測っていません。
- **Proton が更新されるとインストールは元に戻ります。** Steam は自分が管理する
  Proton を更新するとき `d3d11.dll` と `dxgi.dll` を置き換え、パッケージマネージャーも
  自分の Proton に同じことをします。`compatibilitytools.d` に別の名前で置いた Proton の
  コピーには、どちらも触りません。

## VRChat を動かす

    DXVK_GAZE_VRS=1 DXVK_GAZE_FMT=97 DXVK_GAZE_FLIP_Y=1 DXVK_GAZE_FULL_AREA=45 DXVK_GAZE_MID_AREA=65 DXVK_GAZE_COARSE=auto

`DXVK_GAZE_DEBUG=1 DXVK_GAZE_DOT=1` を足すと視線のドットを描き、
`DXVK_GAZE_FRAME=1` を足すとシェーディングレートの範囲の境目に枠を描きます。
[`config/vrchat.env`](config/vrchat.env) も見てください。

セッションのあいだ、共有メモリのファイルがあることを確かめます。

    ls -l /dev/shm/vrchat_dfr_gaze

共有の形式にはバージョンがあり、古い `wivrn_gaze` の出力とは互換性がありません。
データが無効なとき、または生存確認の更新が 100 ms 止まったとき、DXVK は視線 VRS を
切ります。新しくマップしたファイルは、シーケンスが変わるまで受け入れません。
古くなったマッピングを閉じたあと、開き直すまでに最大 2 秒かかることがあります。

Steam のコンテナから見える `/dev/shm` が別のものなら、ホストと Proton の両方から
見えるディレクトリを選んでください。たとえばホームの下です。

```bash
mkdir -p "$HOME/.cache/vrchat-dfr"
./dist/gaze/openxr-gaze-bridge --file "$HOME/.cache/vrchat-dfr/gaze" --verbose
```

VRChat の起動オプションで、`DXVK_GAZE_FILE` に対応する **Wine のパス** を設定します。
たとえば `'Z:\home\reina\.cache\vrchat-dfr\gaze'` です。両方のプロセスが同じファイルを
見ていなければなりません。ブリッジは再起動しても同じ inode を使い続けるので、
読む側が動いているあいだはファイルを消したり切り詰めたりしないでください。

## 環境変数

| 変数 | 用途 |
|---|---|
| `DXVK_GAZE_VRS=1` | 視線 VRS を有効にする |
| `DXVK_GAZE_FMT=97` | RGBA16F のシーンパスだけに絞る |
| `DXVK_GAZE_FLIP_Y=1` | シーンパスの Y を反転する |
| `DXVK_GAZE_FULL_AREA` | 片目の画像のうち、フルレートで描く割合 (パーセント) |
| `DXVK_GAZE_MID_AREA` | フルレートか 2×2 で描く割合 (パーセント)。その外は `COARSE` を使う |
| `DXVK_GAZE_R1` / `R2` | はっきり描く範囲の内側 / 外側の半径 |
| `DXVK_GAZE_COARSE` | 外側のシェーディングレートのコード (`auto` = そのシステムで使える最も粗いもの)。整数でも指定できる |
| `DXVK_GAZE_DEBUG=1` | パスと視線の診断を出す |
| `DXVK_GAZE_DOT=1` | 表示中の VRS の画像が使った視線の位置にドットを描く。アップロードの遅延も含む (左右並びのみ) |
| `DXVK_GAZE_FRAME=1` | シェーディングレートの範囲の境目に枠を描く。フルレートの範囲は緑、2×2 の範囲はオレンジ。表示中の VRS の画像にタイル単位で沿う。1 より大きい値は線の太さ (ピクセル、既定 3) |
| `DXVK_GAZE_SWAP_EYES=1` | 左右の目の視線データを入れ替える |
| `DXVK_GAZE_GAIN_Y` | 視線の上下のずれを、中心を基準に拡大・縮小する |
| `DXVK_GAZE_IDLE=1` | 動いている書き込み元が視線なしと伝えているあいだ (ヘッドセットを外した、追跡を失った、SteamVR の経路では目を閉じている)、画面全体をフルレートではなく `COARSE` のレートで描く。書き込み元が止まっているときはフルレートのまま |
| `DXVK_GAZE_IDLE_DELAY` | 視線がなくなってから `IDLE` が効くまでの秒数 (既定 2)。まばたきで画像が粗くならないようにするため。視線が戻れば範囲はすぐ元に戻る |
| `DXVK_GAZE_FLIPX_L/R`, `FLIPY_L/R` | 目ごとに X / Y の反転を強制する |
| `DXVK_GAZE_FAKE=x/y/circle/fixed/grid` | 合成した視線のモード |
| `DXVK_GAZE_SIZE=WxH`, `SAMPLES` | サイズ / サンプル数を強制する |
| `DXVK_GAZE_FILE` | 視線ファイルのパスを変える |
| `DXVK_GAZE_CONFIG` | 実行中の設定ファイルのパスを変える (下を参照) |

`PROTON_LOG=1` でのデバッグ実行では:

    grep -a "passes in last" -A8 ~/steam-438100.log | tail -24

### 実行中に設定を変える

DXVK はゲームの実行中に設定ファイルを読み直すので、範囲やレート、デバッグ表示は
VRChat を再起動せずに、ヘッドセットをかぶったまま調整できます。ファイルは起動
オプションと同じ `NAME=value` の行 (1 行に 1 つ、`#` はコメント) なので、
[`config/vrchat.env`](config/vrchat.env) のコピーがそのまま使えます。

```bash
cp config/vrchat.env /dev/shm/vrchat_dfr_config
echo 'DXVK_GAZE_FULL_AREA=30' >> /dev/shm/vrchat_dfr_config   # あとの行が優先
bash scripts/reload-gaze-config.sh                             # ゲームに知らせる
```

ファイルは定期的には見られません。DXVK は起動時に一度読み、共有の視線ファイルにある
*設定のリビジョン* が変わったときにもう一度読みます。これは DXVK がもともと毎フレーム
見ている値です。DFR Manager は変更のたびに新しいリビジョンを書き込みます。
手で編集したあとは `scripts/reload-gaze-config.sh` が同じことをします (視線ファイルが
既定の場所でなければ、そのパスを渡してください)。

既定のパスは `/dev/shm/vrchat_dfr_config` (Wine では `Z:\dev\shm\vrchat_dfr_config`)
です。再起動しても残るファイルなど、別のものを使うときは `DXVK_GAZE_CONFIG` に
Wine のパスを設定します。ファイルの値は起動オプションより優先されます。ファイルに
ない設定や、ファイルごと消された場合は、起動オプションの値に戻ります。

実行中に変えられる設定: `FULL_AREA`, `MID_AREA`, `R1`, `R2`, `COARSE`, `FRAME`, `DOT`,
`DOT_RADIUS`, `FLIP_Y`, `SWAP_EYES`, `GAIN_Y`, `FLIPX_L/R`, `FLIPY_L/R`,
`IDLE`, `IDLE_DELAY`。
それ以外 (`VRS`, `FMT`, `SAMPLES`, `SIZE`, `FAKE`, `DEBUG`, `FILE`) は起動時に一度だけ
読まれ、ファイルに書いても無視されます。

### はっきり描く範囲の決め方

`DXVK_GAZE_FULL_AREA` と `DXVK_GAZE_MID_AREA` は、片目の画像に対する割合
(パーセント) です。`MID_AREA` は `FULL_AREA` より大きくしてください。`100` は片目の
全体です。円の面積には画像からはみ出した部分も数えるので、78% あたりを超えると、
画像の中でフル解像度になる部分は指定した割合より小さくなります (四隅は粗いまま
残ります)。

`DXVK_GAZE_R1` / `R2` も引き続き使えます (目の画像の短い辺を単位にした半径)。
面積の変数が設定されていないときだけ使われます。

## ビルド

DXVK のリビジョンは `versions.env` で固定しています。`setup-dev.sh` はそれを
`.work/dxvk` に clone し、サブモジュールを初期化し、必要ならパッチを当て、ブリッジと
OpenXR のプローブをビルドします。すでにある DXVK の HEAD が違うものなら、
それには触らずにエラーを報告します。

```bash
bash scripts/setup-dev.sh
bash scripts/build-dxvk.sh         # dist/dxvk/{d3d11,dxgi}.dll
bash scripts/build-openxr-bridge.sh # dist/gaze/openxr-gaze-bridge
bash scripts/test-gaze-bridge.sh    # 投影、IPC、マップ生成、模擬 OpenXR のテスト
```

`setup-dev.sh --qvfr` と `build-dxvk.sh --qvfr` は、実験版の
[Quad View のビルド](docs/qvfr.md) を `.work/dxvk-qvfr` から `dist/dxvk-qvfr` に
作ります。VRS のビルドには触りません。

`DXVK_SOURCE_DIR`、`DXVK_OUTPUT_DIR`、`DXVK_BUILD_JOBS` で、DXVK のソースの場所、
出力先、並列ジョブ数 (既定 4) を変えられます。`CXX` と `GAZE_OUTPUT_DIR` は
ブリッジのコンパイラーと出力先を変えます。

セッションを開かずに拡張を列挙するには `./build/openxr-gaze-probe` を使います。
`--seconds 15` を足すと、追跡の生の状態を見られます。新しい書き込み側については、
`./dist/gaze/openxr-gaze-bridge --seconds 15 --verbose` で視線から UV への変換と
共有メモリへの出力を動かせます。時間を区切ったこの 2 つのコマンドは、有効なサンプルが
一度も得られなければ 1 を返します。

もとの `build-wivrn.sh`、`apply-wivrn.sh`、`patches/wivrn-gaze-export.patch` は
過去の道具として残してあるだけで、このビルドにも今のデータの経路にも入っていません。

プロトコルと失敗時の動作は [architecture](docs/architecture.md)、GUI は
[manager](docs/manager.md)、実験版の 2 つ目のビルドは [Quad View](docs/qvfr.md)、OpenVR や既存セッションを使う別の経路と、その未解決の
課題は [調査記録](docs/eye-tracking-investigation.md) を見てください。

## 構成

    アイトラッキング                              アイトラッキング
          |                                            |
          v                                            v
    改変なしの WiVRn OpenXR ランタイム            SteamVR (Steam Link)
          |                                            |
          v                                            v
    openxr-gaze-bridge (Linux の headless プロセス)  DFR Manager (OpenVR のオーバーレイアプリ)
          |                                            |
          +----------------------+---------------------+
                                 |  書き込むのは一度に 1 つ
          +----------------------+
          v
    /dev/shm/vrchat_dfr_gaze (バージョンつきの共有メモリ)
          |
          v
    DXVK (Wine のパス経由)
          |      <-- 実行中の設定ファイル。視線ファイルの設定リビジョンで読み直す
          |          <-- DFR Manager (ウィンドウ / SteamVR のダッシュボード)
          v
    VK_KHR_fragment_shading_rate
          |
          v
     VRChat のシーンパス

## 補足

- DXVK のパッチは今は OpenXR ブリッジのプロトコルを使い、マネージャーの SteamVR の
  経路も同じものを書きます。WiVRn のパッチは過去の参考として残しているだけです。
- ここにあるものはすべて実験的です。`fmt=97` と `FLIP_Y=1` は、この試験で
  うまくいった値にすぎません。
- リビジョン: DXVK `0cfe0898`、WiVRn `v26.9` / `bbc6e4c` (`versions.env` を参照)。
  DXVK のパッチは親の blob のハッシュを記録しているので、DXVK の ref は正確に
  一致していなければなりません。Quad View のビルドだけは DXVK `cf0a0d90` から
  作ります。

## 値を大げさにして視線ドットを出したデモ
[Google ドライブのリンク](https://drive.google.com/file/d/1OabrqSbzjEp96AFs6StbJrUAcHWSyMiQ/view?usp=sharing)
