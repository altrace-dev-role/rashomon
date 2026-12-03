package main

import (
	"os"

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
