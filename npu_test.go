// Copyright (c) 2026 Jarvis Friends contributors
// SPDX-License-Identifier: MIT

package npu

import (
	"context"
	"testing"

	devices "github.com/jarvisfriends/devices-common"
)

func TestCategory(t *testing.T) {
	if got := New().Category(); got != "npu" {
		t.Fatalf("Category() = %q", got)
	}
}

func TestStaticAlwaysAnswersPresence(t *testing.T) {
	snap, err := New().Static(context.Background(), devices.Basic)
	if err != nil {
		t.Fatal(err)
	}
	present, ok := snap.Field("present")
	if !ok {
		t.Fatal("no present field — the one question this category must answer")
	}
	if has, _ := present.Value.(bool); has && len(snap.Devices) == 0 {
		t.Error("present=true but no devices listed")
	}
}

func TestDynamicDoesNotError(t *testing.T) {
	c := New()
	ctx := context.Background()
	for range 2 {
		snap, err := c.Dynamic(ctx, devices.Detailed)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range snap.Devices {
			if f, ok := d.Field("usage_percent"); ok {
				if v, _ := f.Float(); v < 0 || v > 100 {
					t.Errorf("%s usage = %v", d.ID, v)
				}
			}
		}
	}
}

func TestNPUName(t *testing.T) {
	if got := npuName("0x8086", "0x7d1d", ""); got != "Intel NPU (Meteor Lake)" {
		t.Errorf("known id = %q", got)
	}
	if got := npuName("8086", "643e", ""); got != "Intel NPU (Lunar Lake)" {
		t.Errorf("bare hex id = %q", got)
	}
	if got := npuName("1234", "5678", "DB Name"); got != "DB Name" {
		t.Errorf("db fallback = %q", got)
	}
	if got := npuName("1234", "5678", ""); got != "NPU 1234:5678" {
		t.Errorf("hex fallback = %q", got)
	}
}
