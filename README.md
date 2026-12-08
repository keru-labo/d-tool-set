# d-tool-set

エージェントに足りない感覚を補う、プラグインとして配布できる形の道具セット。

computer use は目（画面）と手（GUI 操作）を持つが、音を聞けない。
このリポジトリは、その「耳」を skills と小さなツールでエージェントに足す。

## 形

pstack（poteto）の構造と考え方を参考にした、プラグインモノレポ。

```
.claude-plugin/marketplace.json     配布の入口
plugins/d-tool-set/
  .claude-plugin/plugin.json        プラグインのマニフェスト
  skills/<name>/SKILL.md            スキルは1フォルダに1つ
  tools/                            スキルが呼ぶ小さなツール
SPEC.md                             設計と契約
```

## 進め方

1. **skills から先に用意する**（いまここ）— `skills/ear` が最初のスキル。
2. ツールは後から、スキルの契約に合わせて実装する。

## ear

動画・音声ファイルの「選んだ区間」だけを文字起こしし、元ファイル基準の時刻つきで返す。
全部を先に文字化しない。要る区間だけ、その場で聞く。
