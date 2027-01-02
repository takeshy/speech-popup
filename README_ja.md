# speech-popup

[English](README.md) · [プライバシー](PRIVACY_ja.md)

Wails 製の常駐型 **音声入力ポップアップ**。ホットキーで呼び出して話すと、認識結果がクリップボードへ入り、直前のウィンドウへ貼り付けられます。Linux/Wayland (Hyprland)・Windows・macOS 対応。

[skk-popup](https://github.com/takeshy/skk-popup) の常駐ポップアップ／クリップボード連携の仕組みはそのまま、入力方式を SKK から音声認識に置き換えたものです。音声認識の実装は [gemihub-desktop](https://github.com/takeshy/gemihub-desktop) の音声入力機能を移植しています。

## デモ

![speech-popup で音声入力する様子](docs/speech_popup.gif)

[YouTube でデモを見る](https://youtu.be/CVzQ8gJrPJA) · [ポップアップの静止画を見る](docs/speech_popup_ja.png)

### 設定画面

<p>
  <img src="docs/setting1_ja.png" alt="音声入力と音声コマンドの設定" width="49%">
  <img src="docs/setting2_ja.png" alt="ウィンドウ、クリップボード、ホットキーの設定" width="49%">
</p>

#### 置換ルール

置換ルールは、話したフレーズを音声では直接入力しにくい `/daily` などの文字列へ変換します。設定画面で発話と置換後の文字列を1行ずつ登録できます。詳しい一致条件は[挿入位置と句読点](#挿入位置と句読点)を参照してください。

![設定画面の置換ルール](docs/replacements_ja.png)

## 使える音声認識サービス

既定は **ブラウザ音声認識 (`provider = "browser"`)** です。対応する WebView なら API Key や自前サーバーなしで利用できます。ただし音声認識のバックエンドを持つかは WebView 次第で、**WebKitGTK には無く、WebView2 でも動かない場合があります**。その場合はポップアップに理由と `設定を開く` ボタンが出るので、下表の録音方式へ切り替えてください。

| 方式 | 設定 | 備考 |
|---|---|---|
| OpenAI Live | `provider = "live"`, `endpoint_type = "openai"` | `gpt-live-transcribe`。API Key |
| Gemini Live | `provider = "live"`, `endpoint_type = "gemini-transcribe"` | `gemini-transcribe-live-1`。API Key |
| Vertex AI Live | `provider = "live"`, `endpoint_type = "vertex-transcribe"` | `us` / `eu` → `gemini-transcribe-live-1`, `global` → `gemini-3.5-transcribe-live-preview` |
| OpenAI | `endpoint_type = "openai"` | `POST {base_url}/audio/transcriptions`。`whisper-1` / `gpt-4o-transcribe` など |
| OpenAI 互換 (自前ホスト) | `endpoint_type = "custom"` | 同上。Groq・LM Studio・vLLM など |
| whisper.cpp server | `endpoint_type = "whisper-cpp"` | `POST {base_url}/inference`。ローカルの平文 HTTP を許可。Model 不要 |
| Azure MAI Transcribe | `endpoint_type = "azure-mai-transcribe"` | Azure Speech API Key |
| Gemini API | `endpoint_type = "gemini-transcribe"` | `gemini-transcribe-1` に音声を inline で渡す。API Key |
| Vertex AI | `endpoint_type = "vertex-transcribe"` | `us` / `eu` → `gemini-transcribe-1`, `global` → `gemini-3.5-transcribe-preview` |
| ブラウザ音声認識 | `provider = "browser"` | WebView の `SpeechRecognition`。逐次認識だが **WebKitGTK / WebView2 は非対応**。対応環境でのみ選択してください |

UI・設定・ヘルプ・トレイメニューは英語と日本語に対応し、設定の **表示言語 → English / 日本語** で選択し、保存すると即時に切り替わります。未設定時の初期値は WebView の優先言語から判定します（日本語なら日本語、それ以外は英語）。書き起こす音声の言語とは別の設定です。

録音して送信する方式では、音声を 16kHz モノラル WAV に変換します (WebM/Opus をデコードできないサーバーでも動くため)。この方式の録音は最長 5 分・20MB までです。Live 方式は録音中の音声を逐次送信します。

HTTP リクエストは WebView からではなく Go 側のプロキシ (`SpeechHTTPRequest`) を通ります。CORS を回避でき、API Key がプリフライトに乗ることもありません。Vertex AI だけは専用の `VertexSpeechHTTPRequest` を通り、OAuth アクセストークンは**固定のモデル・エンドポイント以外には決して付きません**。

## 動作要件

| OS | 必要なもの |
|---|---|
| Linux + Wayland (Hyprland 推奨) | `wl-clipboard` (`wl-copy`)、WebKit2GTK 4.1、任意で `wtype` (自動貼り付け時)、マイク (PipeWire/PulseAudio) |
| Windows 10 以降 | 追加要件なし (ホットキーはアプリ内登録) |
| macOS | **マイク**権限と、自動貼り付けの `osascript` が使う **Accessibility / Automation** 権限 |

Windows版は [Microsoft Storeからインストール](https://apps.microsoft.com/detail/9NVCCG9K20FV?hl=ja-jp&gl=JP&ocid=pdpshare) できます。

## 使い方

常駐すると**通知領域 (システムトレイ) にマイクのアイコン**が出ます。左クリックで表示/非表示、右クリックで `音声入力を開く` / `設定…` / `ヘルプ` / `終了`。ホットキーが登録できなかった場合でも、ここから設定に到達できます。

```text
speech-popup            デーモンを起動 (常駐)
speech-popup toggle     表示/非表示をトグル
speech-popup show       表示、または表示済みの入力欄へフォーカス
speech-popup show --continuous  自動貼り付けのたびに再表示
speech-popup hide       非表示
speech-popup quit       デーモン終了
speech-popup version    バージョン表示
```

1. ホットキー (既定 **`Ctrl+8`**) で入力窓を出す。`auto_start = true` (既定) なら**その瞬間から録音が始まります**
2. 話す。無音が `silence_seconds` 続くと発話を区切って認識し、録音はそのまま続きます。停止は `Ctrl+Space` / ● ボタンで行います
3. 認識結果がテキストエリアに入る。そのまま手で直せます。設定した**置換ルール**も確定時に適用されます（例: `日記書いて` → `/daily`）
4. `Enter` (または Copy) → クリップボードにコピーして窓が閉じ、直前のウィンドウへ貼り付けられます
5. 最後に合図の言葉（初期値は聞き取り言語に連動。日本語は `以上`）を話すと、その語を除いて 3〜4 を自動で行います。「確認しました以上。」のように認識されても、「確認しました」をコピーして閉じます。

デーモンは常駐するので 2 回目以降の表示は即時です。

### 連続入力

Windows では **Ctrl+Shift+8** で連続入力を開始できます。**Ctrl+8** は従来どおり単発入力です。入力中でも、どちらかのキーを押すと文章を保ったまま切り替わります。**設定 → ショートカット** でそれぞれのキーを変更できます。連続入力の欄を空にすると、そのキーだけを無効にできます。

常駐中に `speech-popup show --continuous` を実行します。「確認しました以上」と話すと「確認しました」が貼り付けられ、貼り付けキーの送出から約200ミリ秒後に空の入力欄が再表示されます。`auto_start = true`（既定）なら録音も再開します。**Enter** や **Copy** で貼り付けたときも同じです。

**Esc** を押すか、入力欄が空のときに送信フレーズだけを話すと終了します。空のまま **Enter** を押しても終了します。送信フレーズの既定は日本語が「以上」、英語が「over」です。無音で発話が区切られても、それだけでは貼り付けません。

連続入力には `auto_paste = true`（既定）と、貼り付けキーの送出環境（Linux では `wtype`）が必要です。キーの送出に失敗した場合は再表示しません。通常の `speech-popup show` を実行すると単発入力に戻ります。

`--append` と併用すると、自動で再表示した後も毎回同じ文言を末尾に付けます。本文が空ならその文言だけを貼り付けて終了します。LLM Hub は回答の読み上げを待ってから再表示するため、従来どおり `--append` だけを使います。

### ホットキー (既定 `Ctrl+8`)

窓を呼び出すキーの既定は **`Ctrl+8`** です。**`8` の形がマイクに見える**ので覚えやすい、というのが選定理由です。

実用上の理由もあります。`Ctrl+Shift+S` のような「音声 = Speech」から連想しやすい英字の組み合わせは、Windows では OneDrive・ShareX・Snipping Tool などが先に `RegisterHotKey` で握っていることが多く、後から登録しようとすると**黙って失敗します** (エラーコード 1409)。数字キーはその競合を踏みにくい、という実利があります。

なお `RegisterHotKey` はシステム全体でそのキーを横取りするので、`Ctrl+8` を内部で使うアプリ (ブラウザの「8 番目のタブへ移動」など) は、常駐中そのキーを受け取れなくなります。困る場合は設定で変更してください。

- Linux/Hyprland: アプリは登録しません。`bind = CTRL, 8, exec, speech-popup show` を `hyprland.conf` に書きます (下記)
- Windows: アプリが `RegisterHotKey` で自動登録します
- macOS: 設定でアプリ内登録を有効にするか、外部ランチャーから `speech-popup show` を呼びます

### 窓の中のキー操作

- `Ctrl+Space` / ● 録音 — 録音の開始・停止 (停止で認識開始)
- `Ctrl+R` / 再認識 — 保持している録音をもう一度サーバーへ送る (通信エラーからの復帰用。録り直し不要)
- `Ctrl+D` — 保持している録音を破棄
- `Enter` — コピーして閉じる / `Shift+Enter` — 改行
- 編集 (`skk-popup` と同じ): `Ctrl+A/E` — 行頭/行末、`Ctrl+B/F` — 1文字左/右、`Ctrl+K/U` — 行末/行頭まで削除、`Ctrl+O` — 全選択
- `Ctrl+C/X/V` — コピー/切り取り/貼り付け、`Ctrl+Z` — 元に戻す、`Ctrl+Shift+Z` / `Ctrl+Y` — やり直す。`Ctrl+K` は行末で押すと改行を削除して次の行と連結
- `Ctrl+↑` / `Ctrl+↓` — テキスト履歴を移動 (最大 30 件。`Ctrl+↓` で下書きに戻る)
- `Escape` / `Ctrl+[` — 録音・認識を中止して閉じる (コピーせず入力内容は次回まで保持)
- ⋮ メニュー — 設定 / ヘルプ

認識に失敗しても録音は保持されるので、`Ctrl+R` で同じ音声を新しいリクエストとして再送できます。失敗後に新しく録音を開始した場合は、失敗した保持音声を破棄し、新しい音声だけを送ります。認識が成功すると保持分の録音は消費されます。コピーに成功した時点で入力内容と残りの録音を破棄します。

再送待ちの録音は、設定を開いたり API Key・接続先を修正したりしても保持されます。ただしブラウザ音声認識と録音方式の切り替え時には破棄され、アプリ終了後には残りません。

テキストのコピー履歴は `skk-popup` と同様に重複を除いて最新30件を保存し、再起動後も `Ctrl+↑` / `Ctrl+↓` で呼び出せます。ポップアップを開いた際の外部クリップボードも履歴へ取り込みます。次にポップアップを開くと、未コピーの入力内容も履歴へ保存して入力欄を空にします。保存した内容は `Ctrl+↑` / `Ctrl+↓` で取得できます。コピーも次回表示もしていない下書きは、アプリ終了時には消えます。

### Hyprland への登録

```ini
# ~/.config/hypr/hyprland.conf

windowrulev2 = float, class:^(speech-popup)$
windowrulev2 = center, class:^(speech-popup)$
windowrulev2 = pin, class:^(speech-popup)$
windowrulev2 = stayfocused, class:^(speech-popup)$
windowrulev2 = noborder, class:^(speech-popup)$
windowrulev2 = noanim, class:^(speech-popup)$

bind = CTRL, 8, exec, speech-popup show
# 連続入力用のショートカット（任意）
bind = CTRL SHIFT, 8, exec, speech-popup show --continuous

exec-once = uwsm app -- speech-popup
```

- `stayfocused` が最重要です。これがないと窓が表示されてもキーボードフォーカスが移りません。
- 実際の `class` 名は `hyprctl clients` で確認してください。
- 設定画面の「ショートカット」でキーを入力すると、この `bind =` 行を生成してコピーできます。

### Windows

ホットキーはアプリ自身が `RegisterHotKey` で登録します (既定 `Ctrl+8`、`[hotkey]` で変更・無効化可能)。Store / MSIX 版はインストール・更新後に一度起動すると自動起動が登録され、次回サインインから常駐します。「設定 → アプリ → スタートアップ → speech-popup」で有効・無効を変更できます。以前に無効化した場合は同じ画面から再度有効にしてください。EXE 単体版はスタートアップフォルダ (`Win+R` → `shell:startup`) にショートカットを置いてください。

**ホットキーが効かないとき**は、`RegisterHotKey` が他アプリに先を越されている可能性が高いです。切り分けは次の順で:

```powershell
speech-popup.exe status        # デーモンの生死と config/log の実パス
speech-popup.exe show          # 窓が出る → ホットキー登録だけが失敗している
type "$env:AppData\speech-popup\speech-popup.log"   # 理由が残っている
```

Windows 版は `-H windowsgui` でビルドしているため OS はコンソールを与えません。CLI サブコマンドの出力が消えないよう、起動時に `AttachConsole(ATTACH_PARENT_PROCESS)` で呼び出し元のコンソールへ繋ぎ直しています (`console_windows.go`)。PowerShell は GUI サブシステムの exe を待たないので、**プロンプトが戻ったあとに出力が表示される**ことがあります。

Microsoft Store 版はパッケージ内の EXE をパス指定で起動できませんが、`speech-popup.exe` をアプリ実行エイリアスとして登録しているため、上記のコマンドは PowerShell・ショートカット・他アプリからそのまま使えます。エイリアスはインストール/更新時に Windows が作成します (拡張子なしの `speech-popup` でも PATHEXT により解決されます)。

`speech-popup show --append "送信して"` のように `--append` を付けると、そのポップアップがコピーするときに末尾へその文言を足します。何も話さずに Enter を押した場合も文言だけをコピーするので、呼び出し側は「自分が出したポップアップからの貼り付けか」「ユーザーが何も言わずに閉じたか」を判別できます。文言はそのポップアップ限りで、閉じるか、オプション無しで開き直すと消えます。Obsidian の LLM Hub チャットは専用の印（`⟦voice-chat⟧`）を渡し、受け取った貼り付けが自分の開いたポップアップからのものだと判別します。印の前に文章があれば回答として送信、何も無ければ会話モードを終了、会話が終わったあとに届いた場合は印だけを外して入力欄に残します。

ログには `hotkey: registered Ctrl+8` か、失敗理由 (`...1409` = 既に登録済み) が出ます。登録に失敗している場合は窓の下部にも赤字で表示され、**⋮ → 設定 → 情報**の「ホットキー」欄で現在の状態を確認できます。別のキー (`Ctrl+Alt+S` など) に変えて保存すれば、その場で再登録されます。

### macOS

Release 版は **Apple Silicon (arm64)・macOS 12 以降**が対象です。Intel Mac 用のバイナリは配布していません。

1. [最新の Release](https://github.com/takeshy/speech-popup/releases/latest) から **`speech-popup-darwin-arm64.zip`** をダウンロードします。配布版の利用に Go・Node.js・Xcode は不要です。
2. Finder で ZIP をダブルクリックし、**`speech-popup.app`** を展開します。
3. Finder の「移動 → フォルダへ移動」で `~/Applications` を開き、アプリを移動します。フォルダがなければホームフォルダ内に `Applications` を作成してください。更新時は、メニューバーから speech-popup を先に終了し、既存のアプリを置き換えます。
4. 配置したアプリを起動します。

   ```sh
   open "$HOME/Applications/speech-popup.app"
   ```

配布アプリは **ad-hoc 署名のみで、Developer ID 署名・Apple の公証は行っていません**。開発元を確認できないため初回起動がブロックされた場合は、一度起動を試したあと「システム設定 → プライバシーとセキュリティ → このまま開く」を選び、「開く」で確認してください。macOS 12 では「システム環境設定 → セキュリティとプライバシー → 一般 → このまま開く」です。[Apple の案内](https://support.apple.com/ja-jp/102445)も参照してください。

起動するとメニューバーにマイクアイコンが表示され、入力窓はまだ開きません。そのメニューの「音声入力を開く」で動作を確認できます。マイクの用途を宣言した `.app` を起動してください。実行ファイル単体では WebView の録音 API が利用できない場合があります。自前ビルドの場合は `bin/speech-popup.app` が生成されます。

**Ctrl+8** で音声入力窓を直接開くには、メニューバーのマイクアイコンから **設定 → ショートカット** を開き、「アプリ内でグローバルホットキーを登録する」にチェックを入れて保存します。ショートカット.app で同じキーを使っている場合は、先にそちらの割り当てを解除してください。登録に失敗した場合は、競合を解消するか別のキーを選んで再度保存します。呼び出しキーをもう一度押すと入力欄にフォーカスが戻ります。窓の中で録音を開始・停止するキーは **Ctrl+Space** です。

macOS のアプリ内登録は既定で無効です。外部ランチャーを使う場合は、[Shortcuts.app](https://support.apple.com/guide/shortcuts-mac/intro-to-shortcuts-apdfebc4f80a/mac) で「シェルスクリプトを実行」に次を指定し、詳細で **Ctrl+8** を割り当ててください。これは `speech-popup.app` を `~/Applications` に配置した例です。skhd / Raycast / Hammerspoon から同じコマンドを呼ぶこともできます。

```sh
"$HOME/Applications/speech-popup.app/Contents/MacOS/speech-popup" show
```

初回は**マイク**、ブラウザ認識では必要に応じて**音声認識**の使用を許可してください。ブラウザ認識も、マイクの許可取得を待ってから開始します。許可を拒否した場合は「システム設定 → プライバシーとセキュリティ」で確認してください。自動貼り付けには `osascript` が使う **Accessibility / Automation** 権限も必要です。フォーカス復帰はAppKitを使い、Automation権限は不要です。設定の `paste_key` の `ctrl` は **Cmd** として扱われます。Macでの自動貼り付けの初期値は **Cmd+V** (`paste_key = "ctrl+v"`) です。既存の設定では「設定 → クリップボード / 貼り付け → 貼り付けキー」で **Cmd+V** を選んで保存してください。入力欄でのコピー・切り取り・貼り付けも **Cmd+C / Cmd+X / Cmd+V** です。

**Ctrl+Space で録音の開始・停止ができない場合**は、「システム設定 → キーボード → キーボードショートカット → 入力ソース」で「前の入力ソースを選択」が同じキーを使っていないか確認してください。競合する場合はそのチェックを外すと録音に使えます。「入力メニューの次のソースを選択」の **Ctrl+Option+Space** は残せます。これは現在のユーザーの設定で、管理者権限は不要です。

## 設定

Linux: `~/.config/speech-popup/config.toml` / Windows: `%AppData%\speech-popup\config.toml` / macOS: `~/Library/Application Support/speech-popup/config.toml`

**⋮ → 設定** で同じ内容を GUI から編集できます。保存すると `config.toml` が書き換わり、**すべての設定が再起動なしで反映されます**。

```toml
[window]
width = 600
height = 300
# 閉じたあとに直前のウィンドウへフォーカスを戻す
restore_focus = true

[speech]
# "browser" (WebView の音声認識、既定) | "live" (OpenAI/Gemini のライブ認識)
# | "openai-compatible" (録音して STT へ POST)
provider = "browser"
# 空文字列ならシステムの既定のマイクを使用
microphone_id = ""
# "openai" | "whisper-cpp" | "custom" | "gemini-transcribe" | "vertex-transcribe"
endpoint_type = "openai"
base_url = "https://api.openai.com/v1"
# 平文で保存される (config.toml は 0600 で書き込まれる)。vertex-transcribe では未使用
api_key = ""
model = "whisper-1"
# BCP-47 (ja / en / ja-JP ...) もしくは "auto"
language = "auto"
# 無音がこの秒数続いたら発話を区切って変換する。録音は継続 (0 で無効)
silence_seconds = 3
# 認識結果の末尾がこの語なら、その語を除いてコピーして閉じる (カンマ区切り)
send_phrase = "以上"
# 認識結果を書き換える。1行1件で "発話 => 置換後" (音声では言えない /daily などのため)
replacements = "日記書いて => /daily"
# vertex-transcribe で使う Google Cloud プロジェクト ID
vertex_project_id = ""
vertex_location = "global" # global, us, eu
# ポップアップを開いた直後に録音を開始する
auto_start = true

[clipboard]
# "wl-copy" | "wails" (既定: Linux=wl-copy, Windows/macOS=wails)
backend = "wl-copy"
# コピー後に自動で貼り付けショートカットを送出 (Linux: wtype, Windows: SendInput, macOS: osascript)
auto_paste = true
# 自動貼り付け時、フォーカス復帰から送出までの待ち時間 (ミリ秒)
auto_paste_delay_ms = 80
# "ctrl+v" | "ctrl+shift+v"
# foot/alacritty/kitty などの多くのターミナルは Ctrl+V を readline の「次の文字を
# リテラル入力」に使うため、貼り付けには ctrl+shift+v が必要。
paste_key = "ctrl+shift+v"

[hotkey]
# Windows は既定で有効。macOS は true でアプリ内登録を有効にする。
# Linux はコンポジタ側で登録する。
enabled = true
# macOS: Ctrl/Shift/Option/Cmd + A-Z, 0-9, Space, F1-F20
# Windows: Ctrl/Shift/Alt/Win + A-Z, 0-9, F1-F24
accelerator = "Ctrl+8"
# Windows の連続入力用。以前から単発入力のキーを変更している場合は設定で指定する。
continuous_accelerator = "Ctrl+Shift+8"
```

### マイク

**設定 → 音声入力**で、録音して送信する方式とライブ書き起こしに使う**マイク**を選べます。一覧が空の場合や機器名が表示されない場合は、**マイクの接続を確認**を押し、許可を求められたら許可してから機器を選択します。接続確認ではマイクを一時的に開き、音声は書き起こしサービスへ送信しません。保存したマイクが外れている場合は、再接続するか**システムの既定のマイク**を選んでください。ブラウザ音声認識はシステムの既定の入力を使います。

### サービスごとの設定の記憶

サービスを **Gemini API** に設定し、API Key を入力して保存します。**録音して送信**では **Gemini Transcribe 1**、**ライブ書き起こし**では **Gemini Transcribe Live 1** を使用します。設定済みの Gemini API キーはそのまま使えます。方式を切り替えると、使用するモデル名が設定画面に表示されます。無料枠と料金は [Gemini API の料金](https://ai.google.dev/gemini-api/docs/pricing#gemini-transcribe-live-1) を参照してください。

**ライブ書き起こし**では途中結果を入力欄へ表示し、確定結果だけに置換・音声コマンド・コピーして閉じる合図を適用します。OpenAI と Gemini API は各サービスに保存した API Key、Vertex AI は保存済みのプロジェクトと Google OAuth 接続を再利用します。接続と認証情報は Go バックエンド側で扱い、WebSocket URL に認証情報を含めません。

OpenAI Live では、途中結果の末尾に「コピーして閉じる」合図が現れ、設定した無音時間が続くと自動で認識結果の確定を要求します。確定結果にも合図が含まれる場合に、その語を除いてコピーして閉じます。無音時間が0の場合も、この合図だけは1秒の無音で確定を要求します。

OpenAI Live は録音中に文章を手で修正したりカーソルを移動したりしても、その後に届く認識結果を現在の入力位置へ追加します。編集済みの部分を後から届く確定結果で上書きしません。ポップアップを閉じると録音と接続を終了し、再表示時は `auto_start = true` なら新しい接続で再開します。

**Base URL・API Key・Model・言語・Vertex のプロジェクト ID とロケーション** はサービスごとに記憶し、切り替えると前回の値を復元します。初めて選ぶサービスには初期値が入り、キーは空欄になります。**保存**すると全サービスの設定が `config.toml` に保存され、アプリ再起動後も保持されます。保存せず閉じた変更は破棄されます。無音秒数・自動録音・置換ルールは共通設定です。

**聞き取り言語**はサービス別のプルダウンで選びます。言語名は表示言語と現地語を併記します。OpenAI は Whisper の公開言語候補、whisper.cpp は言語カタログ、Gemini/Vertex は地域付きのコード、Azure MAI はモデル別の言語候補を使用します。ブラウザや自前ホストで実際に使える言語は接続先・モデルに依存します。一覧にない言語は **その他（言語コード指定）** で入力でき、既存の言語コードも保持されます。HTTP サービスでは自動検出も選べます。ブラウザでは WebView の言語を使う選択肢になります。

**音声コマンド**は **?・改行・!・コピーして閉じる** の4種類です。フレーズは聞き取り言語ごとに記憶し、言語やサービスを切り替えると復元します。初期値を用意するのは日本語（クエスチョン／クエスチョンマーク、エンター、びっくり、以上）と英語（question／question mark、enter、exclamation、over）だけです。ほかの言語は空欄から設定できます。日本語の旧初期値「これで終わります」は「以上」に切り替わります。独自のフレーズや無効設定は保持します。

単語でも複数語のフレーズでも登録できます。認識表記に合わせ、たとえば `se acabo, se acabó` のようにカンマ区切りで複数の候補を指定します。各欄を空にするとその動作を無効にできます。リセットボタンで現在の言語の初期値に戻せます。同じフレーズを複数の動作には設定できません。**保存**すると無効化も含めて再起動後に復元します。同じ言語ならサービスや地域をまたいで共通です（繁体字中国語は別）。聞き取り言語が自動検出の場合は WebView の優先言語を使い、認識結果ごとには切り替えません。

### whisper.cpp をローカルで使う

```sh
# whisper.cpp 付属のサーバーを起動
./build/bin/whisper-server -m models/ggml-large-v3-turbo.bin --host 127.0.0.1 --port 8080
```

設定で サービス = `whisper.cpp server` / Base URL = `http://127.0.0.1:8080` にします (Model は不要)。ローカル宛の平文 HTTP は許可されますが、リンクローカルアドレス (169.254.0.0/16, fe80::/10) はメタデータエンドポイント対策で常に拒否されます。

### Azure MAI Transcribe を使う

1. **MAI Transcribe** に対応するリージョンで Azure Speech / Foundry リソースを作成します。[対応リージョン表](https://learn.microsoft.com/ja-jp/azure/ai-services/speech-service/regions)の **LLM speech** タブを確認してください。通常の音声認識に対応するリージョンでも、MAI が使えるとは限りません。
2. 設定で録音方式を選び、サービスを **Azure MAI Transcribe** にします。
3. そのリソースのエンドポイントとキーを入力して保存します。

| 設定 | 例・動作 |
|---|---|
| Base URL | Southeast Asia のリソースなら `https://southeastasia.api.cognitive.microsoft.com/`、またはリソース固有の `https://your-resource.cognitiveservices.azure.com/` |
| API Key | 同じリソースのキー。URL だけを変更しても既存リソースのリージョンは変わりません |
| Model | `MAI-Transcribe-2` (初期値)。`MAI-Transcribe-1.5` も指定できます |
| 言語 | `auto` で自動検出、`ja` で日本語指定。日本語のコードは `jp` ではありません |

Base URL に API のパスやクエリは付けません。アプリが [MAI Transcribe API](https://learn.microsoft.com/ja-jp/azure/ai-services/speech-service/mai-transcribe) のパスと API バージョン `2025-10-15` を付加します。言語が `auto` なら `locales` を省略し、`ja` なら `locales: ["ja"]` を送信します。

#### 認識できないとき

- **HTTP 400 / モデル指定の拡張モードが未対応**：リソースのリージョンとエンドポイントが MAI に対応しているか確認してください。実測では Japan East のエンドポイントで通常の高速文字起こしは成功しましたが、MAI 指定は拒否されました。Southeast Asia では `MAI-Transcribe-2` で音声の文字起こしを確認しています。
- **「音声を認識できませんでした」**：サービスが空の認識結果を返した場合に表示します。言語設定が原因とは限りません。声に合わせて音量メーターが動くか確認し、**発話を区切る無音 (秒)** を **0** にして保存してください。5秒程度話し、Ctrl+Space で手動停止すると、自動分割の影響を切り分けられます。
- **設定変更後の再試行**：Ctrl+R は保持している音声を保存済みの設定で再送します。無音秒数を変更しても、保持済み音声の区切りは変わりません。新しく録音して試す場合は、保持済み音声が不要なら先に Ctrl+D で破棄してください。

手動録音で認識できたら、自動分割を使う場合は **3秒程度**から試してください。0秒では自動分割が無効になります。音声による記号・改行の変換は、手動停止時も動作します。

### Vertex AI を使う

1. Google Cloud で「デスクトップアプリ」タイプの OAuth クライアントを作り、JSON をダウンロード
2. 設定 → サービス = `Vertex AI` → **JSON を選択して Google に接続** → JSON を選択 → ブラウザで認可
3. [Gemini Transcribe 1 と Gemini Transcribe Live 1](https://docs.cloud.google.com/gemini/platform/models/gemini/transcribe-1#regional-availability) を使うには、**Vertex AI のロケーション**で **us** または **eu** を選んで保存します。既定の **global** では従来の Gemini 3.5 Transcribe Preview を使用します。プロジェクト ID は JSON から自動取得します。

プロジェクト ID は OAuth 接続と一緒に保存され、設定の再表示やサービス切り替え時に復元されます。OAuth 認証情報は設定ディレクトリ内の `credentials/vertex-oauth.json` に 0600 で保存され、サービス切り替え・アプリ再起動後も保持されます。アクセストークンの期限が近づくと、保存したリフレッシュトークンで自動更新します。**接続を解除**すると Google 側への失効リクエストを試み、ローカルの認証情報を削除します。

## データファイル

| ファイル | Linux | Windows | macOS |
|---|---|---|---|
| コピー履歴 (`history.json`) | `$XDG_DATA_HOME/speech-popup/` | `%LocalAppData%\speech-popup\` | `~/Library/Application Support/speech-popup/` |
| Vertex OAuth 認証情報 | `~/.config/speech-popup/credentials/` | `%AppData%\speech-popup\credentials\` | `~/Library/Application Support/speech-popup/credentials/` |
| ログ (`speech-popup.log`) | `~/.config/speech-popup/` | `%AppData%\speech-popup\` | `~/Library/Application Support/speech-popup/` |

デーモンは Windows では `-H windowsgui`、他 OS でも切り離して起動されるため標準エラー出力が誰にも見えません。起動時のログ (ホットキー登録の成否など) は上記ファイルにも書かれます (1MB を超えたら切り詰め)。

書き込みは最終更新 2 秒後にデバウンスフラッシュされ、窓を閉じるタイミングでも必ずフラッシュされます。

## 自前でビルドする

前提:

- Go 1.25 以降 (`.mise.toml` を同梱)
- Node.js 22 以降 (フロントエンドのコピーとテストのみ。バンドラは使いません)
- macOS のみ: Xcode Command Line Tools と Python 3 (`.app` の作成に使用)
- Linux のみ: `libgtk-3-dev` と `libwebkit2gtk-4.1-dev` 相当 (Arch なら `webkit2gtk-4.1`)

```sh
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0-beta.12
wails3 task linux:build ARCH=amd64       # Linux
# wails3 task windows:build ARCH=amd64   # Windows
# wails3 task darwin:build ARCH=arm64    # macOS
install -Dm755 bin/speech-popup ~/.local/bin/speech-popup
```

Linux ビルドは Wails v3 の `gtk3` タグを使い、WebKit2GTK 4.1 環境との互換性を維持します。

Apple Silicon Mac では次の手順で `.app` をビルド・配置できます。更新時は、実行中の speech-popup を先に終了してください。

```sh
wails3 task darwin:build ARCH=arm64
mkdir -p "$HOME/Applications"
ditto bin/speech-popup.app "$HOME/Applications/speech-popup.app"
open "$HOME/Applications/speech-popup.app"
```

マイクの用途を宣言した `Info.plist` を含む `.app` が生成されます。macOS の Release 成果物も、この `.app` を含む ZIP です。

SDK とリンカーの不一致で `unknown architecture` / `tapi error: malformed file` が出る場合は、インストール済みの互換性のある SDK を `SDKROOT` で指定します。この Mac で確認した例は次のとおりです。SDK 名は環境に合わせて変更してください。

```sh
SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk wails3 task darwin:build ARCH=arm64
```

## テスト

```sh
go test ./...              # 設定・履歴ストア・HTTP プロキシ・Vertex ガード
node --test tests/*.test.js  # 認識リクエストの組み立て・WAV 生成・無音検出
```

### 挿入位置と句読点

録音開始から最初の3秒間は無音で自動区切りせず、会話らしい音を検出していない場合も録音を続けます。

認識結果は現在のカーソル位置に挿入します。範囲を選択していれば置き換え、後ろの文章は残します。録音中にカーソルを動かすと、次の結果からその位置に入ります。元に戻す操作では選択範囲も復元します。ブラウザ認識の途中結果は同じ位置で更新し、カーソルを動かした場合は表示済みの結果を保持して、新しい発話から新しい位置に挿入します。

**置換ルール**は、認識が確定したテキストを書き換えます。設定画面では1ルールが「発話」「置換後」の2欄1行で、**＋ ルールを追加**と各行の**×**で編集します。音声では出せないテキストのための機能です。日本語で `/daily` と言うのはほぼ不可能なので、発話に `日記書いて`・置換後に `/daily` を入れておけば、文章として発話してコマンドとして貼り付けられます。置換後には改行を含む文章も登録できます。長い語から先に一致し、出現箇所はすべて置換し、残りの発話はそのまま後ろに続きます（「日記書いて 今日は雨」→「/daily 今日は雨」）。認識が付けた句読点はフレーズの直後の分だけ一緒に取り除くので、文として発話しても `/infographic。` ではなく `/infographic` になり、後ろに発話が続く場合は空白1つで区切ります。ラテン文字のフレーズは単語単位・大文字小文字を無視して一致し、置換後を空にするとその語を削除します。ルールは聞き取り言語で共通で、`config.toml` には1行1ルールで保存され（置換後の改行はエスケープされます）、全体で4000文字までです。

認識サービスが返した `。`・`、` などの句読点は基本的にそのまま残します。ただし `!`・`?`（全角・アラビア語の疑問符も含む）の直前の句点（`。`・`.`・`．`・`۔`・`।`・`॥`・`։`）は除きます。別の発話で記号を追加した場合も、カーソル直前の句点を置き換えます（改行はまたぎません）。設定した音声コマンドは認識確定時の発話末尾にだけ一致します。手動停止や無音設定が0秒の場合も動作します。改行コマンドはコピー・送信をせずに改行を挿入し、コピーして閉じる合図はほかの変換より優先されます。現在の聞き取り言語に設定したフレーズだけが有効です。「改行」「new line」なども、自分で登録しない限り普通の文章として扱います。Shift+Enter でも改行できます。

録音方式では無音で録音を区切って送信し、前の発話を認識している間も録音を続けます。無音かどうかは固定のしきい値ではなく部屋の音量を基準に判定します。直近5秒でもっとも静かな瞬間を床とし、そこから明確に上がった音を発話、床の近くまで戻ったら無音とみなします。ファンやキーボード、隣の会話がある部屋でも無音に到達し、静かな部屋の小さな声も拾えます。設定できるのは秒数だけです。短い発話が次の文まで溜まらないよう、音量が250ミリ秒途切れず続くことを要求する条件は廃止しました。100ミリ秒以上離れた2回の音量検出が300ミリ秒以内なら発話とみなし、その後に設定した無音秒数が経過すると送信します。待ち時間が0になったわけではありません。単語だけで反応しない場合は、Ctrl+Spaceで手動停止して送信すると、無音判定と認識サービスの影響を切り分けられます。認識精度はサービスにも依存します。

改行や折り返しで入力内容が増えるとウィンドウが広がり、画面の作業領域内まで拡大します。それ以上は入力位置が見えるように入力欄内をスクロールします。内容を減らすと設定した高さまで縮みます。自動調整で保存済みのサイズ設定は変更しません。

設定は保存に成功すると閉じます。録音方式で手動停止した音声は、2秒未満でも認識サービスへ送信します。設定画面を開くと録音を停止し、設定画面を閉じても自動では再開しません。

### GitHub Release

`vMAJOR.MINOR.PATCH` タグをpushすると、skk-popupと同じ方針の **Release** ワークフローが動きます。Linux amd64/arm64・macOS arm64・Windows amd64/arm64 をビルドし、Store用変数が両方設定されていればWindowsのMSIXも生成します。全ビルド成功後、成果物と自動生成のリリースノートを添付した **ドラフトのGitHub Release** を作成します。公開はドラフトを確認してから行ってください。Microsoft Storeへの申請は行いません。

既存タグにも対応しています。**Actions → Release → Run workflow** で `main` を選び、タグ (例: `v0.3.0`) を入力します。そのタグのソースをビルドし、`wails.json` のバージョンとの一致を確認したうえで、同じタグのReleaseに成果物を添付します。**Windows packages** はWindowsのみを手動ビルドする用途で残り、ActionsのArtifactsを生成しますがReleaseは作成しません。
