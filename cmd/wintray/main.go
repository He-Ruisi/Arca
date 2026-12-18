package main

import (
	"os"

	"arca/internal/app"
)

func main() {
	os.Exit(app.Run(os.Args[1:]))
}
