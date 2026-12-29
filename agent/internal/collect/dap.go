package collect

import "fireproxy/pkg/inventory"

func parseDAP(raw string) *inventory.DAP { return inventory.ParseDAP([]byte(raw)) }
