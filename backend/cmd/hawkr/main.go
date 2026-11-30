// Command hawkr is the backend monolith's single binary. Subcommands select the runtime role:
//
//	serve        serves the HTTP API and forwards unmigrated routes to the gateway
//	worker       runs asynchronous River jobs
//	migrate      applies database migrations before serve and worker start
//	dev-token    creates a local development session without external identity providers
//	dev-seed     creates local development data
//	reannounce-exposures requeues store exposures that need to be announced
//	delegation-eligibility manages administrator delegation eligibility
//	admin-role   grants or revokes an administrator role with a required reason
//	admin-audit  inspects administrator audit records
//	social-recount recomputes all recalculable social counters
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
