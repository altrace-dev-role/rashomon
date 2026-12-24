package main

import (
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/altrace-dev-role/rashomon/internal/diagnose"
	"github.com/altrace-dev-role/rashomon/internal/selfguard"
	"github.com/altrace-dev-role/rashomon/internal/spend"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// cmdDiagnose is `rashomon diagnose`: what the project's sessions repeat, what
// it cost and what to change (internal/diagnose). It opens no connection, and
// writes nothing but the pack a person asks for. The pack drafts the gates and
// rules an agent is held to, so an agent session does not get to write it.
func cmdDiagnose(args []string, stdout io.Writer) error {
	o, asJSON, err := diagnoseArgs(args)
	if err != nil {
		return err
	}
	if o.OutPack != "" {
		if s := selfguard.AgentSignal(os.Getenv); s != "" {
			return selfguard.Refusal(s, "the pack drafts the gates and rules an agent is held to", "diagnose --out-pack", "written")
		}
		if err := refuseRecent("the pack drafts the gates and rules an agent is held to", "diagnose --out-pack", "written"); err != nil {
			return err
		}
	}
	if o.StoreRoot, err = store.DefaultRoot(); err != nil {
		return err
	}
	rep, err := diagnose.Run(o)
	if err != nil {
		return err
	}
	if o.OutPack != "" {
		if err := diagnose.WritePack(o.OutPack, rep); err != nil {
			return err
		}
	}
	if asJSON {
		return printJSON(stdout, rep)
	}
	if err := diagnose.Text(stdout, rep); err != nil || o.OutPack == "" {
		return err
	}
	_, err = fmt.Fprintf(stdout, "\nThe drafts are in %s; none applies until you move it into place.\n", o.OutPack)
	return err
}

// diagnoseArgs reads the verb's arguments.
func diagnoseArgs(args []string) (o diagnose.Options, asJSON bool, err error) {
	o.Days = diagnose.DefaultDays
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "--json":
			asJSON = true
		case "--redact":
			o.Redact = true
		case "--days", "--project", "--out-pack":
			i++
			if i >= len(args) || args[i] == "" {
				return o, false, fmt.Errorf("%s needs a value", a)
			}
			switch v := args[i]; a {
			case "--project":
				o.Project = v
			case "--out-pack":
				o.OutPack = v
			default:
				if o.Days, err = strconv.Atoi(v); err != nil || o.Days < 1 || o.Days > spend.MaxDays {
					return o, false, fmt.Errorf("--days needs a whole number of days from 1 to %d, got %q", spend.MaxDays, v)
				}
			}
		default:
			return o, false, fmt.Errorf("unknown argument %q", a)
		}
	}
	return o, asJSON, nil
}
