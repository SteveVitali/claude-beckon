// Command claude-beckon watches every Claude Code session and posts a native
// notification, with click-to-focus, when one needs you (spec §1.2). One
// binary provides every component; its subcommands are the only entry points
// (REQ-AR-1).
package main

import "os"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
