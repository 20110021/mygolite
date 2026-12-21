package main

import (
	"runtime"
)

func runGenerate(args []string) error {
	fs := newFlags("generate", "[dir]", "Generates native modules and Go catalog accessors.")
	if err := fs.Parse(args); err != nil {
		return err
	}
	c, err := loadConfig(dirArg(fs.Args()))
	if err != nil {
		return err
	}
	modules, err := appNativeModules(c, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}
	if len(modules) > 0 {
		if err := generateNative(c); err != nil {
			return err
		}
	}
	// The accessors come first: the app's Go code calls them.
	if err := generateI18n(c); err != nil {
		return err
	}
	if c.I18n != nil {
		if dirs := compiledDirs(c); dirs != nil {
			checkCatalogImported(c, dirs)
		}
	}
	return nil
}

func dirArg(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return "."
}
