package main

import (
	"os"

	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/settings"
)

// pluginLocations is the settings layers install.FindPlugin reads
// enabledPlugins from, resolved for the working directory as statusHooks
// resolves disableAllHooks: a plugin a project enables runs in that project.
// Without a working directory there is no project, and the user and managed
// layers alone are read.
func pluginLocations() (settings.Locations, error) {
	cwd, cwdErr := os.Getwd()
	loc, err := settings.DefaultLocations(cwd)
	if err != nil {
		return settings.Locations{}, err
	}
	if cwdErr != nil {
		loc.Project, loc.Local = "", ""
	}
	return loc, nil
}

// guardPlugin is the plugin install a refusal asks about when it guards state
// that applies in every directory: watch's write to the user settings file and
// purge's removal of the one store.
//
// It looks twice: through every layer resolved for the working directory,
// where a project may enable a plugin the user's file does not name, and
// through the user layer alone, which is every other directory. A project
// that switches the plugin off for itself leaves it running everywhere else,
// so the second look keeps a refusal that the first, answering for this
// directory only, would drop. It returns the more enabled of the two answers,
// so a refusal on Live or on Enabled holds when either look would make it.
func guardPlugin(loc settings.Locations) (*install.Plugin, error) {
	here, err := install.FindPlugin(loc)
	if err != nil {
		return nil, err
	}
	everywhere, err := install.FindPlugin(settings.Locations{User: loc.User})
	if err != nil {
		return nil, err
	}
	if enabledness(everywhere) > enabledness(here) {
		return everywhere, nil
	}
	return here, nil
}

// enabledness orders installs for guardPlugin: one that records on its own,
// then one that is enabled, then any other, and no install at all.
func enabledness(found *install.Plugin) int {
	switch {
	case found == nil:
		return 0
	case found.Live():
		return 2
	case found.Enabled:
		return 1
	}
	return 0
}
