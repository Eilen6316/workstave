// A standalone WASI test module, built only for the opt-in sandbox test.
package main

import (
	"fmt"
	"io"
	"os"
)

func main() {
	input, err := io.ReadAll(os.Stdin)
	if err != nil {
		panic(err)
	}
	if len(os.Environ()) != 0 {
		panic("unexpected environment")
	}
	if _, err := os.Open("/etc/passwd"); err == nil {
		panic("host file visible")
	}
	switch string(input) {
	case "loop":
		for {
		}
	case "large":
		fmt.Print(string(make([]byte, 8192)))
	default:
		fmt.Printf("checked %s", input)
	}
}
