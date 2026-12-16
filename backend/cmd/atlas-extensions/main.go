package main

import (
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
)

func main() {
	fmt.Print(migrate.ExtensionsSQL())
}
