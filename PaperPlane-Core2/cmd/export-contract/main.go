package main

import (
	"fmt"
	"os"
	"paperplane/core2/internal/contracts"
)

func main() {
	data, e := contracts.OpenAPI()
	if e == nil {
		if len(os.Args) == 2 {
			e = os.WriteFile(os.Args[1], data, 0644)
		} else if len(os.Args) == 1 {
			_, e = os.Stdout.Write(data)
		} else {
			e = fmt.Errorf("usage: export-contract [output-file]")
		}
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
