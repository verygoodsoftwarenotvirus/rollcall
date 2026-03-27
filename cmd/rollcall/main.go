package main

import (
	"flag"
	"log"
	"os"

	"github.com/verygoodsoftwarenotvirus/rollcall"
)

func main() {
	configPath := flag.String("config", ".rollcall.yml", "path to config file")
	modulePath := flag.String("module", "", "module path override (default: auto-detect from go.mod)")
	verbose := flag.Bool("v", false, "verbose output")
	flag.Parse()

	fileConfig, err := rollcall.LoadConfig(*configPath)
	if err != nil {
		log.Fatal(err)
	}

	var configs []*rollcall.CheckConfig
	for i := range fileConfig.Checks {
		fc := &fileConfig.Checks[i]
		cc, convErr := fc.ToCheckConfig()
		if convErr != nil {
			log.Fatal(convErr)
		}
		configs = append(configs, cc)
	}

	modPath := *modulePath
	if modPath == "" {
		dir, dirErr := os.Getwd()
		if dirErr != nil {
			log.Fatal(dirErr)
		}
		modPath, err = rollcall.GetModulePath(dir)
		if err != nil {
			log.Fatal(err)
		}
	}

	checker := &rollcall.Checker{
		ModulePath: modPath,
		Verbose:    *verbose,
	}

	if runErr := checker.Run(configs); runErr != nil {
		log.Fatal(runErr)
	}
}
