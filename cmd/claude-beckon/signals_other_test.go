//go:build !unix

package main

import "os"

// sigStop and sigCont have no equivalent here; the tests that use them skip
// off macOS and Linux.
var sigStop, sigCont os.Signal = os.Interrupt, os.Interrupt
