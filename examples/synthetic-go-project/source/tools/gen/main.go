// Command gen writes code from templates.
package main

import (
	"os"

	"example.com/kura/pkg/money"
	"example.com/kura/tools/gen/templates"
)

func main() { _ = templates.Write(os.Stdout, money.Yen(0)) }
