package main

import (
	"fmt"
	"os"

	"github.com/guttenbergovitz/gorklet/internal/config"
	"github.com/guttenbergovitz/gorklet/internal/policytest"
)

// runTestPolicy evaluates a declarative policy suite offline. It exits 0 when
// every case passes, 1 when a case fails or the files do not load, 2 on usage errors.
func runTestPolicy(args []string) int {
	if len(args) < 1 || len(args) > 2 {
		fmt.Fprintln(os.Stderr, "usage: gorklet test-policy <suite.toml> [config]")
		return 2
	}
	suite, err := policytest.Load(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "suite:", err)
		return 1
	}
	cfg, err := config.Load(configPath(argOr(args, 1)))
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		return 1
	}
	report := policytest.Run(cfg, suite)
	fmt.Print(report.String())
	if !report.AllPassed() {
		return 1
	}
	return 0
}
