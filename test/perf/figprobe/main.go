//go:build perf

// Command figprobe reads the platform graph's figures once, in a process of
// its own, so that a perf test can measure what a hook entry would pay for
// platform.Figures: the process's peak memory and its wall time. It takes a
// repository root and a comma-separated list of names, and prints what
// Figures answered as JSON; an empty list asks for no name, the process's own
// floor. With -symbols before the root it reads platform.Symbols in its
// place, which is the read the prompt hook makes, and prints the symbols it
// gave with the fan-in each carries. It runs under the limits the hook entry
// processes run under. Only test/perf builds it, behind the perf tag.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/platform"
)

// The hook entries' runtime limits (cmd/rashomon: hookGCPercent and
// hookMemoryLimitBytes), and the longest this probe lets one read run.
const (
	gcPercent   = 100
	memoryLimit = 32 << 20
	readLimit   = 2 * time.Minute
)

func main() { os.Exit(run(os.Args[1:])) }

// run reads the figures of args[1] at the root args[0] and prints them, and
// returns the process's exit code: 2 for a wrong call, 1 for a figure it
// could not print. A first argument of -symbols reads the symbols of the
// two that follow in place of their figures.
func run(args []string) int {
	symbols := len(args) > 0 && args[0] == "-symbols"
	if symbols {
		args = args[1:]
	}
	if len(args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: figprobe [-symbols] ROOT NAME[,NAME...]")
		return 2
	}
	debug.SetGCPercent(gcPercent)
	debug.SetMemoryLimit(memoryLimit)
	var names []string
	if args[1] != "" {
		names = strings.Split(args[1], ",")
	}
	ctx, cancel := context.WithTimeout(context.Background(), readLimit)
	defer cancel()
	var got any
	if symbols {
		got = platform.Symbols(ctx, args[0], names)
	} else {
		got = platform.Figures(ctx, args[0], names, platform.DefaultBound)
	}
	if err := json.NewEncoder(os.Stdout).Encode(got); err != nil {
		fmt.Fprintln(os.Stderr, "figprobe:", err)
		return 1
	}
	return 0
}
