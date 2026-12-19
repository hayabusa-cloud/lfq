# Maintaining lfq

For caller guidance, see [queue selection](../../README.md#queue-types) and [buffer handoff](../../agents/handoff.md).

## Build and test

Use [Atomix Go](../../README.md#compiler-requirement) for local builds, production and benchmarks. `make install-compiler` selects the latest Atomix Go 1.27.x release by default. [Correctness CI](../workflows/ci.yml) runs coverage and race builds with standard Go. Keep sequential examples in both builds.

## Review

- Check the concrete queue’s producer and consumer limits, including paused calls and the [fresh-batch protocol](../../types.go). Match each acquire to the release that publishes the payload or frees the slot.
- Check slot arithmetic against [the builder](../../options.go). For capacity `n`, SPSC and compact queues use `n` slots. The default fetch-and-add rings use `2n`. Preserve the [assembly layout](../../internal/asm/doc.go) of `SPSCIndirect`.
- Keep SPSC calls wait-free. Use `spin.Wait` for contended internal loops. [Retry timing](../../README.md#operations) after `ErrWouldBlock` belongs to the caller.
- For changes to slot reservation, publication or reuse, check the [queue models](../../spec/README.md) and follow a paused caller through the corresponding Go operations.
