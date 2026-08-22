// Copyright (c) 2026 Jarvis Friends contributors
// SPDX-License-Identifier: MIT

//go:build linux

package npu

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jaypipes/ghw"

	devices "github.com/jarvisfriends/devices-common"
)

// busyState remembers the previous cumulative busy-time sample per accel
// node so utilization can be computed as a rate.
type busyState struct {
	mu   sync.Mutex
	prev map[string]busySample
}

type busySample struct {
	busyUs uint64
	at     time.Time
}

// detectNPUs unions the DRM accel class (what the driver bound) with ghw's
// PCI accelerator scan (what the bus reports), keyed by PCI address.
func detectNPUs(_ context.Context, level devices.Level) ([]devices.Device, []devices.Gap) {
	found := map[string]*devices.Device{}
	var order []string

	nodes, _ := filepath.Glob("/sys/class/accel/accel[0-9]*")
	for _, node := range nodes {
		devDir := filepath.Join(node, "device")
		addr := pciAddrOf(devDir)
		id := "pci:" + addr
		if addr == "" {
			id = filepath.Base(node)
		}
		vendor := readTrimmed(filepath.Join(devDir, "vendor"))
		device := readTrimmed(filepath.Join(devDir, "device"))
		d := &devices.Device{ID: id, Name: npuName(vendor, device, "")}
		d.Fields = append(d.Fields,
			devices.Str("accel_node", "Accel node", "/dev/accel/"+filepath.Base(node), devices.Static, devices.Basic))
		if drv, err := filepath.EvalSymlinks(filepath.Join(devDir, "driver")); err == nil {
			d.Fields = append(d.Fields,
				devices.Str("driver", "Driver", filepath.Base(drv), devices.Static, devices.Basic))
		}
		if level >= devices.Detailed && addr != "" {
			d.Fields = append(d.Fields,
				devices.Str("address", "PCI address", addr, devices.Static, devices.Detailed))
		}
		found[id] = d
		order = append(order, id)
	}

	// ghw catches NPUs whose driver didn't bind (so no accel node exists) —
	// presence is still worth reporting, with the missing driver as the gap.
	var gaps []devices.Gap
	if acc, err := ghw.Accelerator(ghw.WithDisableWarnings()); err == nil {
		for _, a := range acc.Devices {
			if a.PCIDevice == nil {
				continue
			}
			id := "pci:" + strings.ToLower(a.Address)
			if _, ok := found[id]; ok {
				continue
			}
			var vendorID, deviceID, dbName, vendorName string
			if a.PCIDevice.Vendor != nil {
				vendorID, vendorName = a.PCIDevice.Vendor.ID, a.PCIDevice.Vendor.Name
			}
			if a.PCIDevice.Product != nil {
				deviceID, dbName = a.PCIDevice.Product.ID, a.PCIDevice.Product.Name
			}
			d := &devices.Device{ID: id, Name: npuName(vendorID, deviceID, dbName)}
			if vendorName != "" {
				d.Fields = append(d.Fields,
					devices.Str("vendor", "Vendor", vendorName, devices.Static, devices.Basic))
			}
			gaps = append(gaps, devices.Gap{Field: id, Reason: "accelerator on the bus but no accel driver bound"})
			found[id] = d
			order = append(order, id)
		}
	}

	out := make([]devices.Device, 0, len(order))
	for _, id := range order {
		out = append(out, *found[id])
	}
	return out, gaps
}

// dynamicNPUs turns the intel_vpu cumulative busy counter into utilization.
// The first sample establishes the baseline; every later one reports the
// rate. Drivers without the counter (amdxdna today) get a gap.
func (c *Collector) dynamicNPUs(_ context.Context, _ devices.Level) ([]devices.Device, []devices.Gap) {
	nodes, _ := filepath.Glob("/sys/class/accel/accel[0-9]*")
	if len(nodes) == 0 {
		return nil, []devices.Gap{{Field: "usage", Reason: "no accel devices (no NPU or driver not loaded)"}}
	}

	now := time.Now()
	var out []devices.Device
	var gaps []devices.Gap
	for _, node := range nodes {
		devDir := filepath.Join(node, "device")
		id := "pci:" + pciAddrOf(devDir)

		raw := readTrimmed(filepath.Join(devDir, "npu_busy_time_us"))
		if raw == "" {
			gaps = append(gaps, devices.Gap{
				Field:  filepath.Base(node) + ".usage",
				Reason: "driver exposes no busy-time counter (intel_vpu only, kernel ≥ 6.8)",
			})
			continue
		}
		busyUs, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			continue
		}

		c.busy.mu.Lock()
		if c.busy.prev == nil {
			c.busy.prev = map[string]busySample{}
		}
		prev, had := c.busy.prev[id]
		c.busy.prev[id] = busySample{busyUs: busyUs, at: now}
		c.busy.mu.Unlock()

		d := devices.Device{ID: id}
		if had && busyUs >= prev.busyUs {
			elapsed := now.Sub(prev.at).Microseconds()
			if elapsed > 0 {
				pct := float64(busyUs-prev.busyUs) / float64(elapsed) * 100
				d.Fields = append(d.Fields,
					devices.Pct("usage_percent", "Usage", float64(int(min(pct, 100)*10))/10, devices.Dynamic, devices.Basic))
			}
		}
		if len(d.Fields) > 0 {
			out = append(out, d)
		}
	}
	return out, gaps
}

func pciAddrOf(devDir string) string {
	if resolved, err := filepath.EvalSymlinks(devDir); err == nil {
		if base := filepath.Base(resolved); strings.Count(base, ":") == 2 {
			return strings.ToLower(base)
		}
	}
	return ""
}

func readTrimmed(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}
