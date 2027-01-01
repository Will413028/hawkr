env "dev" {
  src = "file://schema.sql"
  migration {
    dir = "file://migrations"
  }
}
