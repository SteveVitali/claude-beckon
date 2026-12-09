// Command trace-capture records real Claude Code hook and registry traces into
// sanitised fixtures under testdata/traces/ (spec §13 REQ-TS-6). It is the
// Phase 0 harness (note 08 § Method) in Go, a development tool that is not
// shipped. It never touches the operator's settings.json: sessions get the
// capture hook only through `claude --settings <sandbox file>`.
//
//	trace-capture run -scenario S [-sandbox DIR] [-config-dir DIR] [-model M] -- <claude args>
//	trace-capture sample -root DIR -out FILE [-for 1h] CONFIG_DIR...
//	trace-capture sanitise -run DIR [-registry FILE] -out testdata/traces/S
//	trace-capture hook   (what the sandbox settings register; always exits 0)
package main

import (
	"fmt"
	"os"
)

const usage = "usage: trace-capture run|sample|sanitise|hook [flags] (see the package doc)"

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	args := os.Args[2:]
	var err error
	switch os.Args[1] {
	case "hook":
		captureHook(os.Stdin, os.Getenv, traceDir())
		return
	case "run":
		err = runCmd(args)
	case "sample":
		err = sampleCmd(args)
	case "sanitise", "sanitize":
		err = sanitiseCmd(args)
	default:
		err = fmt.Errorf("unknown command %q; %s", os.Args[1], usage)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "trace-capture:", err)
		os.Exit(1)
	}
}
