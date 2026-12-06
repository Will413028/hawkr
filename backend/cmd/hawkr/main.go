package main

import (
	"os"

	"github.com/Will413028/hawkr/backend/internal/app"
)

func main() {
	if code := app.RunMain(); code != 0 {
		os.Exit(code)
	}
}
