# 設計：nagent が足した記録を読む（RFP 追補 B）

> 状態: 承認済み（2026-12-08）。独立した検証の 1 回目を受けて直したもの（4 章）。判断を仰いだ 3 点も、書いたとおりに承認された。実装した（2026-12-09。確かめた結果は RFP の議論の記録）
> 対応する要件: [RFP 追補 B](agent-report-rfp.ja.md)（2026-12-08 承認）

RFP 追補 B の項目（外れの理由・前置きの内訳・モデルの呼び出しの時間・知らせが始めたターン・裏の仕事とアラーム・知らない種類の記録）をどう作るかを書く。1 章が概念の設計、2 章が詳細の設計、3 章が開発の計画である。

照らした nagent は v0.12.0（`internal/session/session.go`、`internal/agent/prefixtrack.go`、`internal/agent/agent.go`、`internal/background`、`internal/tui/notices.go`、設計 §19・§20）である。

## 1. 概念の設計

### 1.1 部品と受け持ち

新しい部品は作らない。今の部品に足す。

| 部品 | 今の役目 | 足すもの | RFP の項目 |
|---|---|---|---|
| `internal/aggregate/aggregate.go` | 1 つのランタイムの集計、決まった語の集合 | 3 種類を既知にする。知らせが始めたターン。裏の仕事の件数。呼び出しの時間。語の集合 | B.2 の知らせ・裏の仕事・時間・知らない種類 |
| `internal/aggregate/maincalls.go` | メインの呼び出しを 1 回ずつ見て、表に振り分ける | 外れの理由の 2 つの表。前置きの内訳 | B.2 の外れの理由・前置きの内訳 |
| `internal/aggregate/report.go` | 出力の形 | 新しい項目の型 | B.2 の出力 |
| `cmd/root.go` | フラグと出力 | 変えない。フラグは足さない | B.2 の現地での使い方 |
| `internal/render` | JSON と表 | 変えない。表は JSON の形から組まれる | — |

### 1.2 決まりごと（契約）

- **読むもの**：nagent がすでに書いている記録だけ。`prompt_composition`・`background`・`notice_turn` の 3 種類と、`usage` の欄 `prefix`・`history`・`history_cause`・`since_prev_ms`・`call_ms`・`attempt_ms`・`first_chunk_ms`。
- **読まないもの**：`background` の `id`・`origin_session`・`lane`・`exit_status`・`duration_ms`・`late_ms`。`usage` の `cache_write`（RFP B.3 の範囲外）。
- **出すもの**：数と決まった語だけ。記録の中の語は、2.1 の集合と照らす。合わない語は `other`、欄が無いか空なら `unrecorded` にする（今の `closedSet`）。語そのものを出力に写すことはない。
- **新しい項目は nagent の出力にだけ現れる**：gem-agent と lagent の出力には項目そのものが無い。nagent では、数える記録が 1 件も無くても項目を出す（「無い」と「古い agent-report」を見分けられる）。
  - 仕掛けは今の `tokens_by_backend_kind`・`by_backend_kind` と同じで、`omitzero` と「nagent のときだけ空でない入れ物」である。map と表（配列）はそのまま同じ形にできる。数と分布だけを持つ項目（`notice_turns`・`prompt_composition`・`background`）は、値の構造体だと 0 件のときに落ちるので、ポインタで持つ（nagent では空の構造体を指し、ほかのランタイムでは nil）。
- **足すのは出力の形（スキーマ 1）への項目の追加だけ**：名前の変更と削除はしない。スキーマの版は 1 のまま。
- **今の項目で変わる数**：
  - `turns.rounds_per_turn`（2.5）。`notice_turn` のある記録（nagent v0.10.0 から）で変わる。
  - `anomalies.unknown_record_kinds`（2.7）。3 種類のある記録（nagent v0.9.0 から）で変わる。
  - 3 種類の記録のうち形が壊れたものは、知らない種類の数から読めない行の数（`anomalies.unreadable_lines`）へ移る。
  - ほかの今の項目は変わらない。`usage` の新しい欄は、型が崩れていても記録を失わない読み方にする（2.2）。
- **記録が始まる前は「記録なし」**：欄の無い呼び出しを 0 や「変わっていない」に数えない。

### 1.3 範囲外

RFP B.3 のとおり。加えて、設計で決めたこと：

- **`--by-version` の行には何も足さない**（RFP B.2「設計で決める」）。追補 B の発端の 3 つの問いは、どれも全体の数で答えられる。版ごとに分けると、行の数だけ表が増える（今回の現地の出力では 10 版）。新しい欄は v0.9.0 からしか無いので、比べられる版も少ない。版を絞って見たいときは `--since` で期間を狭める。版ごとの内訳が要る場面が出たら、そのとき追補にする。承認のときに判断を仰ぐ点である（3.2）。

## 2. 詳細の設計

### 2.1 語の集合

nagent の今のコードが書く語を、そのまま集合にする。

| 欄 | 集合 | nagent の定義の場所 |
|---|---|---|
| `usage.prefix`、`prompt_composition.prefix` | `first`・`same`・`system`・`tools`・`both` | `prefixtrack.go` の `Prefix*` |
| `usage.history` | `first`・`kept`・`rewritten` | `History*` |
| `usage.history_cause` | `start`・`resume`・`clear`・`compaction`・`unknown` | `HistoryCause*` |
| `prompt_composition.causes` | `start`・`resume`・`clear`・`mcp_reload`・`mcp_settings`・`skills_reload`・`grant`・`mcp_load` | `CauseWords` |
| `prompt_composition.parts` の鍵 | `security`・`base`・`project_instructions`・`skills`・`memory`・`mcp_servers`・`mcp_forms`・`mcp_trigger`・`other` | `PartNames` |
| `background.op` | `alarm_set`・`alarm_fired`・`alarm_cancelled`・`job_started`・`job_ended`・`job_stopped`・`job_timed_out`・`job_failed`・`swept` | `background.go`・`jobs.go` の `Op*` |
| `background.by` | `model`・`operator`・`session_end`・`clear`・`timeout`・`ceiling`・`startup_sweep` | `By*` |
| `notice_turn.outcome` | `started`・`held_at_bound` | `tui/notices.go` |

- `job_failed` は nagent の設計 §20.15 の一覧に無いが、コードは書く。コードに揃える。
- nagent が後から語を足したら、この道具が追うまで `other` に数えられる。`other` が 0 でないことが、追う合図になる。

### 2.2 外れの理由（`main_calls.by_change`・`main_calls.unchanged_by_gap`）

- **読む欄**：メインの呼び出しの `usage` の `prefix`・`history`・`history_cause`・`since_prev_ms`。
- **新しい欄の読み方**：`usage` の新しい欄（2.4 の時間の欄も）は、型を決めずに受けて、後から読む（今の `message` の `content` と同じ寛容な読み方）。文字列でない語と、数でない時間は、欄が無いものとして扱う。
  - 理由：今の `usageRecord` は、欄の型が 1 つでも崩れると記録を丸ごと読めない行にする。新しい欄を型付きで足すと、今は数えられている記録が、新しい欄の崩れで `tokens`・`main_calls` から落ちる道ができる。足した欄が、今の数を減らしてはならない（1.2）。
  - 今ある欄の読み方は変えない。今ある欄の型が崩れた記録は、今のとおり読めない行になる。
- **表 1 `by_change`**：メインの呼び出しを、ちょうど 1 つの行に入れる。nagent が書く組み合わせだけに名前の付いた行を当て、ほかは `other` にする。上から順に当てはめる。

| 順 | 行 | 条件 |
|---|---|---|
| 1 | `unrecorded` | `prefix` の欄が無いか空（v0.9.0 より前の記録） |
| 2 | `first_start`・`first_resume`・`first_clear`・`first_model_switch`・`first_other` | `prefix` も `history` も `first`。`history_cause` が `start`・`resume`・`clear`・`model_switch` ならその行、ほかは `first_other`（`first_model_switch` は 2026-12-19 に足した。nagent v0.19.0 が `/model` のたびにこの原因を書くため） |
| 3 | `both_changed`・`system_changed`・`tools_changed` | `prefix` が `both`・`system`・`tools` で、`history` が `kept` か `rewritten` |
| 4 | `history_compaction`・`history_unknown`・`history_other` | `prefix` が `same` で `history` が `rewritten`。`history_cause` が `compaction`・`unknown` ならその行、ほかは `history_other` |
| 5 | `unchanged` | `prefix` が `same` で `history` が `kept` |
| 6 | `other` | 上のどれにも合わない（集合に無い語、`history` の無い記録、nagent が書かない組み合わせ） |

  - **nagent が書く組み合わせ**（`prefixtrack.go` の `before`）：比べるものが無いときは `prefix` も `history` も `first`。あるときは `prefix` が `same`・`system`・`tools`・`both` のどれかで、`history` が `kept` か `rewritten`。ほかの組み合わせは書かない。
  - **順の根拠**：リクエストは、システムプロンプトと宣言（前置き）が先で、会話が後ろに並ぶ。キャッシュは頭から一致した分だけ効く。前置きが変われば全体が新しく、前置きが同じで会話が書き換わったなら前置きの分は使い回せる。だから「頭に近い方の変化」を先に取る（今の `tools_or_prompt_changed` と同じ考え）。前置きも会話も変わった呼び出しは、3 の行に入る。
  - **行の並び**（出力の順）：`unchanged`、`history_compaction`、`history_unknown`、`history_other`、`system_changed`、`tools_changed`、`both_changed`、`first_start`、`first_resume`、`first_clear`、`first_model_switch`、`first_other`、`unrecorded`、`other`。変わっていないものから、全部が新しいものへ並べる。空の行も出す（今の表と同じ）。
  - **行の中身**：今の `CallCell`（呼び出しの数・プロンプトとキャッシュのトークン数・当たった回数・当たったときと外れたときの待ち時間）。待ち時間は今の `main_calls` と同じもの（記録の時刻から計る）で、`call_ms` ではない。
  - **合計**：全部の行の `calls` の和は `main_calls.calls` に一致する。
- **表 2 `unchanged_by_gap`**：表 1 の `unchanged` の呼び出しを、`since_prev_ms` で今の時間の段（`under_30s` … `900s_and_over`、`gapBucket`）に分ける。
  - `since_prev_ms` が無いか 0 以下の呼び出しは、行 `unrecorded` に入れる（nagent は測れなかった時間を書かない）。この行は段の後ろに置く。
  - 全部の行の `calls` の和は、表 1 の `unchanged` の `calls` に一致する。
  - `since_prev_ms` は、nagent が測った「前のメインの呼び出しが返ってから、今回を送るまで」である。今の `by_idle` は、同じ間をこの道具が記録の時刻から推したものである。2 つは別の物差しなので、行ごとの数は揃わない。
- **今の表との関係**：`after_reset`・`by_idle`・`by_prefix_age`・`after_mcp_load` は変えない。新しい 2 つの表は、同じ呼び出しを別の切り口で並べたものである。
- **数える場所**：`track` の `usage` の枝で、メインの呼び出しを数えるところ（`mainCall`）に、読んだ欄を渡す。期間の外の呼び出しは、今と同じく数えない。
- **読み方（README に書く）**：`unchanged` で当たらなかった呼び出しが、nagent の側に理由の無い外れである。`unchanged_by_gap` で、そのうち間が空いたものと空いていないものが分かる。表が示すのは nagent が比べた結果で、送り先がキャッシュをどう持つかではない。

### 2.3 前置きの内訳（`prompt_composition`）

- **読む記録**：`prompt_composition`。`causes`（語の並び）、`prefix`、`system_bytes`、`parts`（語 → バイト数）、`decl`（`builtin`・`builtin_bytes`・`mcp`・`mcp_bytes`）。
- **読めない記録**：記録の JSON が形に合わなければ（`causes` が配列でない、`parts` が map でないなど）、読めない行に数え、どこにも入れない。
- **出力 `prompt_composition`**（`Runtime` の項目。nagent だけ）：
  - `records`：期間の中の記録の数。
  - `by_prefix`：`prefix` の語ごとの記録の数。
  - `by_cause`：理由の語ごとに `records`（その語を持つ記録の数）と `prefix_same`（そのうち `prefix` が `same` の記録の数）。
    - 1 つの記録が 2 語を持てば、両方の語に数える（`/clear` は `clear` と `mcp_reload` を持つ）。だから `by_cause` の和は `records` を超えうる。
    - 1 つの記録は、出力の 1 つの鍵に 1 回だけ数える。同じ語が 2 度あっても 1 回、集合に無い語が 2 つあっても `other` に 1 回である。`causes` が無いか空の記録は `unrecorded` に数える。
    - 出るのは数えた語だけである（今の `by_tier`・`by_lane` などの語ごとの map と同じ）。
  - `first`：セッションの最初の前置きの大きさ。
    - **定義**：そのセッションのファイルで最初に現れた `prompt_composition` で、それより前にメインの呼び出しを 1 つも見ていないもの。
    - 印を 2 つ使う。今の `sawMain`（メインの呼び出しを見たか）と、新しい「前置きの記録を見たか」である。どちらも、期間の外の記録でも進める（最初の呼び出しの入力と同じ決まり）。数えるのは、その記録そのものが期間の中にあるときだけである。1 つ目の記録が期間の外なら、期間の中の 2 つ目は数えない。
    - 中身：`n`（数えた記録の数）、`system_bytes`、`parts`（2.1 の 9 語と `unlisted`）、`decl_builtin`・`decl_builtin_bytes`・`decl_mcp`・`decl_mcp_bytes`。どれも `Spread`（`n`・`p10`・`p50`・`p90`・`max`）。
    - `parts` の鍵が 2.1 の集合に無いとき：そのバイト数を `unlisted` に足す（1 つの記録の中の知らない鍵をまとめて 1 つの値にする）。鍵の文字列は出さない。記録に鍵が無い語は 0 として数える。
    - **限界（README に書く）**：
      - v0.9.0 より前に始まって v0.9.0 以後に再開したセッションは、古い部分にメインの呼び出しの使用量の記録があれば、`first` に入らない（`first_call_prompt_tokens` が「セッションそのものの最初の呼び出し」だけを数えるのと揃う）。
      - nagent は、この記録を呼び出しの前に書き、使用量の記録はトークンの数が返ったときだけ書く。最初の呼び出しが失敗したセッションと、数を返さないサーバーのセッションでも、最初の 1 件は `first` に入る。送ろうとした前置きの内訳であることは変わらない。
    - **読み方（README に書く）**：部分ごとの分布は別々に取る。部分の `p50` を足しても、`system_bytes` の `p50` にはならない。バイトはトークンではない（RFP B.3）。
- **数える場所**：`track` に `prompt_composition` の枝を足す（2 つの印を期間の外でも進めるため）。数えるのは期間の中の記録だけである。

### 2.4 モデルの呼び出しの時間（`model_call_time`）

- **読む欄**：すべての `usage` の `call_ms`・`attempt_ms`・`first_chunk_ms`。読み方は 2.2 のとおり寛容にする。
- **出力 `model_call_time`**（`Runtime` の項目。nagent だけ）：呼び出しの種類（今の `tokens` と同じ鍵。`source` を `tokenSources` で絞ったもの）ごとに次の数。
  - `calls`：その種類の `usage` の記録の数。`tokens` の同じ鍵の `calls` に一致する。
  - `timed`：`call_ms` が 1 以上の記録の数。以下の時間は、この記録だけから取る。
  - `call_sec`（`Dist`）と `call_sec_total`：`call_ms` を秒にしたもの。呼び出しの始めから返るまでで、再試行と待ちを含む（nagent 設計 §19.5）。
  - `attempt_sec_total`：`attempt_ms` が 1 以上のものの合計を秒にしたもの。`call_sec_total` との差が、答えた試行より前に使った時間である。nagent は `call_ms` と `attempt_ms` を必ず一緒に書く。
  - `first_chunk_sec`（`Dist`）：`first_chunk_ms` が 1 以上の記録の分布。`n` が、最初の塊の時刻を持つ記録の数である。
  - 秒は小数 1 桁に丸める（今の `dist` と合計の丸めと同じ）。
- **0 以下の値**：nagent は測った値を 1 以上で書き、測っていない欄を書かない。0 以下の値は「測っていない」として扱い、分布にも合計にも入れない。
  - 2 回目の検証を受けて、範囲をはっきりさせた（4 章）：時間として読むのは、1 以上で int64 に収まる数だけである。nagent はミリ秒を int64 の整数で書くので、それより小さい数（0.5 など）も、収まらない数も、nagent が書いたものではない。どちらも「測っていない」として扱う。上の限りが無いと、桁外れの値を数百件足したところで合計が浮動小数の範囲を出て、報告そのものが出せなくなる。`since_prev_ms`（2.2）も同じ読み方である。
- **見出しの無いファイル**：取り込みの評価の呼び出し（`intake`）は、今 `tokens` に数えている。時間も同じ道で数える。
- **数える場所**：`addTokens`。トークンを数えるのと同じ記録・同じ鍵で数えるので、`calls` が `tokens` と食い違わない。
- **限界（`not_recorded` と README に書く）**：
  - v0.9.0 より前の記録には時間の欄が無い。`calls` と `timed` の差で分かる。
  - `agentic_file_search` の記録は、子の呼び出しの和で、時間を持たない。`web_search` と `web_fetch` は最初の塊の時間を持たない（nagent 設計 §19.5）。
  - 失敗して使用量の記録を書かなかった呼び出しは、時間も無い（今の `calls_without_usage` と同じ）。
- **今の項目との関係**：`main_calls.wait_sec` は、この道具が記録の時刻から計った待ちで、変えない。`model_call_time.main.call_sec` は、nagent が呼び出しの中で測った時間である。前者は、前の仕事の終わりから使用量の記録までを計るので、後者より長く出る。

### 2.5 知らせが始めたターン（`notice_turns`、`turns` の直し）

- **nagent の書き方**（`tui/notices.go` の `startNoticeTurn`、`agent.go` の `RunNotices`）：
  - 知らせだけのターンを始めるとき、先に `notice_turn`（`outcome` が `started`）を書き、その後に `note from nagent:` で始まる利用者の役のメッセージを入れ、モデルのラウンドが続く。記録は TUI の処理の中で同期に書かれ、ターンはその後に始まるので、順は入れ替わらない。
  - 利用者の文と一緒に届く知らせは、利用者のターンである。`notice_turn` は書かれず、知らせのメッセージの後に利用者のメッセージが続く。
  - 上限で取り置いたときは `notice_turn`（`outcome` が `held_at_bound`）だけを書き、ターンは始まらない。
- **今の数え違い**：`note from nagent:` で始まるメッセージは操作者のターンを始めない（正しい）。だが開いている操作者のターンも閉じないので、知らせのターンのラウンドが、直前の操作者のターンに足される。
- **直し**：`sessionState` に、知らせのターンの中かどうか（`inNotice`）とそのラウンド数を持たせる。
  - `notice_turn` で `outcome` が `started`：開いている操作者のターンを閉じ（`endTurn`）、開いている知らせのターンも閉じて、新しい知らせのターンを開く。数えるのは、記録が期間の中のときだけ（操作者のターンと同じ決まり）。
  - `notice_turn` で `outcome` がほかの値：ターンの状態を変えない。
  - 利用者の役のメッセージで、ランタイムの差し込みでないもの（操作者の文）：知らせのターンを閉じ、今のとおり操作者のターンを開く。
  - モデルの応答：知らせのターンの中なら、そのラウンドに数える。操作者のターンの中なら、今のとおり。
  - セッションの終わり（`finish`）：開いているターンをどちらも閉じる。
  - **期間の外の `notice_turn`（`started`）**：開いているターンを閉じ、知らせのターンは開かない。今の `message` と同じく、`record` の「期間の外」の早い戻りの前で扱う。
    - 時刻の順に並んだ記録では、これは何も変えない（期間の外の記録の時点で開いている操作者のターンは、期間の前のもので、もう数えていない）。効くのは、時刻が逆に並んだ記録だけである。今の `message` が期間の外でもターンを閉じるのと揃えるために置く。
- **出力 `notice_turns`**（`Runtime` の項目。nagent だけ。`turns` の次に置く）：
  - `by_outcome`：`outcome` の語ごとの記録の数。集合に無い語は `other`、欄が無いか空なら `unrecorded`（1.2 の決まり）。
  - `notices`：`started` の記録が運んだ知らせの数の合計（`notices` の欄）。
  - `max_chain`：`started` の記録の `chain` の最大。
  - `rounds_per_turn`（`Dist`）：知らせが始めたターンのラウンド数。`n` が、数えた知らせのターンの数である。
- **`turns` の変化**：`turns.count` は変わらない（知らせのメッセージは今もターンを始めず、ターンを数えるのは開いたターンを閉じるときの 1 回だけ）。`turns.rounds_per_turn` は、知らせのターンのラウンドを含まなくなる。CHANGELOG に「直し」として書く。
- **記録の無いとき**：`notice_turn` を書かないランタイムと版では、何も変わらない。
  - 2 回目の検証を受けて、はっきりさせた（4 章）：ターンを分けるのは nagent の記録の中だけである。gem-agent と lagent の記録に同じ名前の記録があっても、この道具はその意味を知らないので、ターンの状態を変えない（2.11 の「gem-agent と lagent の `turns` が、今と 1 つも変わらないこと」）。

### 2.6 裏の仕事とアラーム（`background`）

- **`by` の意味**：nagent の `by` は「その出来事を起こした者」である（`background.go` の `By*` の注記）。止めた者だけを指すのではない。`alarm_set`・`alarm_fired`・`job_started` には `model` が付き、止めた者が入るのは `alarm_cancelled`・`job_stopped`・`job_timed_out`・`swept` である。自分で終わった仕事（`job_ended`）と失敗した仕事（`job_failed`）には付かない。
  - だから、全部の記録の `by` を 1 つの表に数えると、`model` の数が、仕掛けた件数と始めた件数で決まってしまう。出来事の語ごとに分けて数える。
  - RFP B.2 は初め「誰が止めたかの語ごと」と書いていた。記録の読み違いで、承認を得て直した（3.2 の 3）。
- **読む欄**：`background` の `op` と `by` だけ。
- **出力 `background`**（`Runtime` の項目。nagent だけ）：
  - `records`：期間の中の記録の数。
  - `by_op`：`op` の語ごとに、`records`（その語の記録の数）と `by`（その語の記録の、`by` の語ごとの数）。
    - `by` が無いか空の記録は `none` に数える。nagent は付けない出来事では欄を書かない（`omitempty`）ので、欄が無いことは欠けではない。
    - `op` が無いか空の記録は `unrecorded`、集合に無い語は `other` に数える。出るのは数えた語だけである。
- **数える場所**：`record`（期間の中の記録だけ）。

### 2.7 知らない種類の記録

- `knownKinds` に `prompt_composition`・`background`・`notice_turn` を足す。
- `anomalies.unknown_record_kinds` は、この 3 種類を数えなくなる。CHANGELOG に「直し」として書く。

### 2.8 `not_recorded`

nagent に 2 つ足す。

- `main_call_changes`：`prefix`・`history`・`since_prev_ms` は nagent v0.9.0 から。それより前の呼び出しは `by_change` の `unrecorded` にある。
- `model_call_time`：時間の欄は nagent v0.9.0 から。`agentic_file_search` は子の呼び出しの和で、時間を持たない。

### 2.9 出力の大きさ

- nagent の JSON は、およそ 700 行増える（`CallCell` 19 行 × 20、`Spread` 7 行 × 15、種類ごとの時間、語ごとの数）。今の `--by-version` 付きの JSON は約 1,700 行である。
- 表の出力は、およそ 450 行増える。表は入れ子の項目を、鍵の行と欄ごとの 1 行に開くので、`CallCell` は 16 行、`Spread` は 6 行になる。

### 2.10 悪意のある入力・壊れた入力

- **語**：2.1 の集合と照らす。改行・パス・長い文字列は `other` になる。`parts` の知らない鍵は数だけを `unlisted` に足す。
- **読まない欄**：`id`・`origin_session` などは構造体に置かない。読まないので、出ない。
- **`usage` の新しい欄の型の崩れ**：欄が無いものとして扱う（2.2）。記録は失わない。
- **3 種類の記録の形の崩れ**：読めない行に数える。`notice_turn` が読めなければ、ターンの状態は変えない。
- **負の数**：バイト数とトークン数は、今の集計と同じく受け取ったまま足す。時間（`*_ms`）は、1 未満と、int64 に収まらない数を「測っていない」とする（2.4・2.2）。`chain` と `notices` が負なら 0 として扱う。

### 2.11 テストの設計

すべて合成した記録で書く。

- **項目の有無**（新しい 6 項目のそれぞれ）：gem-agent と lagent の出力に項目が無いこと。nagent では、数える記録が 0 件でも項目が出ること。
- **今の項目が変わらないこと**：
  - 新しい欄の型が崩れた `usage`（`prefix` が数、`call_ms` が文字列など）が、読めない行にならず、`tokens`・`main_calls` に今のとおり入ること。`by_change` では `unrecorded`、時間では `timed` の外になること。
  - 今の表（`after_reset`・`by_idle`・`by_prefix_age`・`after_mcp_load`）の数が、新しい欄の有無で変わらないこと。
  - gem-agent と lagent の `turns` が、今と 1 つも変わらないこと。
- **外れの理由**：
  - 2.2 の表の行を 1 つずつ（13 行）と、出力の行の並び。
  - `other` の条件を 1 つずつ：集合に無い `prefix`、集合に無い `history`、`history` の無い記録、nagent が書かない組み合わせ（`same` と `first`、`first` と `kept`、`system` と `first`）。
  - 前置きも会話も変わった呼び出しが `*_changed` に入ること。
  - `unchanged_by_gap` の段の境目（29,999 ミリ秒と 30,000 ミリ秒など）。`since_prev_ms` の無い呼び出しと 0 以下の呼び出しが `unrecorded` に入ること。
  - 2 つの合計の一致（`by_change` の和と `main_calls.calls`、`unchanged_by_gap` の和と `unchanged`）。
  - 期間の外の呼び出しが入らないこと。
- **前置きの内訳**：
  - `first` に入るのが、メインの呼び出しの前の最初の記録だけであること。入らないもの：2 つ目の記録（メインの呼び出しの前でも）、メインの呼び出しの後に初めて現れた記録、期間の外の記録、1 つ目が期間の外のときの期間の中の 2 つ目、期間の外のメインの呼び出しの後に期間の中で初めて現れた記録。
  - `by_prefix`。`by_cause` で、2 語の記録が両方に数えられること、同じ語の重なりが 1 回になること、集合に無い語が 2 つあっても `other` が 1 回であること、`causes` が無いか空で `unrecorded` になること。`prefix_same` の数。
  - 知らない鍵が `unlisted` に足されること。鍵の無い語が 0 になること。分位が今の `spread` の決まりで出ること。
  - `causes` が配列でない記録と、`parts` が map でない記録が、読めない行になり、どこにも入らないこと。
- **呼び出しの時間**：
  - 種類ごとに分かれること。`calls` が `tokens` と一致すること。時間の無い記録が `timed` に入らないこと。0 以下の値が入らないこと。
  - `call_sec_total` と `attempt_sec_total` の値（再試行のある記録で差が出ること）。
  - `first_chunk_ms` の無い記録（逐次でない呼び出し）が `first_chunk_sec` に入らないこと。
  - 見出しの無い取り込みのファイルの時間が `intake` に入ること。
- **知らせが始めたターン**：
  - 操作者のターン → 知らせのターン → 操作者のターンの並びで、ラウンドがそれぞれに入ること（今のコードでは 1 つ目の操作者のターンに足されることを、直す前の試験で確かめる）。`turns.count` が変わらないこと。
  - 利用者の文と一緒の知らせ（`notice_turn` 無し、知らせのメッセージの次に操作者のメッセージ）が、操作者のターンとして数えられること。
  - `held_at_bound` がターンを開かないこと。知らせのターンが 2 つ続くとき、別々に数えられること。
  - 期間の前に始まった知らせのターンのラウンドが、どこにも入らないこと。
  - 時刻が逆に並んだ記録：期間の中の操作者のターンの途中に、期間の外の時刻の `notice_turn`（`started`）があるとき、その後のラウンドが操作者のターンに足されないこと。
  - `by_outcome`（集合に無い語は `other`、欄が無ければ `unrecorded`）、`notices` の合計、`max_chain`。`chain`・`notices` が負のとき 0 として扱うこと。
  - 読めない `notice_turn` が読めない行に数えられ、ターンの状態を変えないこと。
- **裏の仕事**：`op` ごとの数と、その中の `by` ごとの数。`by` の無い記録が `none` に入ること。知らない語が `other`、`op` の無い記録が `unrecorded` に入ること。期間の外の記録を数えないこと。
- **知らない種類**：3 種類が `unknown_record_kinds` に入らないこと。知らない種類は今のとおり入ること。
- **`not_recorded`**：nagent に 2 項目があり、ほかのランタイムに無いこと。
- **漏れの試験**（今の試験に足す）：新しく読む記録の、すべての文字列の欄に目印を仕込む（`prefix`・`history`・`history_cause`・`causes` の中身・`parts` の鍵・`op`・`by`・`lane`・`id`・`origin_session`・`outcome`）。目印は経路の形にする。出力のどこにも出ないこと。
- **表**：新しい項目が、表の出力でも JSON と同じ値を持つこと（今の `cmd` の試験の形）。
- **変異の確かめ**：主な条件（2.2 の順、2 つの印、`inNotice` の開け閉め、期間の外の `notice_turn` でターンを閉じること、0 以下の時間の扱い、寛容な読み方）を 1 つずつ壊して、どれかの試験が落ちることを確かめる。

## 3. 開発の計画

### 3.1 段

- **段 0（この文書）**：設計を書き、独立した検証を 1 回経て、承認を得る。完了の条件：承認。
- **段 1a：知らない種類の直し**（2.7）：3 種類を既知にする。`fix:` の 1 コミット。完了の条件：2.11「知らない種類」の試験が通り、直す前のコードでは落ちること。
- **段 1b：ターンのラウンド数の直し**（2.5 の「直し」）：`notice_turn` の `outcome` だけを読み、ターンを分ける。出力の項目は足さない。`fix:` の 1 コミット（RFP B.4）。完了の条件：2.11「知らせが始めたターン」のうち `turns` についての試験が通り、直す前のコードでは落ちること。
- **段 2：新しい項目**：`notice_turns`（2.5 の出力）・2.2・2.3・2.4・2.6・2.8。項目ごとに `feat:` の 1 コミット。完了の条件：2.11 の試験がすべて通る。`make test`・`make vet` が通る。変異の確かめで残る変異が無い。
- **段 3：実記録で照らし合わせる**：
  - 開発者の手元の記録で、同じ数え方で独立に書いたスクリプトと、新しい項目の数が一致する。スクリプトと手元の数はリポジトリに入れない。
  - 手元の記録には `background` と `notice_turn` が無い。nagent を変えずに、別の状態の置き場（`NAGENT_STATE_DIR`）で、アラームを 1 つ鳴らした実記録を作る。知らせのターンは TUI でしか始まらないので、擬似端末で TUI を動かして作る。作れなければ、開発者に 1 回の操作を頼む。作った置き場は、確かめた後に開発者の了承を得て消す。
  - 完了の条件：数の一致と、`unknown_record_kinds` が 0 であること。
- **段 4：説明書とリリース**：README（日英）・CHANGELOG・AGENTS.md を更新し、RFP 追補 B の項目を §2「出す項目」に移す。リリースの前に独立した検証を 1 回。版は v0.6.0（機能の追加）。

### 3.2 承認のときに判断を仰いだ点

3 点とも、書いたとおりに承認された（2026-12-08）。

1. **`--by-version` の行に何も足さない**（1.3）。
2. **前置きも会話も変わった呼び出しを、前置きの行に入れる**（2.2 の順）。
3. **RFP B.2 の「誰が止めたかの語ごと」を直す**（2.6）。nagent の `by` は「起こした者」なので、要件の文を「出来事の語ごとに、起こした者の語ごとの件数」に改める。RFP は承認済みなので、承認を得てから直した。

## 4. 独立した検証の記録

### 1 回目（2026-12-08）

サブエージェント 1 本に、RFP 追補 B と、agent-report の今のコード、nagent の書く側のコードに照らして、この設計の欠けと食い違いを探させた。所見は 12 件で、高は無い。前提をコードで確かめたうえで、どれも受け入れた。

| # | 所見 | 重さ | 扱い |
|---|---|---|---|
| 1 | `by` は「止めた者」ではなく「起こした者」で、仕掛け・発火・開始にも `model` が付く。全部の記録の `by` を平らに数えると、RFP の言う数にならない | 中 | 出来事の語ごとに分けて数える形にした（2.6）。RFP の文の直しは判断を仰ぐ（3.2 の 3） |
| 2 | 表の出力の増え方の見積もりが誤り（`CallCell` は 1 行ではなく 16 行） | 中 | 数え直した（2.9） |
| 3 | `fix:` のコミットに、出力の項目の追加と別の直しが混ざっている（RFP B.4 に反する） | 中 | 段 1a・1b に分け、出力の項目は段 2 へ移した（3.1） |
| 4 | `usage` に新しい欄を型付きで足すと、型の崩れた欄で、今は数えられている記録が落ちる。「ほかの項目は変わらない」が成り立たない | 低〜中 | 新しい欄を寛容に読むことにした（2.2・1.2）。試験を足した（2.11） |
| 5 | 2 章の決まりのうち、試験の無いものがある | 低〜中 | 挙げられたものをすべて 2.11 に足した |
| 6 | 数と分布だけの項目は、今の仕掛けのままでは 0 件のときに落ちる | 低 | ポインタで持つと書いた（1.2）。試験を足した |
| 7 | 「最初の前置き」は `sawMain` だけでは決まらない（最初の呼び出しが使用量の記録を書かないと、2 件目も入る） | 低 | 印をもう 1 つ持つと書き、限界を書いた（2.3） |
| 8 | 期間の外の `notice_turn` で状態を進める理由が、時刻の順の記録では起きない。試験も変異を捕まえない | 低 | 理由を書き直し、時刻が逆に並んだ記録の試験にした（2.5・2.11） |
| 9 | nagent が書かない組み合わせの扱いが、行によって揃っていない | 参考 | nagent が書く組み合わせだけに名前の付いた行を当てる形にした（2.2） |
| 10 | `other_outcome` が、`other` と `unrecorded` を分ける決まりと食い違う | 参考 | 語ごとの map `by_outcome` にした（2.5） |
| 11 | `attempt_sec_total` に足す条件と、`by_cause` の `other` の数え方が書かれていない | 参考 | 書いた（2.4・2.3） |
| 12 | 文言（`turns` が変わるのは v0.10.0 から、段 1 の完了の条件） | 参考 | 直した（1.2・3.1） |

検証者が確かめて、設計のとおりだったこと：2.1 の語の集合が nagent のコードと過不足なく一致すること。3 種類の記録と欄が入った版。`by_change` の行が重ならず取りこぼさないこと、和が `main_calls.calls` に一致すること。`notice_turn`（`started`）・知らせのメッセージ・ラウンドの順が入れ替わらないこと。利用者の文と一緒の知らせで `notice_turn` が書かれないこと。遅れた知らせと混ざって数え違う道が無いこと。`turns.count` が変わらないこと。`addTokens` に足せば `calls` が `tokens` と一致すること。gem-agent と lagent が 3 種類の記録も新しい欄も書かないこと。

### 2 回目（リリース前、2026-12-09）

サブエージェント 1 本に、実装した差分（v0.5.0 からの全コミット）を、この設計と、nagent の書く側のコードと、このリポジトリの決まりに照らして、間違いを探させた。写しの上で変異を入れ、v0.5.0 との出力の差を合成した記録で比べさせた。所見は 8 件で、高は無い。

| # | 所見 | 重さ | 扱い |
|---|---|---|---|
| 1 | 時間の欄に桁外れの数がある記録が数百件あると、合計が浮動小数の範囲を出て、報告そのものが出なくなる（v0.5.0 では出ていた） | 中 | 直した。時間として読むのは、1 以上で int64 に収まる数だけにした（2.4・2.10）。再現する試験を先に書いた |
| 2 | `notice_turn` でターンを分けるのがランタイムを問わない。gem-agent の記録に同じ名前の記録があると、その後のラウンドがどこにも入らない。どちらの動きを固める試験も無い | 低 | 直した。分けるのは nagent の記録の中だけにした（2.5）。ほかのランタイムのターンが変わらないことを試験で固めた |
| 3 | `unchanged_by_gap` の行の中身（当たり・キャッシュ・待ち）を見る試験が無い | 低 | 試験を足した |
| 4 | `prompt_composition` の `records`・`by_prefix`・`by_cause` が期間の中だけを数えることを見る試験が無い | 低 | 試験を足した |
| 5 | README とコードの注記が、`alarm_fired` に付く `model` を説明していない | 低 | README（日英）と注記を直した |
| 6 | `notices` の合計が、桁外れの値 2 件で整数の範囲を出て負になる | 参考 | そのままにした。今のトークンの合計と同じ種類の弱さで、ここだけ塞いでも揃わない。開発者の判断に回す |
| 7 | 時間の下の限りが、設計は「1 以上」、実装は「0 より大きい」 | 参考 | 1 と合わせて「1 以上」に揃えた |
| 8 | `causes` の中の空の語が `unrecorded` に数えられる。`data` が `null` の記録が読める記録として数えられる | 参考 | そのままにした。前者は 1.2 の決まり（空なら `unrecorded`）のとおりで、後者は今ある種類の記録と同じ扱いである |

直した後に、検証者が挙げた「落ちない変異」6 個のうち 5 個が落ちることを確かめた。残る 1 個は、時刻の順に並んだ記録では結果が変わらないものである。

検証者が確かめて、設計のとおりだったこと：新しい map の鍵がすべて決まった語を通り、記録の文字列が出力に出ないこと（生の鍵に変える変異 5 個が、漏れの試験で落ちた）。2.1 の語の集合が nagent v0.12.0 のコードと過不足なく一致すること。記録の順（`notice_turn` → 知らせのメッセージ → ラウンド。`prompt_composition` は呼び出しの前）。合成した記録 60 種 × 3 ランタイム × 2 通りの指定で v0.5.0 と比べ、今ある項目の差が `turns.rounds_per_turn`・`unknown_record_kinds`・`unreadable_lines` だけで、新しい 3 種類の記録を含むときに限られること。`turns.count` が変わらないこと。合計の一致（`by_change` と `main_calls.calls`、`unchanged_by_gap` と `unchanged`、`model_call_time` の `calls` と `tokens`、知らせのターンの数と `started` の記録、`by_op` と `records`）。標準ライブラリだけで、ネットワークも書き込みも無いこと。README の日英が同じ内容で、実装と合っていること。
