# lfq

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/lfq.svg)](https://pkg.go.dev/code.hybscloud.com/lfq)
[![Benchmarks](https://github.com/hayabusa-cloud/lfq/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/lfq/actions/workflows/benchmarks.yml)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/lfq/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/lfq)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Go 语言的无锁和无等待 FIFO 队列实现。

[English](README.md) | **简体中文** | [Español](README.es.md) | [日本語](README.ja.md) | [Français](README.fr.md)

## 概述

`lfq` 提供有界 FIFO 队列，让生产者和消费者可以按各自的节奏工作。队列没有空位时，`Enqueue` 返回 `ErrWouldBlock`。生产者仍持有这个值，可以先处理其他工作，稍后再试。

以容量为 2 的单生产者、单消费者队列（SPSC）为例。写入 `1` 和 `2` 后，队列已满。第一次尝试写入 `3` 时，`Enqueue` 返回 `ErrWouldBlock`。消费者取出 `1` 后，生产者再次尝试写入 `3`。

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

消费者随后依次取出 `2` 和 `3`。最后一次 `Dequeue` 返回 `0` 和 `ErrWouldBlock`。队列中也可能存有 `0`，所以使用返回值前要先检查错误。

### 进度保证

- 即使其他调用方都暂停，**无等待**（wait-free）操作仍能由调用方在有限步内完成。
- 在**无锁**（lock-free）队列中，只要有调用方持续执行队列操作，就一定有调用能够完成。单个调用可能一直无法完成。

返回 `ErrWouldBlock` 表示本次调用已结束，没有传递元素。

## 安装

请使用 Go 1.27 或更高版本，在模块目录下执行以下命令。

```bash
go get code.hybscloud.com/lfq
```

生产构建和基准测试使用 [Atomix Go](#编译器要求)。CI 也会使用标准 Go 编译器验证正确性。

## 队列类型

在 `lfq` 中，队列名称的前两个字母表示生产者的数量（`SP` 为单个，`MP` 为多个），接下来两个字母表示消费者的数量（`SC` 为单个，`MC` 为多个）。

### 选择队列

先分别统计有多少个 goroutine 调用 `Enqueue` 和 `Dequeue`。下列类型化队列允许消费者在生产者仍在写入时取出元素。每行的构造函数和构建器选择同一种实现。构造函数返回指向具体队列的指针，构建器则通过 `lfq.Queue[T]` 接口返回队列。

| 生产者 | 消费者 | 构造函数 | 构建器 |
|---|---|---|---|
| 单个 | 单个 | `lfq.NewSPSC[T](n)` | `lfq.Build[T](lfq.New(n).SingleProducer().SingleConsumer())` |
| 多个 | 单个 | `lfq.NewMPSC[T](n)` | `lfq.Build[T](lfq.New(n).SingleConsumer())` |
| 单个 | 多个 | `lfq.NewSPMCSeq[T](n)` | `lfq.Build[T](lfq.New(n).SingleProducer().Compact())` |
| 多个 | 多个 | `lfq.NewMPMCSeq[T](n)` | `lfq.Build[T](lfq.New(n).Compact())` |

使用 `MPSC` 时，容量至少要等于 `Enqueue` 调用的最大并发数，暂停的调用也要计入。如果还需要严格限制队列中的元素数量，可使用 `lfq.NewMPSCSeq[T](n)`，或在单消费者的构建器上加上 `Compact()`。

有多个消费者时，指定 `Compact()` 即可选择支持并发轮询的 `SPMCSeq` 或 `MPMCSeq`。默认的 `SPMC` 和 `MPMC` 要求[每个批次使用一个新队列](#用新队列处理一个批次)。[并发示例](example_concurrent_test.go)展示了如何用 `SPMCSeq` 向多个工作协程分发任务，以及如何用 `SPSC` 连接流水线的各个阶段。

### 队列实现

先用 `b := lfq.New(n)` 创建一个新的[构建器](options.go)。列名中有 `SP` 就调用 `b.SingleProducer()`，有 `SC` 就调用 `b.SingleConsumer()`，然后执行对应行的构建表达式。这些设置（包括 `Compact()`）都会直接修改 `b`。

| 存储方式 | SPSC | MPSC | SPMC | MPMC | 构建器 |
|---|---|---|---|---|---|
| 类型化值 | `SPSC[T]` | `MPSC[T]` | `SPMC[T]`† | `MPMC[T]`† | `lfq.Build[T](b)` |
| 带序号的类型化值 | — | `MPSCSeq[T]` | `SPMCSeq[T]` | `MPMCSeq[T]` | `lfq.Build[T](b.Compact())` |
| 间接存储 | `SPSCIndirect` | `MPSCIndirect` | `SPMCIndirect`† | `MPMCIndirect` | `b.BuildIndirect()` |
| 紧凑间接存储 | — | `MPSCCompactIndirect` | `SPMCCompactIndirect` | `MPMCCompactIndirect` | `b.Compact().BuildIndirect()` |
| 带序号的间接存储 | — | `MPSCIndirectSeq` | `SPMCIndirectSeq` | `MPMCIndirectSeq` | 仅限直接构造 |
| 指针 | `SPSCPtr` | `MPSCPtr` | `SPMCPtr`† | `MPMCPtr` | `b.BuildPtr()` |
| 带序号的指针 | — | `MPSCPtrSeq` | `SPMCPtrSeq` | `MPMCPtrSeq` | `b.Compact().BuildPtr()` |

† 共享带此标记的队列时，[每个批次使用一个新队列](#用新队列处理一个批次)，最多写入 `Cap()` 个元素。等所有生产者结束后调用 `Drain`，再由一个消费者取出全部元素。

`Compact()` 不改变 SPSC 的实现。在其他配置下，`b.Compact().BuildIndirect()` 会选择对[句柄有限制](#句柄和指针)的紧凑队列。要用带序号的队列传递可能重复或占满整个位宽的 `uintptr` 句柄，请直接调用 `NewMPSCIndirectSeq`、`NewSPMCIndirectSeq` 或 `NewMPMCIndirectSeq`。

## 队列操作

队列接收元素后，`Enqueue` 返回 `nil`。`Dequeue` 成功时返回下一个元素和 `nil`。消费者收到的值取决于所选的[队列接口](types.go)。

| 接口 | 生产者调用 | 消费者收到的值 |
|---|---|---|
| `Queue[T]` | `q.Enqueue(&v)` | 通过赋值获得的 `v` 的副本 |
| `QueueIndirect` | `q.Enqueue(idx)` | `uintptr` 句柄，例如池中的索引 |
| `QueuePtr` | `q.Enqueue(ptr)` | 原来的 `unsafe.Pointer` |

两种操作都可能返回 `lfq.ErrWouldBlock`，即 `iox.ErrWouldBlock`。入队时收到该信号，元素仍由生产者持有。出队时收到该信号，则应忽略返回的零值，稍后再试。

### 下一个槽位仍在使用中

以只有两个槽位的 [`MPMCSeq[int]`](mpmc_seq.go) 队列为例。调用方先占用一个位置，再发布值或释放槽位。第一个槽位上的操作尚未结束时，另一个调用方就可能已经完成了第二个槽位上的操作。

| 初始内容 | 并发操作 | 下一次调用的结果 |
|---|---|---|
| 空 | 一个生产者为 `10` 预留槽位 0 后暂停。另一个生产者在槽位 1 发布了 `11`。 | `Dequeue` 返回 `ErrWouldBlock`。第一个生产者发布后，消费者可以依次取出 `10` 和 `11`。 |
| `10`、`11` | 一个消费者占用槽位 0 后暂停。另一个消费者取出 `11` 并释放槽位 1。 | `Enqueue` 返回 `ErrWouldBlock`。第一个消费者释放槽位 0 后，生产者可以重试。 |

在默认的 MPSC 队列和 `MPSCSeq[T]` 中，生产者尚未完成发布时，`Dequeue` 也可能返回 `ErrWouldBlock`。在 `SPMCSeq[T]` 中，消费者尚未释放槽位时，`Enqueue` 也可能返回该信号。单次轮询无法判断生产者是否已全部结束。

### 限制重试次数

事件循环可以先处理其他工作，稍后再试。如果消费者能够独立运行，同步生产者可以用 `iox.Backoff` 控制重试间隔。

以下是 `func offer(q lfq.Producer[int], item int, attempts int) bool` 的函数体。首次尝试计入总次数。次数为零时立即返回 `false`。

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

如果 `offer` 返回 `false`，元素仍由调用方持有。多个元素共用一个退避对象时，每次成功后都应调用 `Reset`。

### 边接收边汇总事件

三个数据源各自向同一个消费者发送读数 `1`、`2` 和 `3`。每个数据源同一时间最多有一次 `Enqueue` 调用。`NewMPSC` 将请求的容量从 3 向上取整到 4，足以让三个生产者同时入队。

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

只有消费者会更新 `totals`。它在成功取出九个事件后结束循环，暂时取不到事件时，计数和各项总和都保持不变。如果在第一次出队前就调用 `wg.Wait()`，生产者可能一直等不到空位。

对于长度未知的数据流，可以让另一个 goroutine 等待所有生产者结束，再通知 `MPSC` 的消费者。在此期间，消费者继续取出元素。收到通知后，消费者还要调用 `Dequeue` 直到返回 `ErrWouldBlock`，因为通知前的最后一次轮询可能错过最后一个元素。

### 用新队列处理一个批次

共享 `SPMC[T]`、`MPMC[T]`、`SPMCIndirect` 或 `SPMCPtr` 时，每个批次都要使用新队列，最多写入 `Cap()` 个元素。等待所有生产者的最后一次 `Enqueue` 返回，**在第一次出队前**调用 `Drain`，随后由同一个消费者持续取出元素，直到收到 `ErrWouldBlock`。

`lfq.Build[T]` 返回的 `lfq.Queue[T]` 接口没有 `Drain` 方法。这里用 `lfq.NewMPMC[string](4)` 取得 `*lfq.MPMC[string]`，消费者可以直接调用 `q.Drain()`。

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

队列能容纳全部三条消息，因此 `wg.Wait()` 可以在第一次出队前返回。消息顺序取决于生产者的执行顺序。`Drain` 关闭出队阈值检查，`Dequeue` 逐条取出消息。

根据 [`Drainer` 的约定](types.go)，`Drain` 对默认的 MPSC 队列只起提示作用，对 `MPMCIndirect` 和 `MPMCPtr` 则不执行任何操作。

## 缓冲区的所有权

出队成功后，队列中的槽位就空出来了，但消费者可能还在使用该元素指向的数据。

### 队列复制的内容

`Enqueue(&msg)` 成功时，队列通过赋值复制 `msg`。生产者可以立即给变量重新赋值。对于切片，副本有自己的长度和容量，但两个切片仍指向同一个底层数组。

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

缩短 `msg` 后，`received` 的长度仍然是 2。通过 `received` 写入数据时，`buf` 的内容会从 `go` 变成 `Go`。**消费者用完缓冲区后，生产者才能覆盖其中的数据。** 消费者可以通过[第二个队列](#将缓冲区归还给池)通知生产者何时可以复用缓冲区。

### 句柄和指针

一个生产者写入、多个消费者同时轮询时，传递句柄用 `NewSPMCIndirectSeq`，传递指针用 `NewSPMCPtrSeq`。

- **句柄。** 除 SPSC 外，`Compact().BuildIndirect()` 接受包括零在内的 63 位句柄。有多个消费者时，只要还有消费者可能观察到这些句柄，就必须保持句柄互异，暂停的消费者也要考虑在内。
- **指针。** 指针入队成功后，将对象交给消费者使用。采用打包存储的指针队列只保存地址的位表示。交接完成前，请保留对每个 Go 对象的类型化引用并确保其地址稳定。[指针示例](example_test.go)使用 `runtime.Pinner` 固定数组。

### 将缓冲区归还给池

[缓冲池示例](example_test.go)用两个队列传递索引。生产者从 `free` 取出索引，填好缓冲区后把索引放入 `ready`。消费者完成最后一次读取后，将索引归还给 `free`。这里让生产者和消费者轮流操作，便于看清索引 `0` 何时可以再次使用。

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

从 `ready` 取出 `hello` 对应的索引后，`free` 仍然是空的。消费者归还索引 `0` 后，生产者就能用 `again` 覆盖 `hello`。最后两次读取依次输出 `world` 和 `again`。

两个队列都能容纳池中的全部索引。每个借出的索引恰好归还一次，就能保证归还时总有空位。生产者和消费者并发运行时，使用取出的索引前应先检查是否返回了 `ErrWouldBlock`，因为零也是有效索引。

## 容量与算法

请求的容量小于 2 时，构造函数会触发 panic。其余容量向上取整到 2 的幂。例如，请求容量为 1,000 时，`Cap() == 1024`。队列不提供 `Len` 方法。请根据每次操作的返回结果判断是否成功传递了元素。

- **SPSC** 使用含 `n` 个槽位的 Lamport 环形缓冲区（1977 年），容量为 `n`。生产者写入值后推进队尾游标。消费者读取并清空类型化槽位后推进队头游标。每次调用最多刷新一次对端游标的缓存。入队和出队都是无等待操作。类型化 SPSC 队列的 64 位游标回绕前，应停止使用该队列。
- **默认的 MPSC 队列**用原子加法（FAA）预留位置。`MPSC[T]`、`MPSCIndirect` 和 `MPSCPtr` 中同时进行的 `Enqueue` 调用最多为 `Cap()` 个，暂停的调用也要计入。`P` 个生产者并发入队时，队列可能暂时多接收至多 `P-1` 个元素。
- **FAA 环形缓冲区**用于除 SPSC 以外的所有默认队列，每个队列有 `2n` 个物理槽位。类型化的 `MPMC` 和 `SPMC` 使用轮次标记，设计源于 Nikolaev 的可扩展循环队列（SCQ，2019 年）。
- **紧凑模式**对 SPSC 以外的队列使用比较并交换（CAS）和 `n` 个槽位。槽位大小取决于载荷和元数据。`Compact()` 对 SPSC 没有影响。

`MPMCIndirect` 和 `MPMCPtr` 通过 128 位 CAS 同时发布值和槽位的代次。如果一个生产者领取票号后暂停，另一个生产者仍可在该位置发布值。多个生产者并发入队时，元素数量可能超过标称容量。

[队列模型](spec/README.md)列出了检查的调度情形和范围。

### 环形缓冲区的存储开销

请求的容量同为 1,000 时，以下三种队列的 `Cap()` 相同，底层数组的大小却有所不同。表中不计队列对象本身和内存分配器的额外开销。

| 队列 | 物理槽位数 | 每个槽位的字节数 | 数组大小 |
|---|---|---|---|
| [`SPSC[int64]`](spsc.go) | 1,024 | 8 | 8 KiB |
| [`MPSC[int64]`](mpsc.go) | 2,048 | 72 | 144 KiB |
| [`MPSCSeq[int64]`](mpsc_seq.go) | 1,024 | 72 | 72 KiB |

`SPSC[int64]` 直接存储值。两种 MPSC 队列的每个槽位还包含 8 字节的标记和 56 字节的填充。换用其他元素类型时，还要考虑 `T` 的大小和对齐要求。

## 构建与测试

### 编译器要求

[Atomix Go 编译器](https://github.com/hayabusa-cloud/go)会内联 `atomix` 操作。在 Linux amd64、Linux arm64 和 macOS arm64 上，可以在 `lfq` 仓库根目录运行以下命令，安装编译器、构建包并执行测试。

```bash
make install-compiler
make build
make test
```

要从源码构建编译器，请改用 `make install-compiler-source`。两个目标默认使用 Go 1.27.x 系列最新发布的 Atomix 编译器。要选择特定版本，请设置环境变量 `COMPILER_TAG`。查询版本使用 `jq`，可通过 `GH_TOKEN` 向 GitHub 验证身份。从源码构建时，请在 `PATH` 中使用官方 Go 1.27.x 的最新版本。

手动安装时，请在[编译器发布页](https://github.com/hayabusa-cloud/go/releases)下载对应平台的归档文件，用同一版本的 `SHA256SUMS` 校验，然后将解压出的 `go` 目录放在 `$HOME/sdk/${COMPILER_TAG:-go1.27-atomix}`。

构建应用程序时，在应用的模块目录下调用该编译器。

```bash
# 构建使用 lfq 的应用程序
compiler="$HOME/sdk/${COMPILER_TAG:-go1.27-atomix}"
GOTOOLCHAIN=local GOROOT="$compiler" "$compiler/bin/go" build ./...
```

### 竞态检测

运行 `go test -run '^Example' -v .` 检查示例，或运行 `go test ./...` 执行完整测试。`go test -race ./...` 包含顺序执行的示例，排除[并发示例](example_concurrent_test.go)，并跳过部分并发测试。竞态检测器无法观察到 Atomix 汇编代码中的所有同步操作。

## 基准测试

CI 在原生 Linux amd64 和 arm64 上使用 Atomix 编译器和 `GOMAXPROCS=2` 运行 `make bench-ci`。Actions 摘要显示每项基准十次采样的中位数，涵盖会话交接与重试、四种默认间接队列各执行一次入队和出队，以及 `SPMCIndirectSeq` 多消费者并发出队。原始样本保存在工作流产物中。

`Handoff` 在两个 goroutine 之间传递一个值，分别使用 `sess` 的四槽 SPSC 数据队列和相同容量的 Go 缓冲通道。两者在队列满或空时都使用 `iox.Backoff`。`ns/op` 包含等待时间，`waits/op` 表示每传递一个值时两端等待次数之和。

`FullRetry` 在单个 goroutine 中测量向已满队列入队失败、出队一个值并成功重试入队的过程。运行 `make bench-session` 可执行会话基准测试，运行 `make bench` 可执行全部基准测试。

在 amd64 和 arm64 上，以下基准测试在同一个 goroutine 中比较 `SPSC[uintptr]`（Go）和 `SPSCIndirect`（汇编）。`EnqueueDequeue` 测量一次入队紧接一次出队的总耗时。`EnqueueWithBatchDrain` 给出每次入队的平均耗时，其中包括每入队 1024 次后排空队列的时间。类型化队列在出队时将槽位置零。间接队列会保留槽中的值，直到复用该槽位。

```bash
make bench-ci BENCH_PATTERN='^BenchmarkSPSC(TypedGo|IndirectAsm)'
```

## 依赖

- [code.hybscloud.com/iox](https://code.hybscloud.com/iox) — 语义错误 (`ErrWouldBlock`)
- [code.hybscloud.com/atomix](https://code.hybscloud.com/atomix) — 显式内存顺序的原子原语
- [code.hybscloud.com/spin](https://code.hybscloud.com/spin) — 自旋原语

## 平台支持

| 平台 | 状态 |
|------|------|
| linux/amd64, linux/arm64 (LSE2) | Linux 6.18 及以上版本的生产环境 |
| linux/riscv64, linux/loong64 | CI 交叉编译 |
| darwin/amd64, darwin/arm64 | 开发环境。CI 在 darwin/arm64 上运行测试。 |
| freebsd/amd64, freebsd/arm64 | 开发环境 |

## 参考文献

- Nikolaev, R. (2019). A Scalable, Portable, and Memory-Efficient Lock-Free FIFO Queue. *DISC 2019 (LIPIcs)*. https://doi.org/10.4230/LIPIcs.DISC.2019.28. Preprint: https://arxiv.org/abs/1908.04511.
- Lamport, L. (1977). Proving the Correctness of Multiprocess Programs. *IEEE Transactions on Software Engineering*, 3(2), 125–143.
- Vyukov, D. (2010). Bounded MPMC Queue. *1024cores.net*. https://1024cores.net/home/lock-free-algorithms/queues/bounded-mpmc-queue.
- Herlihy, M. (1991). Wait-Free Synchronization. *ACM Transactions on Programming Languages and Systems*, 13(1), 124–149.
- Herlihy, M., & Wing, J. M. (1990). Linearizability: A Correctness Condition for Concurrent Objects. *ACM Transactions on Programming Languages and Systems*, 12(3), 463–492.
- Michael, M. M., & Scott, M. L. (1996). Simple, Fast, and Practical Non-Blocking and Blocking Concurrent Queue Algorithms. In *Proceedings of the 15th ACM Symposium on Principles of Distributed Computing (PODC '96)*, pp. 267–275.
- Adve, S. V., & Gharachorloo, K. (1996). Shared Memory Consistency Models: A Tutorial. *IEEE Computer*, 29(12), 66–76.

## 许可证

MIT — 参见 [LICENSE](./LICENSE)。

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com/)
