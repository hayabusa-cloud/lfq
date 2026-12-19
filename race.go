// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

//go:build race

package lfq

// RaceEnabled is true when the race detector is active.
// Some concurrent tests skip this build because the detector cannot
// observe all synchronization in Atomix assembly.
const RaceEnabled = true
