// Command altrace-export writes source records from a pull request or an
// agent trace. It is the only part of this module that may use the network,
// and only when asked for a pull request by name.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/altrace-dev-role/rashomon/enterprise/exporters"
	"github.com/altrace-dev-role/rashomon/enterprise/source"
)

type options struct {
	bundle, trace, repo, api, out, project string
	pr                                     int
}

func read(o options) ([]source.Record, []exporters.Skipped, error) {
	switch {
	case o.trace != "":
		b, err := os.ReadFile(o.trace)
		if err != nil {
			return nil, nil, err
		}
		return exporters.TraceRecords(b)
	case o.bundle != "":
		raw, err := os.ReadFile(o.bundle)
		if err != nil {
			return nil, nil, err
		}
		var b exporters.Bundle
		if err := json.Unmarshal(raw, &b); err != nil {
			return nil, nil, err
		}
		r, s := exporters.Records(b)
		return r, s, nil
	case o.repo != "" && o.pr > 0:
		g := exporters.GitHub{Base: o.api, Token: os.Getenv("GITHUB_TOKEN"), Client: &http.Client{Timeout: 30 * time.Second}}
		b, err := g.Pull(context.Background(), o.repo, o.pr)
		if err != nil {
			return nil, nil, err
		}
		r, s := exporters.Records(b)
		return r, s, nil
	}
	return nil, nil, errors.New("give -bundle, -trace, or -repo with -pr")
}

func main() {
	var o options
	flag.StringVar(&o.bundle, "bundle", "", "a pull request exported as JSON")
	flag.StringVar(&o.trace, "trace", "", "an OTLP/JSON agent trace")
	flag.StringVar(&o.repo, "repo", "", "owner/name to fetch a pull request from")
	flag.IntVar(&o.pr, "pr", 0, "the pull request's number")
	flag.StringVar(&o.api, "api", "https://api.github.com", "the API root")
	flag.StringVar(&o.out, "out", ".rashomon", "where sources/ is written")
	flag.StringVar(&o.project, "project", "default", "the project the records belong to")
	flag.Parse()
	records, skipped, err := read(o)
	if err != nil {
		fmt.Fprintln(os.Stderr, "altrace-export:", err)
		os.Exit(1)
	}
	written, skipped := exporters.Export(o.out, o.project, records, skipped)
	for _, s := range skipped {
		fmt.Printf("left out %s: %s\n", s.What, s.Why)
	}
	fmt.Printf("wrote %d records under %s/sources/%s, left out %d\n", len(written), o.out, o.project, len(skipped))
}
