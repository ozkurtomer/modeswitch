// Command modeswitch switches your desktop between work, focus, meeting and
// chill modes with a single command.
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/ozkurtomer/modeswitch/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := cli.Execute(ctx, os.Args[1:])
	stop()
	os.Exit(code)
}
