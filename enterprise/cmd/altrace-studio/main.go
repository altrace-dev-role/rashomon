// Command altrace-studio serves the review screen on this machine, or writes
// it as one file.
package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/altrace-dev-role/rashomon/enterprise/studio"
)

func run(addr, out, static string) error {
	episodes, err := studio.Sample()
	if err != nil {
		return err
	}
	if static != "" {
		b, err := studio.Page(episodes, false)
		if err != nil {
			return err
		}
		return os.WriteFile(static, b, 0o600)
	}
	fmt.Printf("Studio on http://%s (sample episodes). Approved files go to %s\n", addr, out)
	s := &http.Server{Addr: addr, Handler: studio.Handler(episodes, out), ReadHeaderTimeout: 5 * time.Second}
	return s.ListenAndServe()
}

func main() {
	addr := flag.String("addr", "127.0.0.1:7717", "where to listen")
	out := flag.String("out", "altrace-approved", "where approved files are written")
	static := flag.String("static", "", "write the page to this file and exit")
	flag.Parse()
	if err := run(*addr, *out, *static); err != nil {
		fmt.Fprintln(os.Stderr, "altrace-studio:", err)
		os.Exit(1)
	}
}
