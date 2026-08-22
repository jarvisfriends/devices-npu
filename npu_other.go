// Copyright (c) 2026 Jarvis Friends contributors
// SPDX-License-Identifier: MIT

//go:build !linux && !windows

package npu

import (
	"context"
	"runtime"
	"sync"

	devices "github.com/jarvisfriends/devices-common"
)

type busyState struct{ _ sync.Mutex }

func detectNPUs(context.Context, devices.Level) ([]devices.Device, []devices.Gap) {
	return nil, []devices.Gap{{Field: "detect", Reason: "npu detection not implemented on " + runtime.GOOS}}
}

func (c *Collector) dynamicNPUs(context.Context, devices.Level) ([]devices.Device, []devices.Gap) {
	return nil, []devices.Gap{{Field: "usage", Reason: "npu readings not implemented on " + runtime.GOOS}}
}
