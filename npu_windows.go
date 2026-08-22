// Copyright (c) 2026 Jarvis Friends contributors
// SPDX-License-Identifier: MIT

//go:build windows

package npu

import (
	"context"
	"encoding/csv"
	"os/exec"
	"strconv"
	"strings"
	"sync"

	"github.com/yusufpapurcu/wmi"

	devices "github.com/jarvisfriends/devices-common"
)

// busyState is unused on Windows (typeperf does its own rate math), but the
// Collector embeds one on every platform to keep the struct uniform.
type busyState struct{ _ sync.Mutex }

// win32PnPEntity is the subset of the PnP class the detection query reads.
type win32PnPEntity struct {
	Name         string
	Status       string
	DeviceID     string
	Manufacturer string
}

// detectNPUs finds NPU PnP devices by the names vendors actually ship:
// Intel's shows as "Intel(R) AI Boost", AMD's and Qualcomm's carry "NPU".
// "Neural" catches stragglers. IPU is deliberately not matched — on Intel
// machines that's the camera image processor.
func detectNPUs(_ context.Context, level devices.Level) ([]devices.Device, []devices.Gap) {
	var entities []win32PnPEntity
	query := "SELECT Name, Status, DeviceID, Manufacturer FROM Win32_PnPEntity " +
		"WHERE Name LIKE '%AI Boost%' OR Name LIKE '%NPU%' OR Name LIKE '%Neural%'"
	if err := wmi.Query(query, &entities); err != nil {
		return nil, []devices.Gap{{Field: "detect", Reason: "PnP query failed: " + err.Error()}}
	}

	var out []devices.Device
	for i, e := range entities {
		// WMI's LIKE is case-insensitive and substring-happy: "%NPU%"
		// matches "Microsoft Input Configuration Device". Keep only names
		// where the marker stands as its own word.
		if !looksLikeNPUName(e.Name) {
			continue
		}
		id := strings.ToLower(e.DeviceID)
		if id == "" {
			id = "npu" + strconv.Itoa(i)
		}
		d := devices.Device{ID: id, Name: e.Name}
		if e.Manufacturer != "" {
			d.Fields = append(d.Fields,
				devices.Str("vendor", "Vendor", e.Manufacturer, devices.Static, devices.Basic))
		}
		d.Fields = append(d.Fields,
			devices.Str("status", "Status", e.Status, devices.Static, devices.Basic))
		if level >= devices.Detailed {
			d.Fields = append(d.Fields,
				devices.Str("device_id", "Device ID", e.DeviceID, devices.Static, devices.Detailed))
		}
		out = append(out, d)
	}
	return out, nil
}

// looksLikeNPUName reports whether a PnP device name names an NPU rather
// than merely containing the letters: "AI Boost" and "Neural" anywhere, but
// "NPU" only as a standalone uppercase token.
func looksLikeNPUName(name string) bool {
	lower := strings.ToLower(name)
	if strings.Contains(lower, "ai boost") || strings.Contains(lower, "neural") {
		return true
	}
	for _, tok := range strings.FieldsFunc(name, func(r rune) bool {
		return (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') && (r < '0' || r > '9')
	}) {
		if tok == "NPU" {
			return true
		}
	}
	return false
}

// dynamicNPUs samples the "NPU Engine" performance counters, which exist on
// Windows 11 24H2+ with an NPU driver and follow the same instance grammar
// as the GPU Engine set. Basic reports nothing (the 1s counter sample is a
// Detailed-cost operation, same policy as WDDM GPU counters).
func (c *Collector) dynamicNPUs(ctx context.Context, level devices.Level) ([]devices.Device, []devices.Gap) {
	if level < devices.Detailed {
		return nil, nil
	}
	out, err := exec.CommandContext(ctx, "typeperf",
		`\NPU Engine(*)\Utilization Percentage`, "-sc", "1").Output()
	if err != nil {
		return nil, []devices.Gap{{
			Field:  "usage",
			Reason: "NPU Engine counters unavailable (needs Windows 11 24H2 and an NPU driver)",
		}}
	}
	byLUID, err := parseNPUEngineCSV(string(out))
	if err != nil {
		return nil, []devices.Gap{{Field: "usage", Reason: err.Error()}}
	}
	var devs []devices.Device
	for luid, pct := range byLUID {
		devs = append(devs, devices.Device{
			ID: "luid:" + luid,
			Fields: []devices.Field{
				devices.Pct("usage_percent", "Usage", float64(int(min(pct, 100)*10))/10, devices.Dynamic, devices.Detailed),
			},
		})
	}
	return devs, nil
}

// parseNPUEngineCSV sums utilization per adapter LUID from typeperf output;
// instance names look like pid_1234_luid_0x00000000_0x0000ABCD_..., and the
// last complete sample row wins.
func parseNPUEngineCSV(text string) (map[string]float64, error) {
	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord = -1
	records, err := r.ReadAll()
	if err != nil || len(records) < 2 {
		return nil, err
	}
	header := records[0]
	var values []string
	for i := len(records) - 1; i >= 1; i-- {
		if len(records[i]) == len(header) {
			values = records[i]
			break
		}
	}
	if values == nil {
		return map[string]float64{}, nil
	}
	sums := map[string]float64{}
	for col := 1; col < len(header); col++ {
		v, vErr := strconv.ParseFloat(strings.TrimSpace(values[col]), 64)
		if vErr != nil {
			continue
		}
		_, after, ok := strings.Cut(header[col], "luid_")
		if !ok {
			continue
		}
		parts := strings.SplitN(after, "_", 3)
		if len(parts) < 2 {
			continue
		}
		sums[parts[0]+"_"+parts[1]] += v
	}
	return sums, nil
}
