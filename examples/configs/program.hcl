# Example program configurations for HXE

program "web-server-001" {
  description = "Nginx web server"
  exec        = "nginx -g 'daemon off;'"
  pwd         = "/var/www"
  user        = "www-data"
  group       = "www-data"
  autostart   = true
  enabled     = true
  retries     = 3
}
