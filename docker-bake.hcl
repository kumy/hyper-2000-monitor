group "default" {
  targets = ["hyper2000-monitor"]
}

target "hyper2000-monitor" {
  context    = "."
  dockerfile = "Dockerfile"
  tags       = ["hyper2000-monitor:latest"]
  platforms  = ["linux/amd64"]
}
