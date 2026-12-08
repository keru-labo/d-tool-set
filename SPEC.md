# d-tool-set 仕様

computer use エージェントが動画編集作業中に「この区間の音声は何を言っているか」を確認できるよう、選んだ区間だけをローカル文字起こしするスキルと小さな CLI をプラグインとして配布する。

現在の対象範囲は、プラグインの骨組み、仕様の確定、および最初のスキル `transcribe` の契約定義までとする。CLI 本体の実装は次のフェーズで行う。

## 解決する問題

computer use エージェントは画面（目）と GUI 操作（手）を持つが、音を聞けない。動画編集では、カット位置の決定、字幕の内容確認、言い間違いの検出など、音声の中身が分からないと判断できない場面が頻発する。

音が聞けない状態で編集を続けると、画面上の波形や断片的な情報から内容を推測するしかなく、誤カットや誤字幕が起きる。本プロジェクトは、編集判断に必要な区間の音声だけをその場で文字化し、元ファイル基準の時刻つき JSON としてエージェントへ渡すことでこの欠落を補う。

## 確定済みの設計判断と根拠

以下の 7 点は確定済みの方針であり、本仕様の前提として固定する。

1. **Resolve 側には何も作らない。**
   DaVinci Resolve の拡張、Lua ブリッジ、専用 MCP サーバを作ると、編集ソフトのバージョン依存や導入コストが膨らむ。公式 MCP や Studio 版課金も前提にしない。編集ソフトは computer use の画面と GUI 操作のまま扱い、本プラグインはエージェント側のスキルとローカル CLI だけで完結させる。
2. **素材全体を先に文字起こししない。**
   長尺素材の全量文字起こしは処理時間とコンテキスト消費が大きく、大半の区間は編集判断に使わない。判断が必要な区間だけをその場で処理し、同一区間の再参照はキャッシュで賄う。
3. **耳ツールはエージェント側に置く小さなローカル CLI とする。**
   素材ファイルと時刻範囲を受け取り、`ffmpeg` で対象区間だけを切り出してローカル ASR で文字起こしし、元ファイル基準の絶対時刻つき JSON を返す。ローカル実行にすることで外部 API 依存やネットワーク遅延を避ける。
4. **スキルを先に用意し、ツール実装を後にする。**
   エージェントがいつ呼び、結果をどう読み、何を根拠と限界とするかという利用側の契約を先に固定すれば、CLI の入出力仕様と異常系の振る舞いがぶれない。
5. **配布先は Claude Code と Codex の両方とする。**
   スキル本体（`SKILL.md`）は両環境で共通の 1 ファイルに保てる。構造と考え方は poteto の pstack（および `pstack-claude`）に倣い、リポジトリ直下にマーケットプレイス定義、プラグイン直下に各環境のマニフェストを併置する。
6. **最初のスキルに `disable-model-invocation` を付けない。**
   ユーザーが明示的に切り替えるモード系スキルとは異なり、編集作業中に音声確認が必要になった場面でエージェントが自律的に呼ぶ道具であるため、モデルからの呼び出しを許可する。
7. **最初のスキルとツールの名前は `transcribe` とする。**
   道具の比喩（耳という器官）ではなく、作業中に音声を文字起こしして確認する行為を直接表す名前に決定した。スキルディレクトリ（`skills/transcribe/`）、`SKILL.md` の `name`、CLI 配置パス（`tools/transcribe/`）、環境変数接頭辞（`TRANSCRIBE_`）、キャッシュパス（`~/.cache/d-tool-set/transcribe`）をすべて `transcribe` で統一する。

## プラグイン構成

現在リポジトリに実在するファイル構成は次の通りである。

```text
.claude-plugin/marketplace.json                  Claude Code 向けマーケットプレイス定義
.agents/plugins/marketplace.json                 Codex 向けマーケットプレイス定義
README.md                                        リポジトリ概要とレビューの読み方
SPEC.md                                          本仕様書
plugins/d-tool-set/
  .claude-plugin/plugin.json                     Claude Code 向けプラグインマニフェスト
  .codex-plugin/plugin.json                      Codex 向けプラグインマニフェスト
  LICENSE                                        MIT ライセンス
  README.md                                      配布プラグインの説明
  skills/
    transcribe/
      SKILL.md                                   最初のスキル
```

次フェーズで CLI 本体を実装する際は、`plugins/d-tool-set/tools/transcribe/` を追加する。現時点では未作成である。

## スキル契約（`plugins/d-tool-set/skills/transcribe/SKILL.md`）

スキルの実体は `plugins/d-tool-set/skills/transcribe/SKILL.md` に置く。スキルが強制する境界は次の 5 点である。

- **起動境界。** 編集判断に特定区間の発話内容が必要な時だけ使う。内容が既知の場合、対象区間を含む文字起こしが既にある場合、または言葉ではなく声の勢い、間、感情の判断が必要な場合は使わない。
- **時刻系の変換。** タイムライン時刻と素材ファイル時刻は別系統として扱い、クリップのオフセットで変換してからツールへ渡す。
- **出力の読み方。** カット位置や字幕時刻には元ファイル基準の絶対時刻を持つ `segments[].start` と `segments[].end` を使い、`text` は内容把握に限定する。固有名詞、数字、同音異義語は誤認識の候補として扱う。
- **ツール失敗時の振る舞い。** ツールが未導入、または非ゼロ終了した場合は stderr の理由を報告して停止し、発話内容を推測で補わない。
- **検証の限界。** 文字起こしは編集判断の材料であり、公開前の最終確認は人の耳に残す。

## CLI 契約（次フェーズで実装）

スキルが呼び出す CLI の入出力契約を先に固定する。実装言語および実行ファイル名は未定のため、コマンド名は `<tool>` と表記する。

### 呼び出し形式

```text
<plugin-root>/tools/transcribe/<tool> <media-file> --start <time> --end <time> [options]
```

時刻形式は秒（例: `83.5`）、`MM:SS(.mmm)`、または `HH:MM:SS(.mmm)` を受け付ける。

| オプション | 既定値 | 説明 |
| --- | --- | --- |
| `--lang` | `ja` | 文字起こし言語コード |
| `--model` | 環境変数 `TRANSCRIBE_WHISPER_MODEL` | ローカル ASR モデルファイルのパス |
| `--whisper-cli` | 環境変数 `TRANSCRIBE_WHISPER_CLI` または `PATH` 上の `whisper-cli` | 呼び出す `whisper-cli` 実行ファイル |
| `--cache-dir` | `~/.cache/d-tool-set/transcribe` | キャッシュ保存ディレクトリ |
| `--no-cache` | 無効 | キャッシュを読まずに再実行する |

### 出力と終了コード

- **成功時。** 終了コード `0` を返し、stdout に JSON のみを出力する。進捗表示や警告は stdout に混ぜない。
- **失敗時。** 非ゼロ終了とし、失敗理由を stderr に出力し、stdout は空にする。

成功時の JSON 形式は次の通りである。`segments` の `start` と `end` は切り出し区間内ではなく、元ファイル基準の絶対時刻（秒）とする。

```json
{
  "file": "/abs/path/source.wav",
  "start": 83.5,
  "end": 103.5,
  "segments": [
    {
      "start": 84.0,
      "end": 89.2,
      "text": "発話テキスト"
    }
  ],
  "text": "全セグメントを連結したテキスト"
}
```

### 処理とキャッシュ方針

- **区間切り出し。** `ffmpeg` の `-ss` と `-to` で対象区間だけを 16kHz モノラル WAV として一時切り出しする。
- **文字起こしと時刻補正。** `whisper.cpp` の `whisper-cli -oj` が出力する JSON を読み込み、ミリ秒単位のオフセットを秒へ変換し、切り出し開始時刻を加算して元ファイル基準の絶対時刻にする。
- **キャッシュ。** 素材ファイルの実パス、ファイルサイズ、mtime、`start`、`end`、`lang`、モデル名の組をハッシュしてキーにする。ヒット時は `ffmpeg` と `whisper-cli` を実行せずキャッシュ結果を返す。

## 未決事項（レビューで判断する点）

スキル名とツール名は `transcribe` に決定済みである。現時点で未定のまま残しているのは次の 1 点のみとし、本 PR のレビューで方針を決める。

1. **CLI の実装言語（未定）。**
   特定言語（Python 等）に決め打ちせず、CLI 契約だけを固定している。判断観点は、配布のしやすさ（単一バイナリ配布か、ランタイム前提か）、`ffmpeg` と `whisper-cli` のサブプロセス制御と JSON 処理の簡潔さ、Claude Code と Codex のプラグインへの同梱方法である。

## 検証の考え方

### 現フェーズ（骨組み・仕様・スキル）

pstack の `create-plugin` 品質ゲートに基づき、次の項目を実ファイルに対して検証する。

1. 4 つのマニフェスト（`.claude-plugin/marketplace.json`、`.agents/plugins/marketplace.json`、`plugins/d-tool-set/.claude-plugin/plugin.json`、`plugins/d-tool-set/.codex-plugin/plugin.json`）が `python3 -m json.tool` で妥当な JSON として解析できること。
2. Claude Code と Codex の両マニフェストで、共通メタデータ（`name`、`version`、`author` / `owner`、`license`、`homepage`、`repository`、`keywords`）が一致していること。
3. マニフェストが宣言する全パス（`source`、`source.path`、`skills`）が相対パスで、親ディレクトリ参照を含まず、実在するディレクトリを指していること。
4. `plugins/d-tool-set/skills/transcribe/SKILL.md` が `name` と `description` の YAML フロントマターを持ち、`Workflow` / `Guardrails` / `Final Response` の構成を満たしていること。
5. `SPEC.md`、`README.md`、`plugins/d-tool-set/README.md` の記載が実在ファイル構成と矛盾しないこと（未作成の `tools/` を実在するように書かない）。

### 次フェーズ（CLI 実装時）

ネットワーク接続と実 ASR モデルを使わない決定論的テストを用意する。`whisper-cli` をスタブに差し替え、時刻形式の解釈、切り出し開始時刻のオフセット加算、キャッシュのヒット／ミス、異常系での非ゼロ終了と stdout 空出力を自動検証する。

## スコープ外（やらないこと）

- DaVinci Resolve 側の拡張、Lua ブリッジ、専用 MCP サーバの作成
- 話者分離（話者別の録音トラックがある前提）
- 音量、無音区間、ピーク値などの音響測定ツール（必要になった時点で別ツールとして検討）
- 画面フレーム取得ツール（画面は computer use が直接参照する）
- 初期段階での MCP サーバ化（CLI 契約が安定してから薄く包むことは将来的に可）
