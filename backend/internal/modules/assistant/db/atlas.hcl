env "dev" {
  src = "file://schema.sql"
  dev = "docker://postgres/18-alpine/dev"
  migration {
    dir = "file://migrations"
  }
}
