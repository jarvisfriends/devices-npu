// Copyright (c) 2026 Jarvis Friends contributors
// SPDX-License-Identifier: MIT

// Package npu reports neural processing unit information for the
// jarvisfriends devices-* family. NPUs are young hardware with young
// interfaces, so this category is detection-first: it reliably answers
// "does this machine have an NPU and which one", and reports utilization
// where a source actually exists rather than inventing one.
//
// Sources: on Linux, the DRM accel class (/sys/class/accel, used by
// intel_vpu and amdxdna) plus ghw's PCI accelerator scan; utilization comes
// from the intel_vpu driver's cumulative busy-time counter, differenced
// across samples. On Windows, PnP enumeration via WMI finds the device
// (Intel "AI Boost", AMD/Qualcomm "NPU" entries), and at Detailed the
// "NPU Engine" performance counters — present on Windows 11 24H2 with an
// NPU driver — supply Task-Manager-style utilization. Everything else is a
// gap with a reason.
package npu

import (
	"context"
	"fmt"
	"strings"
	"time"

	devices "github.com/jarvisfriends/devices-common"
)

// Collector implements devices.Collector for the npu category.
type Collector struct {
	busy busyState
}

// New builds the NPU collector.
func New() *Collector { return &Collector{} }

// Category satisfies devices.Collector.
func (*Collector) Category() string { return "npu" }

// Static satisfies devices.Collector.
func (*Collector) Static(ctx context.Context, level devices.Level) (devices.Snapshot, error) {
	snap := devices.Snapshot{Taken: time.Now()}
	devs, gaps := detectNPUs(ctx, level)
	snap.Devices = devs
	snap.Gaps = gaps
	snap.Fields = append(snap.Fields,
		devices.Bool("present", "NPU present", len(devs) > 0, devices.Static, devices.Basic))
	return snap, nil
}

// Dynamic satisfies devices.Collector.
func (c *Collector) Dynamic(ctx context.Context, level devices.Level) (devices.Snapshot, error) {
	snap := devices.Snapshot{Taken: time.Now()}
	devs, gaps := c.dynamicNPUs(ctx, level)
	snap.Devices = devs
	snap.Gaps = gaps
	return snap, nil
}

// knownNPUs names the PCI IDs pcidb doesn't describe well yet. Vendor
// 0x8086 is Intel, 0x1022 AMD.
var knownNPUs = map[string]string{
	"8086:7d1d": "Intel NPU (Meteor Lake)",
	"8086:ad1d": "Intel NPU (Arrow Lake)",
	"8086:643e": "Intel NPU (Lunar Lake)",
	"1022:1502": "AMD XDNA NPU (Phoenix)",
	"1022:17f0": "AMD XDNA2 NPU (Strix)",
}

// npuName resolves a vendor:device pair to a friendly name, preferring the
// curated table, then the database name, then an honest hex fallback.
func npuName(vendorID, deviceID, dbName string) string {
	key := strings.ToLower(strings.TrimPrefix(vendorID, "0x")) + ":" +
		strings.ToLower(strings.TrimPrefix(deviceID, "0x"))
	if name, ok := knownNPUs[key]; ok {
		return name
	}
	if dbName != "" {
		return dbName
	}
	return fmt.Sprintf("NPU %s", key)
}
