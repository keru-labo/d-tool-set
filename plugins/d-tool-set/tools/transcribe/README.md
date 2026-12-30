# transcribe

音声または動画ファイルの指定区間を文字起こしし、元ファイル基準の絶対時刻つき JSON を標準出力へ返す CLI ツール。Go 標準ライブラリのみで実装している。

## 前提

実行時に `ffmpeg` と、使用するバックエンドの CLI が必要。

- `ffmpeg` は対象区間を 16kHz モノラル PCM WAV へ切り出すために使い、`PATH` から解決する。
- 既定バックエンド [speech.cpp](https://github.com/nyosegawa/speech.cpp)（`--backend speech`）は `speech` CLI を使い、常に `--vad silero-vad` を併用する。`--speech-cli`、`TRANSCRIBE_SPEECH_CLI`、`PATH` 上の `speech` の順に解決する。既定モデル `haas-ja-v1.5`（や他のカタログモデル）と `silero-vad` は初回実行時に `speech` が自動ダウンロードするためネットワーク接続が必要になる。ローカルの `.gguf` モデルファイルも `--model` で指定できる（この場合も `silero-vad` は事前取得または初回ダウンロードが必要）。
- 予備バックエンド `whisper.cpp`（`--backend whisper`）は `whisper-cli` と GGML モデルファイル（例: `ggml-large-v3-turbo-q5_0.bin`）を使う。`whisper-cli` は `--whisper-cli`、`TRANSCRIBE_WHISPER_CLI`、`PATH` 上の `whisper-cli` の順に解決し、Linux では同じディレクトリを `LD_LIBRARY_PATH` へ補完して起動する。モデルは `--model` または `TRANSCRIBE_WHISPER_MODEL` で必須指定する。

ビルドには Go 1.27 以上を使う。

## ビルド方法

```bash
cd plugins/d-tool-set/tools/transcribe
go build .
```

実行ファイル `./transcribe` が生成される。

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
