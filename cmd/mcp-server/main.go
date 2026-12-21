// Command mcp-server will expose the Dream Social MCP server (Streamable HTTP) in Phase 4. It exists now so the
// deployment layout, Docker image and health checks are stable; it refuses to pretend to offer tools.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "mcp-server: not implemented yet (planned for Phase 4, see docs/MCP_SPECIFICATION.md)")
	os.Exit(2)
}
