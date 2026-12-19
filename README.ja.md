# lfq

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/lfq.svg)](https://pkg.go.dev/code.hybscloud.com/lfq)
[![Benchmarks](https://github.com/hayabusa-cloud/lfq/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/lfq/actions/workflows/benchmarks.yml)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/lfq/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/lfq)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Go 向けのロックフリーおよびウェイトフリー FIFO キュー実装。

[English](README.md) | [简体中文](README.zh-CN.md) | [Español](README.es.md) | **日本語** | [Français](README.fr.md)

## 概要

容量に上限のあるキューを介すと、プロデューサとコンシューマはそれぞれのペースで処理を進められます。`lfq` では、キューに空きがなくなると `Enqueue` が `ErrWouldBlock` を返します。プロデューサは値を手元に残し、ほかの処理を進めてから再試行できます。

プロデューサとコンシューマが 1 つずつのキュー（SPSC）で、容量を 2 とします。`1` と `2` を入れると満杯になり、最初に `3` を入れようとすると `ErrWouldBlock` が返ります。コンシューマが `1` を取り出した後、プロデューサはもう一度 `3` を入れます。

```go
q := lfq.NewSPSC[int](2)
q.Enqueue(new(1))
q.Enqueue(new(2))

pending := 3
if err := q.Enqueue(&pending); lfq.IsWouldBlock(err) {
	fmt.Println("pending", pending)  // pending 3
	fmt.Println(q.Dequeue())         // 1 <nil>
	fmt.Println(q.Enqueue(&pending)) // <nil>
}

fmt.Println(q.Dequeue()) // 2 <nil>
fmt.Println(q.Dequeue()) // 3 <nil>
v, err := q.Dequeue()
fmt.Println(v, lfq.IsWouldBlock(err)) // 0 true
```

コンシューマは `2`、`3` の順に受け取ります。最後の `Dequeue` は `0` と `ErrWouldBlock` を返します。キューに格納した値が `0` の場合もあるため、先にエラーを確認します。

### 進行保証

- **ウェイトフリー**な呼び出しは、他のすべての呼び出し元が停止しても、自身の有限回のステップで完了します。
- **ロックフリー**なキューでは、呼び出し元がキュー操作の実行を続ける限り、いずれかの呼び出しが完了します。個々の呼び出しは完了しないことがあります。

`ErrWouldBlock` が返った場合も呼び出しは完了しており、要素の受け渡しは行われません。

## インストール

Go 1.27 以降を使用し、モジュールのディレクトリで次のコマンドを実行します。

```bash
go get code.hybscloud.com/lfq
```

本番向けのビルドとベンチマークには [Atomix Go](#コンパイラ要件) を使います。CI では標準の Go コンパイラでも動作を確認します。

## キューの種類

`lfq` のキュー名の先頭 2 文字はプロデューサの数（`SP` は 1 つ、`MP` は複数）、次の 2 文字はコンシューマの数（`SC` は 1 つ、`MC` は複数）を表します。

### キューの選択

`Enqueue` と `Dequeue` を呼び出す goroutine の数をそれぞれ確認します。次の型付きキューでは、プロデューサが送信を続けている間もコンシューマが値を取り出せます。各行のコンストラクタとビルダーは同じ実装を選びます。コンストラクタはキューの具象型へのポインタを返し、ビルダーは `lfq.Queue[T]` インターフェースを通じてキューを返します。

| プロデューサ | コンシューマ | コンストラクタ | ビルダー |
|---|---|---|---|
| 1 | 1 | `lfq.NewSPSC[T](n)` | `lfq.Build[T](lfq.New(n).SingleProducer().SingleConsumer())` |
| 複数 | 1 | `lfq.NewMPSC[T](n)` | `lfq.Build[T](lfq.New(n).SingleConsumer())` |
| 1 | 複数 | `lfq.NewSPMCSeq[T](n)` | `lfq.Build[T](lfq.New(n).SingleProducer().Compact())` |
| 複数 | 複数 | `lfq.NewMPMCSeq[T](n)` | `lfq.Build[T](lfq.New(n).Compact())` |

`MPSC` の容量は、一時停止中の呼び出しも含めた `Enqueue` の最大同時呼び出し数以上にします。格納できる要素数にも厳密な上限が必要な場合は、`lfq.NewMPSCSeq[T](n)` を使うか、単一コンシューマの設定に `Compact()` を追加します。

コンシューマが複数の場合、`Compact()` を指定すると並行してポーリングできる `SPMCSeq` または `MPMCSeq` が選ばれます。デフォルトの `SPMC` と `MPMC` では[バッチごとに新しいキューが必要です](#バッチごとに新しいキューを使う)。[並行処理の例](example_concurrent_test.go)では、`SPMCSeq` でワーカーにジョブを割り振り、`SPSC` でパイプラインの各段をつないでいます。

### キューの実装一覧

まず `b := lfq.New(n)` で新しい[ビルダー](options.go)を作成します。選んだ列の名前が `SP` で始まる場合は `b.SingleProducer()` を、`SC` で終わる場合は `b.SingleConsumer()` を呼び出します。その後、目的の行にある式を使います。これらの設定メソッドは `Compact()` も含めて `b` 自体を書き換えます。

| 格納形式 | SPSC | MPSC | SPMC | MPMC | ビルダー |
|---|---|---|---|---|---|
| 型付き | `SPSC[T]` | `MPSC[T]` | `SPMC[T]`† | `MPMC[T]`† | `lfq.Build[T](b)` |
| 型付き（Seq） | — | `MPSCSeq[T]` | `SPMCSeq[T]` | `MPMCSeq[T]` | `lfq.Build[T](b.Compact())` |
| 間接 | `SPSCIndirect` | `MPSCIndirect` | `SPMCIndirect`† | `MPMCIndirect` | `b.BuildIndirect()` |
| 間接（Compact） | — | `MPSCCompactIndirect` | `SPMCCompactIndirect` | `MPMCCompactIndirect` | `b.Compact().BuildIndirect()` |
| 間接（Seq） | — | `MPSCIndirectSeq` | `SPMCIndirectSeq` | `MPMCIndirectSeq` | コンストラクタのみ |
| ポインタ | `SPSCPtr` | `MPSCPtr` | `SPMCPtr`† | `MPMCPtr` | `b.BuildPtr()` |
| ポインタ（Seq） | — | `MPSCPtrSeq` | `SPMCPtrSeq` | `MPMCPtrSeq` | `b.Compact().BuildPtr()` |

† 印の付いたキューを共有する場合は、[バッチごとに新しいキューを使い](#バッチごとに新しいキューを使う)、最大 `Cap()` 個の要素を入れます。すべてのプロデューサが終了してから `Drain` を呼び、1 つのコンシューマが全要素を取り出します。

`Compact()` を指定しても SPSC の実装は変わりません。ほかの構成で `b.Compact().BuildIndirect()` を呼ぶと、[ハンドルに制約](#ハンドルとポインタ)のあるコンパクトなキューが選ばれます。値が重複する場合や全ビットを使う `uintptr` ハンドルをシーケンス番号付きのキューで渡す場合は、`NewMPSCIndirectSeq`、`NewSPMCIndirectSeq`、`NewMPMCIndirectSeq` のいずれかを直接呼び出します。

## 操作

キューが値を受け入れると `Enqueue` は `nil` を返します。取り出しに成功すると、`Dequeue` は次の要素と `nil` を返します。コンシューマが受け取る値は[キューのインターフェース](types.go)によって決まります。

| インターフェース | プロデューサの呼び出し | コンシューマが受け取る値 |
|---|---|---|
| `Queue[T]` | `q.Enqueue(&v)` | 代入による `v` のコピー |
| `QueueIndirect` | `q.Enqueue(idx)` | プールのインデックスなどを表す `uintptr` ハンドル |
| `QueuePtr` | `q.Enqueue(ptr)` | 同じ `unsafe.Pointer` |

どちらの操作も `iox.ErrWouldBlock` と同じシグナルである `lfq.ErrWouldBlock` を返すことがあります。`Enqueue` がこの値を返した場合、要素はプロデューサの手元に残ります。`Dequeue` が返した場合は、受け取ったゼロ値を使わずに後で再試行します。

### 次のスロットがまだ使用中の場合

スロットが 2 つの [`MPMCSeq[int]`](mpmc_seq.go) キューを考えます。呼び出し元はまず位置を確保し、それから値を公開するか、スロットを解放します。最初のスロットがまだ使用中でも、別の呼び出し元が 2 番目のスロットでの処理を終えることがあります。

| 初期状態 | 並行する操作 | 次の呼び出しの結果 |
|---|---|---|
| 空 | プロデューサが `10` 用にスロット 0 を確保して一時停止します。別のプロデューサがスロット 1 で `11` を公開します。 | `Dequeue` は `ErrWouldBlock` を返します。最初のプロデューサが値を公開すると、コンシューマは `10`、`11` の順に取り出せます。 |
| `10`、`11` | コンシューマがスロット 0 を確保して一時停止します。別のコンシューマが `11` を取り出してスロット 1 を解放します。 | `Enqueue` は `ErrWouldBlock` を返します。最初のコンシューマがスロット 0 を解放したら、プロデューサは再試行できます。 |

デフォルトの MPSC キューや `MPSCSeq[T]` でも、プロデューサが値を公開する途中で `Dequeue` が `ErrWouldBlock` を返すことがあります。`SPMCSeq[T]` ではコンシューマがスロットを解放する途中で `Enqueue` が同じ結果を返すことがあります。1 回のポーリングだけでは、すべての送信が終わったかどうかは判断できません。

### 試行回数を制限する

イベントループでは先に別の処理を進めてから再試行できます。コンシューマが独立して動作できる場合、同期的に処理するプロデューサは `iox.Backoff` で再試行の間隔を調整できます。

次に示す `func offer(q lfq.Producer[int], item int, attempts int) bool` の本体では、初回も試行回数に含めます。上限がゼロならすぐに `false` を返します。

```go
var backoff iox.Backoff
for attempt := range attempts {
	if attempt > 0 {
		backoff.Wait()
	}
	if q.Enqueue(&item) == nil {
		return true
	}
}
return false
```

`offer` が `false` を返した場合、要素は呼び出し元の手元に残ります。同じバックオフを複数の要素に使うときは、送信が成功するたびに `Reset` を呼びます。

### 届いたイベントを順次集計する

3 つの送信元がそれぞれ測定値 `1`、`2`、`3` を 1 つのコンシューマに送ります。各送信元は `Enqueue` が戻ってから次の呼び出しに進みます。`NewMPSC` は指定した容量の 3 を 4 に切り上げるので、3 つのプロデューサが同時に送信できます。

```go
type Event struct {
	Source int
	Value  int
}

const sources = 3
const readings = 3

q := lfq.NewMPSC[Event](sources)
var wg sync.WaitGroup
for source := range sources {
	wg.Go(func() {
		var backoff iox.Backoff
		for i := 1; i <= readings; i++ {
			ev := Event{Source: source, Value: i}
			for lfq.IsWouldBlock(q.Enqueue(&ev)) {
				backoff.Wait()
			}
			backoff.Reset()
		}
	})
}

var backoff iox.Backoff
var totals [sources]int
var count int
for count < sources*readings {
	ev, err := q.Dequeue()
	if lfq.IsWouldBlock(err) {
		backoff.Wait()
		continue
	}
	backoff.Reset()
	totals[ev.Source] += ev.Value
	count++
}
wg.Wait()
fmt.Println(totals) // [6 6 6]
```

`totals` を更新するのはコンシューマだけです。取り出しに成功した回数が 9 回になるまで繰り返し、一時的に値が取れないときは件数も合計も変わりません。最初の取り出しより前に `wg.Wait()` を呼ぶと、プロデューサが空きを待ち続けるおそれがあります。

総件数がわからない場合は、`MPSC` のコンシューマを動かしたまま、別の goroutine ですべてのプロデューサの終了を待ち、コンシューマに通知します。通知を受け取ったら、`ErrWouldBlock` が返るまで `Dequeue` を呼びます。通知前のポーリングの後に最後の要素が届いた可能性があるためです。

### バッチごとに新しいキューを使う

`SPMC[T]`、`MPMC[T]`、`SPMCIndirect`、`SPMCPtr` を共有するときは、新しいキューに最大 `Cap()` 個の要素を入れます。全プロデューサの最後の `Enqueue` が戻るまで待ち、**最初の取り出しの前に** `Drain` を呼びます。その後、1 つのコンシューマが `ErrWouldBlock` を受け取るまで取り出しを続けます。

`lfq.Build[T]` が返す `lfq.Queue[T]` インターフェースには `Drain` メソッドがありません。ここでは `lfq.NewMPMC[string](4)` が `*lfq.MPMC[string]` を返すので、コンシューマは `q.Drain()` を直接呼び出せます。

```go
q := lfq.NewMPMC[string](4)
var wg sync.WaitGroup
for id := range 3 {
	wg.Go(func() {
		msg := fmt.Sprintf("msg from producer %d", id)
		if err := q.Enqueue(&msg); err != nil {
			fmt.Println(err)
		}
	})
}

wg.Wait()
q.Drain()
for {
	msg, err := q.Dequeue()
	if lfq.IsWouldBlock(err) {
		break
	}
	fmt.Println(msg)
}
```

3 件のメッセージがすべてキューに収まるため、最初の取り出しの前に `wg.Wait()` が完了します。順序はプロデューサの実行順によって変わります。`Drain` で取り出し時のしきい値判定を無効にし、`Dequeue` でメッセージを 1 件ずつ取り出します。

[`Drainer` の仕様](types.go)では、デフォルトの MPSC キューでの `Drain` は送信終了を知らせるだけです。`MPMCIndirect` と `MPMCPtr` では何も行いません。

## バッファの所有権

要素を取り出すとキューのスロットは空きます。その要素が参照するデータは、コンシューマがまだ使っている場合があります。

### キューがコピーするもの

`Enqueue(&msg)` が成功すると、キューには `msg` の値が代入によってコピーされます。プロデューサはすぐに変数に別の値を代入できます。スライスの場合、コピーは独自の長さと容量を持ちますが、元のスライスと同じ配列を参照します。

```go
q := lfq.NewSPSC[[]byte](2)
buf := []byte("go")
msg := buf
fmt.Println(q.Enqueue(&msg)) // <nil>

msg = msg[:1]
received, err := q.Dequeue()
fmt.Println(string(msg), string(received), err) // g go <nil>

received[0] = 'G'
fmt.Println(string(buf)) // Go
```

`msg` を短くしても `received` の長さは 2 のままです。`received` 経由で書き込むと、`buf` の内容が `go` から `Go` に変わります。**バッファを上書きする前に、コンシューマが使い終えるのを待ちます。** [もう 1 つのキュー](#バッファをプールに返す)を使えば、再利用できるようになったことを通知できます。

### ハンドルとポインタ

1 つのプロデューサが送信中に複数のコンシューマがポーリングする場合、ハンドルには `NewSPMCIndirectSeq`、ポインタには `NewSPMCPtrSeq` を使います。

- **ハンドル**　SPSC を除き、`Compact().BuildIndirect()` はゼロを含む 63 ビットのハンドルを受け取ります。コンシューマが複数の場合、一時停止中のものも含め、いずれかのコンシューマが観測できる間はハンドルの重複を避けます。
- **ポインタ**　ポインタの送信に成功したら、オブジェクトの使用権をコンシューマに渡します。ポインタをパックするキューはアドレスのビット列を格納します。受け渡しが終わるまで、各 Go オブジェクトへの型付き参照を保持し、アドレスが変わらないようにします。[ポインタの例](example_test.go)では `runtime.Pinner` で配列を固定します。

### バッファをプールに返す

[バッファプールの例](example_test.go)では 2 つのキューでインデックスを受け渡します。プロデューサは `free` からインデックスを取り出し、バッファに書き込んでからインデックスを `ready` に送ります。コンシューマは最後の読み取りを終えたらインデックスを `free` に返します。ここでは両者を交互に動かして、インデックス `0` が再び使えるようになる時点を確認します。

```go
var pool [2][5]byte
free := lfq.NewSPSCIndirect(len(pool))
ready := lfq.NewSPSCIndirect(len(pool))
for i := range pool {
	free.Enqueue(uintptr(i))
}

for _, word := range []string{"hello", "world"} {
	idx, _ := free.Dequeue()
	copy(pool[idx][:], word)
	ready.Enqueue(idx)
}

idx, _ := ready.Dequeue()
_, err := free.Dequeue()
fmt.Println(lfq.IsWouldBlock(err)) // true
fmt.Println(string(pool[idx][:]))  // hello
free.Enqueue(idx)

reused, _ := free.Dequeue()
fmt.Println(reused) // 0
copy(pool[reused][:], "again")
ready.Enqueue(reused)

for range 2 {
	idx, _ := ready.Dequeue()
	fmt.Println(string(pool[idx][:]))
	free.Enqueue(idx)
}
```

`ready` から `hello` のインデックスを取り出しても、`free` はまだ空です。コンシューマがインデックス `0` を返すと、プロデューサは `hello` を `again` で上書きできます。最後の 2 回の読み取りで `world`、`again` の順に出力されます。

どちらのキューにもプールの全インデックスが収まります。借りたインデックスを毎回 1 度だけ返せば、返却用の空きは必ずあります。プロデューサとコンシューマが並行して動く場合、取り出したインデックスを使う前に `ErrWouldBlock` が返っていないか確認してください。ゼロも有効なインデックスです。

## 容量とアルゴリズム

コンストラクタに 2 未満の容量を指定するとパニックが発生します。2 以上の場合は 2 のべき乗に切り上げられ、1,000 を指定すると `Cap() == 1024` になります。`Len` メソッドはありません。受け渡しの成否は各操作の戻り値で判断します。

- **SPSC** は容量 `n` に対して `n` スロットの Lamport リングバッファ（1977 年）を使います。プロデューサは値を書き込んでから末尾のカーソルを進めます。コンシューマは型付きスロットの値を読み取ってクリアしてから先頭のカーソルを進めます。いずれも相手のカーソルのキャッシュを更新するのは 1 回の呼び出しにつき最大 1 回で、両方の操作がウェイトフリーです。型付き SPSC キューは 64 ビットカーソルが一周する前に使用を終えてください。
- **デフォルトの MPSC** はフェッチアンドアド（FAA）で位置を予約します。`MPSC[T]`、`MPSCIndirect`、`MPSCPtr` で同時に実行できる `Enqueue` は、一時停止中の呼び出しを含めて最大 `Cap()` 件です。`P` 個のプロデューサの呼び出しが重なると、一時的に容量を最大 `P-1` 個超えて受け入れることがあります。
- **FAA リング**は SPSC 以外のデフォルトのキューで使われ、物理スロット数は `2n` です。型付きの `MPMC` と `SPMC` は Nikolaev の Scalable Circular Queue（SCQ、2019 年）に由来するサイクルタグを使います。
- **コンパクトモード**では、SPSC 以外は比較交換（CAS）と `n` 個のスロットを使います。各スロットの大きさは値とメタデータによって決まります。`Compact()` を指定しても SPSC は変わりません。

`MPMCIndirect` と `MPMCPtr` は 128 ビット CAS で値とスロットの世代を同時に公開します。あるプロデューサがチケット取得後に一時停止しても、別のプロデューサがその位置に値を公開できます。複数のプロデューサが同時に送信すると公称容量を超えることがあります。

[キューのモデル](spec/README.md)には、検査対象の実行順序と範囲を記載しています。

### リングバッファのメモリ使用量

容量に 1,000 を指定すると、次の 3 種類のキューは同じ `Cap()` を返しますが、内部で使う配列のサイズは異なります。キュー本体とアロケータのオーバーヘッドは含みません。

| キュー | 物理スロット数 | 1 スロットのバイト数 | 配列のサイズ |
|---|---|---|---|
| [`SPSC[int64]`](spsc.go) | 1,024 | 8 | 8 KiB |
| [`MPSC[int64]`](mpsc.go) | 2,048 | 72 | 144 KiB |
| [`MPSCSeq[int64]`](mpsc_seq.go) | 1,024 | 72 | 72 KiB |

`SPSC[int64]` は値を直接格納します。2 種類の MPSC キューでは、各スロットに値のほかに 8 バイトのタグと 56 バイトのパディングが含まれます。ほかの要素型では `T` のサイズとアラインメントも考慮します。

## ビルドとテスト

### コンパイラ要件

[Atomix Go コンパイラ](https://github.com/hayabusa-cloud/go)は `atomix` の操作をインライン化します。Linux amd64、Linux arm64、macOS arm64 では、`lfq` リポジトリのルートで次のコマンドを実行すると、コンパイラのインストール、パッケージのビルド、テストができます。

```bash
make install-compiler
make build
make test
```

ソースからコンパイラをビルドする場合は `make install-compiler-source` を使います。どちらのターゲットも、デフォルトでは Go 1.27.x 向けの最新の Atomix コンパイラを使用します。特定のリリースを選ぶには、環境変数 `COMPILER_TAG` を設定してください。リリースの検索には `jq` を使用します。GitHub への認証には `GH_TOKEN` を指定できます。ソースからビルドする場合は、公式の Go 1.27.x の最新版を `PATH` に設定してください。

手動でインストールするには、[コンパイラのリリース一覧](https://github.com/hayabusa-cloud/go/releases)から対象プラットフォームのアーカイブをダウンロードします。同じリリースの `SHA256SUMS` で検証し、展開した `go` ディレクトリを `$HOME/sdk/${COMPILER_TAG:-go1.27-atomix}` に配置します。

アプリケーションをビルドするときは、そのモジュールのディレクトリでコンパイラを実行します。

```bash
# lfq を使うアプリケーションをビルド
compiler="$HOME/sdk/${COMPILER_TAG:-go1.27-atomix}"
GOTOOLCHAIN=local GOROOT="$compiler" "$compiler/bin/go" build ./...
```

### データ競合の検出

例を確認するには `go test -run '^Example' -v .`、テストをすべて実行するには `go test ./...` を使います。`go test -race ./...` は逐次実行の例を含み、[並行処理の例](example_concurrent_test.go)を除外し、一部の並行テストをスキップします。競合検出器は Atomix のアセンブリによる同期のすべてを観測できるわけではありません。

## ベンチマーク

CI では Linux の amd64 と arm64 の実機で、Atomix コンパイラと `GOMAXPROCS=2` を使って `make bench-ci` を実行します。Actions のサマリーには、セッションの受け渡しと再試行、4 種類のデフォルトの間接キューでの送信と取り出しの組、複数のコンシューマが並行して取り出す `SPMCIndirectSeq` について、各 10 回の測定の中央値を表示します。測定の生データはアーティファクトから取得できます。

`Handoff` は、`sess` が使う容量 4 の SPSC データキューと同じ容量の Go のバッファ付きチャネルで、それぞれ 2 つの goroutine 間で値を 1 個受け渡します。どちらも満杯または空のときは `iox.Backoff` で待機します。`ns/op` は待機時間を含み、`waits/op` は値 1 個を渡す間に送受信側が待機した回数の合計です。

`FullRetry` は、満杯のキューへの挿入が失敗し、値を 1 個取り出してから挿入に成功するまでを単一の goroutine で測定します。セッションに関する測定には `make bench-session`、すべてのベンチマークには `make bench` を使います。

amd64 と arm64 では、次のベンチマークで `SPSC[uintptr]`（Go）と `SPSCIndirect`（アセンブリ）を単一の goroutine で比較できます。`EnqueueDequeue` は enqueue と直後の dequeue の合計時間を測ります。`EnqueueWithBatchDrain` は、1,024 回の enqueue ごとにキューを空にする時間を含めて、enqueue 1 回あたりの時間を示します。型付きキューは dequeue 時にスロットをゼロに戻し、間接キューはそのスロットを再利用するまで値を保持します。

```bash
make bench-ci BENCH_PATTERN='^BenchmarkSPSC(TypedGo|IndirectAsm)'
```

## 依存関係

- [code.hybscloud.com/iox](https://code.hybscloud.com/iox) — セマンティックエラー (`ErrWouldBlock`)
- [code.hybscloud.com/atomix](https://code.hybscloud.com/atomix) — 明示的メモリオーダリングのアトミックプリミティブ
- [code.hybscloud.com/spin](https://code.hybscloud.com/spin) — スピンプリミティブ

## プラットフォームサポート

| プラットフォーム | ステータス |
|------------------|-----------|
| linux/amd64, linux/arm64 (LSE2) | Linux 6.18 以降での本番運用 |
| linux/riscv64, linux/loong64 | CI でクロスコンパイル |
| darwin/amd64, darwin/arm64 | 開発用。CI では darwin/arm64 でテストを実行。 |
| freebsd/amd64, freebsd/arm64 | 開発用 |

## 参考文献

- Nikolaev, R. (2019). A Scalable, Portable, and Memory-Efficient Lock-Free FIFO Queue. *DISC 2019 (LIPIcs)*. https://doi.org/10.4230/LIPIcs.DISC.2019.28. Preprint: https://arxiv.org/abs/1908.04511.
- Lamport, L. (1977). Proving the Correctness of Multiprocess Programs. *IEEE Transactions on Software Engineering*, 3(2), 125–143.
- Vyukov, D. (2010). Bounded MPMC Queue. *1024cores.net*. https://1024cores.net/home/lock-free-algorithms/queues/bounded-mpmc-queue.
- Herlihy, M. (1991). Wait-Free Synchronization. *ACM Transactions on Programming Languages and Systems*, 13(1), 124–149.
- Herlihy, M., & Wing, J. M. (1990). Linearizability: A Correctness Condition for Concurrent Objects. *ACM Transactions on Programming Languages and Systems*, 12(3), 463–492.
- Michael, M. M., & Scott, M. L. (1996). Simple, Fast, and Practical Non-Blocking and Blocking Concurrent Queue Algorithms. In *Proceedings of the 15th ACM Symposium on Principles of Distributed Computing (PODC '96)*, pp. 267–275.
- Adve, S. V., & Gharachorloo, K. (1996). Shared Memory Consistency Models: A Tutorial. *IEEE Computer*, 29(12), 66–76.

## ライセンス

MIT — [LICENSE](./LICENSE) を参照。

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com/)
