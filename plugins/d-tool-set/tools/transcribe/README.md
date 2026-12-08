# transcribe

音声または動画ファイルの指定区間を文字起こしし、元ファイル基準の絶対時刻つき JSON を標準出力へ返す CLI ツール。Go 標準ライブラリのみで実装している。

## 前提

実行時に次の 3 つが必要。

- `ffmpeg` は対象区間を 16kHz モノラル PCM WAV へ切り出すために使い、`PATH` から解決する。
- `whisper-cli` は `whisper.cpp` の CLI バイナリで、`--whisper-cli`、`TRANSCRIBE_WHISPER_CLI`、`PATH` 上の `whisper-cli` の順に解決する。Linux では `whisper-cli` と同じディレクトリを `LD_LIBRARY_PATH` へ補完して起動する。
- Whisper モデルファイルは `whisper.cpp` 用の GGML モデル（例: `ggml-large-v3-turbo-q5_0.bin`）を `--model` または `TRANSCRIBE_WHISPER_MODEL` で指定する。

ビルドには Go 1.22 以上を使う。

## ビルド方法

```bash
cd plugins/d-tool-set/tools/transcribe
go build .
```

実行ファイル `./transcribe` が生成される。

## 使い方

```bash
transcribe <media-file> [--start T] [--end T] [--lang ja] [--model PATH] [--whisper-cli PATH] [--cache-dir DIR] [--no-cache]
```

オプションは `<media-file>` の前後どちらにも置ける。

### オプション

| オプション | 既定値 | 説明 |
| --- | --- | --- |
| `--start T` | `0` | 開始時刻。秒数（小数可、例: `12.5`）または `HH:MM:SS`（小数秒可、例: `00:01:30.5`）。 |
| `--end T` | ファイル末尾 | 終了時刻。指定時は `--start` より大きい値が必要。 |
| `--lang CODE` | `ja` | 認識言語コード。`whisper-cli -l` へそのまま渡す。 |
| `--model PATH` | `TRANSCRIBE_WHISPER_MODEL` | モデルファイルのパス。フラグと環境変数の両方が未設定なら失敗する。 |
| `--whisper-cli PATH` | `TRANSCRIBE_WHISPER_CLI` または `whisper-cli` | `whisper-cli` のパスまたはコマンド名。 |
| `--cache-dir DIR` | `~/.cache/d-tool-set/transcribe` | キャッシュ保存先ディレクトリ。 |
| `--no-cache` | `false` | キャッシュの読み込みと保存を無効化する。 |

### 実行例

```bash
./transcribe /path/to/audio.wav \
	--start 5 \
	--end 12 \
	--lang ja \
	--model /path/to/ggml-large-v3-turbo-q5_0.bin \
	--whisper-cli /path/to/whisper-cli
```

環境変数でモデルと実行ファイルを指定する例:

```bash
export TRANSCRIBE_WHISPER_MODEL=/path/to/ggml-large-v3-turbo-q5_0.bin
export TRANSCRIBE_WHISPER_CLI=/path/to/whisper-cli
./transcribe /path/to/audio.wav --start 00:00:05 --end 00:00:12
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

結果 JSON は次の 7 要素の SHA-256 をキーにして `--cache-dir` へ保存する。

- 入力ファイルの絶対パス
- ファイルサイズ
- 更新時刻（ナノ秒）
- `start`
- `end`（省略時は末尾指定として区別）
- `lang`
- モデルファイルの絶対パス

一時ファイルへの書き込み後にリネームして保存する。`--no-cache` を渡すと読み込みと書き込みの両方をスキップする。

## テスト

テストはネットワークと実モデルを使わず、`whisper-cli` のスタブ実行ファイルでパイプラインを検証する。

```bash
cd plugins/d-tool-set/tools/transcribe
go test ./...
```
