# d-tool-set

computer use エージェントが動画編集作業中に音声の中身を確認するためのプラグインリポジトリ。選んだ区間だけをローカル文字起こしするスキルと、その背後で動く小さな CLI の契約をまとめる。

computer use エージェントは画面（目）と GUI 操作（手）を持つが、音を聞けない。本リポジトリは素材全体を先に文字化せず、判断に必要な区間だけをその場で文字起こしして読めるようにする。

## 現在の状態

現在は仕様とプラグインの骨組み段階である。

- 最初のスキル `transcribe` の契約と手順を用意している。
- スキルが呼ぶ CLI 本体（`tools/transcribe/`）は未実装である。
- スキルとツールの名前は `transcribe` に決定済みで、未決は CLI の実装言語のみである。

## レビューの読み方

本リポジトリを確認する際は、次の順で読むと判断しやすい。

1. [SPEC.md](SPEC.md) で解決する問題、確定済みの設計判断と根拠、CLI 契約、未決事項を確認する。
2. [plugins/d-tool-set/skills/transcribe/SKILL.md](plugins/d-tool-set/skills/transcribe/SKILL.md) でエージェントが実行する手順、ガードレール、返答形式を確認する。
3. [plugins/d-tool-set/README.md](plugins/d-tool-set/README.md) と各マニフェスト（`.claude-plugin/marketplace.json`、`.agents/plugins/marketplace.json`、`plugins/d-tool-set/.claude-plugin/plugin.json`、`plugins/d-tool-set/.codex-plugin/plugin.json`）で配布設定を確認する。

## リポジトリ構成

構造と考え方は poteto の pstack（および `pstack-claude`）を参考にしている。スキル本体は 1 つに保ち、Claude Code と Codex の両方で配布できるマニフェストを併置する。

```text
.claude-plugin/marketplace.json          Claude Code 向け配布の入口
.agents/plugins/marketplace.json         Codex 向け配布の入口
README.md                                リポジトリ概要
SPEC.md                                  仕様、設計判断、CLI 契約、未決事項
plugins/d-tool-set/
  .claude-plugin/plugin.json             Claude Code 向けマニフェスト
  .codex-plugin/plugin.json              Codex 向けマニフェスト
  LICENSE                                MIT ライセンス
  README.md                              プラグイン本体 README
  skills/
    transcribe/
      SKILL.md                           選んだ区間の音声を文字で読むスキル
```

CLI 本体（`plugins/d-tool-set/tools/transcribe/`）は次の実装フェーズで追加する予定であり、現時点では存在しない。

## インストール

Claude Code と Codex の両方を配布先に想定している。現時点ではスキルのみ同梱されており、CLI 本体は未実装である。

### Claude Code

```text
/plugin marketplace add keru-labo/d-tool-set
/plugin install d-tool-set@d-tool-set
```

### Codex

```shell
codex plugin marketplace add keru-labo/d-tool-set
codex plugin add d-tool-set@d-tool-set
```

## ライセンス

[MIT](plugins/d-tool-set/LICENSE)
