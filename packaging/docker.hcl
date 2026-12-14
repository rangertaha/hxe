// Hxe server configuration for the container image.

// Database and program state.
data = "/var/lib/hxe"

// Messaging (NATS) listener used by the CLI, the TUI and the MCP server.
// It listens on all interfaces in the container; publish the port only
// on 127.0.0.1, or set username/password or token.
server "hxe" {
  host    = "0.0.0.0"
  port    = 3143
  metrics = "0.0.0.0:9143" // Prometheus /metrics, "off" to disable
}

service "programs" {
  directory = "programs"

  // Programs end with the container, so stop them cleanly with the server.
  stop_on_exit = true

  // How often running programs' metrics are published on
  // hxe.<node>.program.<id>.metrics. "0" turns it off.
  metrics_interval = "5s"
}
