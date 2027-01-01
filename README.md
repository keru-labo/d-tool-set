# d-tool-set

computer use エージェントに不足している感覚を補うための、小さなツールとスキルの集まり。

computer use エージェントは画面（目）と GUI 操作（手）を持つが、音を聞けない。本リポジトリは、判断に欠けている感覚を小さなツールで1つずつ補う。

構造と考え方は poteto の pstack（および `pstack-claude`）を参考にしている。スキル本体は 1 つに保ち、Claude Code と Codex の両方で配布できるマニフェストを併置する。

## 収録しているもの

| 要素 | パス | 役割 |
| --- | --- | --- |
| プラグイン `d-tool-set` | [plugins/d-tool-set/README.md](plugins/d-tool-set/README.md) | Claude Code・Codex 向けの配布パッケージ |
| スキル `d-mode` | [plugins/d-tool-set/skills/d-mode/SKILL.md](plugins/d-tool-set/skills/d-mode/SKILL.md) | 動画の分析・編集・公開前チェックを依頼に合う工程で進める入口 |
| スキル `d-transcribe` | [plugins/d-tool-set/skills/d-transcribe/SKILL.md](plugins/d-tool-set/skills/d-transcribe/SKILL.md) | 指定区間の音声をタイムスタンプ付きで文字起こしする手順 |
| スキル `d-analyze-video-timeline` | [plugins/d-tool-set/skills/d-analyze-video-timeline/SKILL.md](plugins/d-tool-set/skills/d-analyze-video-timeline/SKILL.md) | 動画を章と時刻付きイベントに整理し、進行を可視化する手順 |
| スキル `d-resolve-cut-silence` | [plugins/d-tool-set/skills/d-resolve-cut-silence/SKILL.md](plugins/d-tool-set/skills/d-resolve-cut-silence/SKILL.md) | 発話を拾う音源を確認し、無音区間の候補を出して DaVinci Resolve の複製を間詰めする手順 |
| スキル `d-resolve-add-op-endcard` | [plugins/d-tool-set/skills/d-resolve-add-op-endcard/SKILL.md](plugins/d-tool-set/skills/d-resolve-add-op-endcard/SKILL.md) | 本編の同期を保ったままResolveでOPとエンドカードを追加する手順 |
| スキル `d-review-gameplay-publication` | [plugins/d-tool-set/skills/d-review-gameplay-publication/SKILL.md](plugins/d-tool-set/skills/d-review-gameplay-publication/SKILL.md) | ゲーム実況の公開可否と視聴者目線の見やすさを確認し、修正案を時刻付きで示す手順 |
| 補助 CLI `transcribe` | [plugins/d-tool-set/tools/transcribe/README.md](plugins/d-tool-set/tools/transcribe/README.md) | `ffmpeg` と `speech.cpp`（または `whisper.cpp`）で区間文字起こし JSON を返す Go 製 CLI |

## 導入手順

上から順に実行すると導入と動作確認まで完了する。

### 1. プラグインを導入する

Claude Code:

```text
/plugin marketplace add keru-labo/d-tool-set
/plugin install d-tool-set@d-tool-set
```

Codex:

```shell
codex plugin marketplace add keru-labo/d-tool-set
codex plugin add d-tool-set@d-tool-set
```

### 2. 前提ツールを入れる

`ffmpeg`、`speech.cpp`（`speech`）、Go 1.24 以上を用意する。

- `ffmpeg`: macOS `brew install ffmpeg` / Debian・Ubuntu `sudo apt install ffmpeg` / Windows `winget install Gyan.FFmpeg`（その他は [ffmpeg.org/download.html](https://ffmpeg.org/download.html)）
- `speech.cpp`（`speech`）:
  - macOS (Apple silicon) / Linux (x86-64): `curl -fsSL https://raw.githubusercontent.com/nyosegawa/speech.cpp/main/install.sh | sh`
  - Windows (x64, PowerShell): `irm https://raw.githubusercontent.com/nyosegawa/speech.cpp/main/install.ps1 | iex`
  - 導入後に新しい端末を開き `speech --version` で確認する（ソースビルド等は [speech.cpp のインストール手順](https://github.com/nyosegawa/speech.cpp/blob/main/docs/install.md)）
- Go 1.24 以上: [go.dev/dl](https://go.dev/dl/) または OS のパッケージマネージャで導入し、`go version` で確認する

### 3. 補助 CLI をビルドする

リポジトリルートから実行する（インストール済みプラグイン配下で作業する場合は `cd tools/transcribe`）:

```bash
cd plugins/d-tool-set/tools/transcribe
go build .
```

`./transcribe`（Windows では `.\transcribe.exe`）が生成される。macOS / Linux ではこの配置先がスキルの参照する `../../tools/transcribe/transcribe` と一致する。Windows や別ディレクトリでビルドした場合は、生成したバイナリを `PATH` 上へ置く。

### 4. 動作確認する

初回実行時に `speech` が `haas-ja-v1.5`（約 0.68 GB）と `silero-vad`（1.2 MB）を自動ダウンロードする（目安は回線速度次第で数十秒〜数分。`speech pull haas-ja-v1.5 silero-vad` で事前取得もできる）。

2 秒の無音 WAV を作って実行する:

```bash
ffmpeg -hide_banner -loglevel error -y -f lavfi -i anullsrc=r=16000:cl=mono -t 2 /tmp/transcribe-check.wav
./transcribe /tmp/transcribe-check.wav --start 0 --end 2 --no-cache
```

終了コード `0` で次の 1 行 JSON が出力されれば導入完了となる:

```json
{"file":"/tmp/transcribe-check.wav","start":0,"end":2,"segments":[],"text":""}
```

Windows (PowerShell) での読み替えやオプション一覧・キャッシュ仕様・`whisper.cpp` への切替は [plugins/d-tool-set/tools/transcribe/README.md](plugins/d-tool-set/tools/transcribe/README.md) を参照する。

## ライセンス

[MIT](plugins/d-tool-set/LICENSE)
