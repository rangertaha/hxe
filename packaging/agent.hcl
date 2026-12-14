// Hxe server configuration for the hxe system service.

// Database and program state.
data = "/var/lib/hxe"

// Messaging (NATS) listener used by the CLI, the TUI and the MCP server.
// It listens on localhost only; set host = "0.0.0.0" together with
// username/password or token to allow remote clients.
server "hxe" {
  host    = "127.0.0.1"
  port    = 3143
  metrics = "127.0.0.1:9143" // Prometheus /metrics, "off" to disable
}

service "programs" {
  directory = "programs"

  // Programs keep running when the server stops or restarts, and the next
  // server reattaches to them. Set to true to stop them with the server.
  stop_on_exit = false

  // How often running programs' metrics are published on
  // hxe.<node>.program.<id>.metrics. "0" turns it off.
  metrics_interval = "5s"
}
