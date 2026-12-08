# SPEC — d-tool-set

エージェント（computer use 等）に不足している「耳」を補う道具セットを、
**プラグインとして配布できる形**にまとめる。

構造と考え方は poteto の pstack を参考にする:

- リポジトリ直下に `.claude-plugin/marketplace.json` を置き、配布の入口にする
- プラグイン本体は `plugins/d-tool-set/`（マニフェストは `.claude-plugin/plugin.json`）
- スキルは `skills/<name>/SKILL.md` の1フォルダ1スキル
- スキルの description には「いつ使うか／いつ使わないか」を明記する
- 本文は Workflow / Guardrails / Final Response の形で、手順と判断基準を書く（感覚の代替であること、検証の限界を正直に書く）

## 進め方

1. **skills から先に用意する**（現在ここ）— 最初のスキルは `ear`。
2. ツール（`tools/ear/ear.py`）は後から、スキルの契約に合わせて実装する。

## skills/ear — 選んだ区間の音声を文字で読むスキル

完成済み（`plugins/d-tool-set/skills/ear/SKILL.md`）。要点:

- computer use に無いのは耳だけ。判断に音の中身が要る時、推測せず対象区間だけ文字起こしして読む
- 区間は画面のタイムコード／イン・アウト／ユーザーの指示から決める。タイムライン時刻と素材時刻はオフセットで変換する
- 結果は元ファイル基準の絶対時刻で読む。固有名詞・数字は誤変換の容疑者として扱う
- 文字で運べないもの（笑いの勢い、間、感情）は運べないと明言し、最終確認は人の耳に残す

## tools/ear — 対象区間の音声を文字にして返す CLI（次のステップ）

スキルが呼ぶ本体。**実装言語は未定**（契約だけ先に固定する。名前も仮称）。
配布先は Claude Code / Codex の両方を想定し、マニフェストは `.claude-plugin/` と `.codex-plugin/`（＋ Codex 用 marketplace は `.agents/plugins/`）を併記する。スキル本体（SKILL.md）は共通フォーマットで1つ。

契約:

```
tools/ear/<tool> <media-file> --start <時刻> --end <時刻> [options]
```

- 時刻形式: 秒（`83.5`）または `HH:MM:SS(.mmm)` / `MM:SS`
- options: `--lang`（既定 `ja`）、`--model`（環境変数 `EAR_WHISPER_MODEL`）、`--whisper-cli`（環境変数 `EAR_WHISPER_CLI` か PATH）、`--cache-dir`（既定 `~/.cache/d-tool-set/ear`）、`--no-cache`
- 出力は stdout に JSON のみ:
  ```json
  {
    "file": "/abs/path/source.wav",
    "start": 83.5,
    "end": 103.5,
    "segments": [{"start": 84.0, "end": 89.2, "text": "…"}],
    "text": "全文を連結したもの"
  }
  ```
  segments の時刻は元ファイル基準（絶対時刻）。
- 失敗時は stderr に理由、非ゼロ終了、stdout は空。

実装方針:

- 実装言語は未定。決める時の観点: 配布のしやすさ（単一バイナリが楽か、ランタイム前提でよいか）、ffmpeg / whisper-cli の呼び出しやすさ
- 切り出しは `ffmpeg -ss/-to` で 16kHz mono WAV、文字起こしは whisper.cpp の `whisper-cli -oj` の JSON を読む（offsets はミリ秒→秒＋開始オフセット）
- キャッシュ: キーは（実パス、サイズ、mtime、start、end、lang、モデル名）のハッシュ。ヒット時は再実行しない
- テストはネットワーク・モデル不要（whisper-cli はスタブで代替し、オフセット計算とキャッシュを検証する）

## やらないこと

- 話者分離（素材が話者別に分かれている前提）
- 音量・無音などの測定ツール（必要になったら足す）
- フレーム取得ツール（画面は computer use が見ている）
- MCP 化（CLI が安定してから薄く包むのは可）
- Resolve 側の拡張・ブリッジ（本体には何も作らない）
