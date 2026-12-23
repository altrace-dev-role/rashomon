// Command xraygen runs the X-Ray from a checkout, until the rashomon binary
// takes it as a verb of its own.
package main

import (
	"os"

	"github.com/altrace-dev-role/rashomon/internal/xray"
)

func main() {
	os.Exit(xray.Command(os.Args[1:], os.Stdout, os.Stderr))
}
