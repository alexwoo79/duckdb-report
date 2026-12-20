// Command duckdb-report-cli runs DuckDB Report Studio workspace operations,
// SQL analysis, report rendering, diagnostics, and ER diagram exports without
// launching the desktop UI.
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/alexwoo79/duckdb-report/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	exitCode := cli.Execute(ctx, os.Args[1:], nil, os.Stdout, os.Stderr)
	stop()
	if exitCode != 0 {
		os.Exit(exitCode)
	}
}
