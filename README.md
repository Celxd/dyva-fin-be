# Project dyva-fin-be

Backend API for Dyva Fin, written in Go with Gin, PostgreSQL and sqlc.

## Getting Started

These instructions will get you a copy of the project up and running on your local machine for development and testing.

## Makefile Commands
 
Run `make help` to list all available commands.
 
### Development
 
| Command | Description |
| :--- | :--- |
| `make docker-up` | Build and start the full suite of containers |
| `make docker-down` | Shut down the containers |
| `make fmt` | Run `go fmt` on all Go packages |
| `make lint` | Run `golint` on all Go packages |
| `make version` | Display the version of the API server |
| `make clean` | Remove temporary files (`coverage.out`) |
 
### Testing
 
| Command | Description |
| :--- | :--- |
| `make test` | Run unit tests with the race detector and write coverage to `coverage.out` |
| `make test-cover` | Run the tests, then open the coverage report in your browser |
| `make coverage-check` | Check that the coverage is above the threshold defined in `Makefile` |
 
The database tests use `testcontainers-go`, so Docker must be running when you run `make test`.
 
### Database Migrations
 
Migrations live in `internal/database/migrations/` and run through the `migrate/migrate` Docker image against the database in `DB_URL` (defined at the top of the Makefile).
 
| Command | Description |
| :--- | :--- |
| `make migrate` | Run all new migrations |
| `make migrate-down` | Revert the last migration step |
| `make migrate-new` | Create a new migration (prompts for a name) |
| `make migrate-reset` | Drop the database and re-run all migrations |
 
`make migrate-reset` deletes all data. Use it only on local development databases.