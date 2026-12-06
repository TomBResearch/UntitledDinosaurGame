package main

import (
	"os"
	"strings"
	"testing"
)

// Dev roles (staff tools for dev tickets) and dev commands are for dev worlds only: the production
// stack must never turn them on (docs/architecture/world-server.md, "Staff actions").
func TestProductionNeverHasDevCommands(t *testing.T) {
	b, err := os.ReadFile("../../../infra/production/docker-compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "-dev-commands") {
		t.Fatal("infra/production/docker-compose.yml turns on -dev-commands")
	}
}
