# transcribe

音声または動画ファイルの指定区間を文字起こしし、元ファイル基準の絶対時刻つき JSON を標準出力へ返す CLI ツール。Go 標準ライブラリのみで実装している。

## 前提

実行時に `ffmpeg` とバックエンド CLI（既定は `speech`）、ビルド時に Go 1.24 以上が必要。

- `ffmpeg`: 対象区間を 16kHz モノラル PCM WAV へ切り出し、`PATH` から解決する。
  - macOS: `brew install ffmpeg`
  - Linux (Debian / Ubuntu): `sudo apt install ffmpeg`
  - Windows (PowerShell): `winget install Gyan.FFmpeg`
  - その他の環境は [ffmpeg.org/download.html](https://ffmpeg.org/download.html) を参照する。
- [speech.cpp](https://github.com/nyosegawa/speech.cpp)（既定バックエンド `--backend speech`）: `speech` CLI と `--vad silero-vad` を使う。`--speech-cli`、`TRANSCRIBE_SPEECH_CLI`、`PATH` 上の `speech` の順に解決する。
  - macOS (Apple silicon) / Linux (x86-64): `curl -fsSL https://raw.githubusercontent.com/nyosegawa/speech.cpp/main/install.sh | sh`
  - Windows (x64, PowerShell): `irm https://raw.githubusercontent.com/nyosegawa/speech.cpp/main/install.ps1 | iex`
  - 導入後は新しい端末を開くか `PATH` を再読込し、`speech --version` で確認する。Intel Mac や他環境でのソースビルドは [speech.cpp のインストール手順](https://github.com/nyosegawa/speech.cpp/blob/main/docs/install.md) を参照する。
- Go 1.24 以上: [go.dev/dl](https://go.dev/dl/) または OS のパッケージマネージャで導入し、`go version` で確認する。
- 予備バックエンド [whisper.cpp](https://github.com/ggml-org/whisper.cpp)（`--backend whisper`）: `whisper-cli` と GGML モデルファイル（例: `ggml-large-v3-turbo-q5_0.bin`）を使う。`whisper-cli` は `--whisper-cli`、`TRANSCRIBE_WHISPER_CLI`、`PATH` 上の `whisper-cli` の順に解決し、Linux では同じディレクトリを `LD_LIBRARY_PATH` へ補完して起動する。モデルは `--model` または `TRANSCRIBE_WHISPER_MODEL` で必須指定する。

### 初回モデルの自動ダウンロード

既定設定の初回実行時、`speech` が Hugging Face から `haas-ja-v1.5`（約 0.68 GB）と `silero-vad`（1.2 MB）を自動ダウンロードするためネットワーク接続が必要になる。合計約 0.68 GB で、待ち時間は回線速度に応じて数十秒〜数分かかる（GPU 実行時は初回のみシェーダ・カーネルのコンパイルにさらに数秒〜十数秒かかる）。

- 事前取得したい場合: `speech pull haas-ja-v1.5 silero-vad`（中断時は再実行で再開し、SHA-256 を検証する）
- 軽量モデルを使う場合: `--model haas-ja-v1.5:q4_k`（約 0.38 GB）。ローカルの `.gguf` ファイルも `--model` で指定できる（この場合も `silero-vad` は必要）
- モデル保存先: macOS `~/Library/Caches/speech.cpp/models`、Linux `~/.cache/speech.cpp/models`、Windows `%LOCALAPPDATA%\speech.cpp\models`（`SPEECH_MODEL_DIR` で変更可）

## ビルド方法と配置先

```bash
cd plugins/d-tool-set/tools/transcribe
go build .
```

実行ファイル `./transcribe`（Windows では `.\transcribe.exe`）が生成される。

- `d-transcribe` スキル（`plugins/d-tool-set/skills/d-transcribe/SKILL.md`）は `PATH` 上の `transcribe` またはスキル相対の `../../tools/transcribe/transcribe` を参照する。上のディレクトリでそのまま `go build .` すれば相対パスと一致するため、macOS / Linux では追加配置なしで動く。
- プラグインのインストール先と別の作業ディレクトリでビルドした場合や、どの場所からも `transcribe` で呼びたい場合は、生成されたバイナリを `PATH` 上のディレクトリ（例: `~/.local/bin`）へ置く。

### Windows での注意

- `go build .` の成果物は `transcribe.exe` になる。スキル相対パスには拡張子が付かないため、`transcribe.exe` を置いたディレクトリを `PATH` に追加し、`transcribe` コマンドで解決できるようにする。
- `ffmpeg` と `speech.exe` も `PATH` 上に必要になる。`winget` や `install.ps1` の実行後は新しい PowerShell 端末を開いて `PATH` を反映する。
- 既定のキャッシュ保存先は `%USERPROFILE%\.cache\d-tool-set\transcribe` になる。フラグの `~` 展開は `~/` のみ対応するため、Windows では絶対パスまたは `%USERPROFILE%` を渡す。

## 動作確認

手元に音声素材がなくても、`ffmpeg` で 2 秒の無音 WAV を作ってビルド済みバイナリと `speech` の連携を確認できる（初回はモデル取得を伴う）。

```bash
ffmpeg -hide_banner -loglevel error -y -f lavfi -i anullsrc=r=16000:cl=mono -t 2 /tmp/transcribe-check.wav
./transcribe /tmp/transcribe-check.wav --start 0 --end 2 --no-cache
```

終了コード `0` で次の 1 行 JSON が標準出力へ返れば導入完了となる。

```json
{"file":"/tmp/transcribe-check.wav","start":0,"end":2,"segments":[],"text":""}
```

Windows (PowerShell) では `/tmp/transcribe-check.wav` を `$env:TEMP\transcribe-check.wav`、`./transcribe` を `.\transcribe.exe` に読み替える。

## 使い方

```bash
transcribe <media-file> [--start T] [--end T] [--lang ja] [--backend speech|whisper] [--model NAME|PATH] [--speech-cli PATH] [--whisper-cli PATH] [--cache-dir DIR] [--no-cache]
```

オプションは `<media-file>` の前後どちらにも置ける。

### オプション

| オプション | 既定値 | 説明 |
| --- | --- | --- |
| `--start T` | `0` | 開始時刻。秒数（小数可、例: `12.5`）または `HH:MM:SS`（小数秒可、例: `00:01:30.5`）。 |
| `--end T` | ファイル末尾 | 終了時刻。指定時は `--start` より大きい値が必要。 |
| `--lang CODE` | `ja` | 認識言語コード。`speech asr --language` または `whisper-cli -l` へそのまま渡す。`haas-ja-v1.5` は `ja` と `auto` のみ受け付ける。 |
| `--backend NAME` | `TRANSCRIBE_BACKEND` または `speech` | 認識バックエンド。`speech` または `whisper` を指定する。 |
| `--model NAME\|PATH` | `speech`: `TRANSCRIBE_SPEECH_MODEL` または `haas-ja-v1.5`<br>`whisper`: `TRANSCRIBE_WHISPER_MODEL`（必須） | `speech` ではカタログの `NAME[:TYPE]`（例: `haas-ja-v1.5:q4_k`）または `.gguf` ファイルパス。`whisper` では GGML モデルファイルパス。 |
| `--speech-cli PATH` | `TRANSCRIBE_SPEECH_CLI` または `speech` | `speech` のパスまたはコマンド名。`--backend speech` 専用（`--backend whisper` と併用不可）。 |
| `--whisper-cli PATH` | `TRANSCRIBE_WHISPER_CLI` または `whisper-cli` | `whisper-cli` のパスまたはコマンド名。`--backend whisper` 専用（`--backend speech` と併用不可）。 |
| `--cache-dir DIR` | `~/.cache/d-tool-set/transcribe` | キャッシュ保存先ディレクトリ。 |
| `--no-cache` | `false` | キャッシュの読み込みと保存を無効化する。 |

### 実行例

既定の `speech.cpp`（`haas-ja-v1.5` + `silero-vad`）で日本語区間を文字起こしする例:

```bash
./transcribe /path/to/audio.wav --start 5 --end 12
```

別の `speech.cpp` モデル（多言語対応や軽量量子化など）を指定する例:

```bash
./transcribe /path/to/audio.wav --start 5 --end 12 --lang en --model qwen3-asr-0.6b
```

予備の `whisper.cpp` バックエンドを使う例:

```bash
./transcribe /path/to/audio.wav \
	--backend whisper \
	--start 5 \
	--end 12 \
	--lang ja \
	--model /path/to/ggml-large-v3-turbo-q5_0.bin \
	--whisper-cli /path/to/whisper-cli
```

### 出力仕様

成功時は標準出力へ JSON のみを 1 行で出力し、終了コード `0` で終了する。時刻はすべて元ファイル先頭を `0` とする絶対時刻（秒）。

```json
{
	"file": "/path/to/audio.wav",
	"start": 5,
	"end": 12,
	"segments": [
		{"start": 5, "end": 7, "text": "ぶら下がっている"},
		{"start": 7, "end": 10, "text": "この時かぶった傘が少し動いた"}
	],
	"text": "ぶら下がっているこの時かぶった傘が少し動いた"
}
```

失敗時は標準エラー出力へメッセージを出力し、非ゼロの終了コードで終了する。このとき標準出力は空になる。

### キャッシュ

結果 JSON は次の 8 要素の SHA-256 をキーにして `--cache-dir` へ保存する。

- 入力ファイルの絶対パス
- ファイルサイズ
- 更新時刻（ナノ秒）
- `start`
- `end`（省略時は末尾指定として区別）
- `lang`
- バックエンド名（`speech` または `whisper`）
- モデル識別子またはモデルファイルの絶対パス

バックエンド名を含むため、バックエンド切替前や別モデルのキャッシュとは衝突しない。一時ファイルへの書き込み後にリネームして保存する。

## テスト

テストはネットワークと実モデルを使わず、`speech` と `whisper-cli` のスタブ実行ファイルでパイプラインを検証する。

```bash
cd plugins/d-tool-set/tools/transcribe
go test ./...
```
