package main

func runGenerate(args []string) error {
	fs := newFlags("generate", "[dir]", "Generates the Go accessors of the app's catalogs.")
	if err := fs.Parse(args); err != nil {
		return err
	}
	c, err := loadConfig(dirArg(fs.Args()))
	if err != nil {
		return err
	}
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
