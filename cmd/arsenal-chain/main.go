package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/Autumn-27/artex/arsenal/auto"
)

func main() {
	config := flag.String("config", "arsenal/auto/chain.json", "chain config path")
	flag.Parse()
	cfg, err := auto.Load(*config)
	if err != nil {
		fmt.Fprintln(os.Stderr, "load:", err)
		os.Exit(1)
	}
	if err := auto.Run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "run:", err)
		os.Exit(1)
	}
}
