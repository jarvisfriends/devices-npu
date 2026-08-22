// Copyright (c) 2026 Jarvis Friends contributors
// SPDX-License-Identifier: MIT

// Command devices-npu reports neural processor presence, identity, and
// utilization using the shared devices-common CLI: one-shot, --json,
// --every 0.25, --tui, --web.
package main

import (
	"os"

	"github.com/jarvisfriends/devices-common/cli"
	"github.com/jarvisfriends/devices-common/tui"

	npu "github.com/jarvisfriends/devices-npu"
)

// version is stamped by goreleaser via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(cli.Main(cli.Config{
		Collector: npu.New(),
		Version:   version,
		TUI:       tui.Run,
	}, os.Args[1:], os.Stdout, os.Stderr))
}
