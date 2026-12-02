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
 
Migrations live in `internal/database/migrations/`. The `make migrate` target applies them to the local database URL in the Makefile. For VPS deployment, use the Compose migration service described below.
 
| Command | Description |
| :--- | :--- |
| `make migrate` | Run all new migrations |
| `make migrate-down` | Revert the last migration step |
| `make migrate-new` | Create a new migration (prompts for a name) |
| `make migrate-reset` | Drop the database and re-run all migrations |
 
`make migrate-reset` deletes all data. Use it only on local development databases.

## Deploying to a VPS (Ubuntu + Docker Compose)

The Compose setup runs the API, PostgreSQL, and Caddy together. Caddy obtains and renews HTTPS certificates for `api.dyvafintrack.my.id` and proxies requests to the API. PostgreSQL is reachable only from the Compose network; the API port is bound to localhost, while Caddy handles public traffic on ports 80 and 443. PostgreSQL data, uploaded attachments, and Caddy certificates/configuration persist in Docker volumes or `UPLOAD_HOST_DIR`.

### Point the domain to your VPS

This setup uses `api.dyvafintrack.my.id` for the backend API, leaving `dyvafintrack.my.id` available for a frontend.

1. In the DNS control panel for your domain, add an **A** record with host/name `api` and value equal to your VPS public IPv4 address. Do not add an AAAA record unless IPv6 is configured on the VPS and allowed through its firewall.
2. Wait for the record to resolve to the VPS. You can check with `dig +short api.dyvafintrack.my.id` from a machine with `dig` installed.
3. Allow inbound TCP ports 80 and 443 through both the VPS firewall and your hosting provider's firewall/security group. Caddy needs these ports to obtain and renew its HTTPS certificate. Keep port 8080 closed to the public.

If your DNS provider offers a proxy/CDN toggle, use DNS-only mode for the initial Caddy certificate setup.

If you prefer the API on the root domain instead, change the hostname in `Caddyfile` and point the root (`@`) DNS record at the VPS.

### Deploy

1. Connect to the VPS over SSH and check that Docker Compose is available:

   ```sh
   docker compose version
   ```

   If Docker is not installed, install Docker Engine and its Compose plugin using Docker's official Ubuntu instructions. Keep SSH allowed in your VPS firewall before enabling or changing firewall rules.

2. Install Git if needed, then clone the repository. For a private repository, use the SSH clone URL with a configured deploy key, or configure HTTPS credentials securely; do not put a GitHub token in the clone URL.

   ```sh
   sudo apt update
   sudo apt install -y git
   sudo mkdir -p /opt/dyva-fin-be
   sudo chown "$USER":"$USER" /opt/dyva-fin-be
   git clone https://github.com/Celxd/dyva-fin-be.git /opt/dyva-fin-be
   cd /opt/dyva-fin-be
   ```

3. Create a private environment file and persistent upload directory:

   ```sh
   cp .env.example .env
   chmod 600 .env
   sudo mkdir -p /var/lib/dyva-fin-be/uploads
   ```

   Edit `.env` and replace `DB_PASSWORD` and `JWT_SECRET` with different, randomly generated values. For example, generate each value with `openssl rand -hex 32` and paste it into the file; do not commit `.env` or share its contents. Keep `UPLOAD_HOST_DIR=/var/lib/dyva-fin-be/uploads`. If a browser frontend is hosted elsewhere, set `CORS_ALLOWED_ORIGINS` to that frontend's exact origin.

4. Allow SSH and the public web ports through the VPS firewall and any provider firewall. Keep ports 5432 and 8080 closed to the public; the API and database are not directly exposed.

   ```sh
   sudo ufw allow OpenSSH
   sudo ufw allow 80/tcp
   sudo ufw allow 443/tcp
   sudo ufw allow 443/udp
   sudo ufw enable
   ```

   If SSH uses a non-standard port, allow that port before enabling the firewall.

5. Validate the Compose configuration, start PostgreSQL, apply migrations, then build and start the API:

   ```sh
   docker compose config -q
   docker compose up -d postgres
   docker compose --profile tools run --rm migrate
   docker compose up -d --build app caddy
   docker compose ps
   ```

   The migration command uses the migration files bundled in the repository. Run it before starting the API on the first deploy and after pulling changes that add migrations. Caddy will request a certificate automatically once DNS resolves correctly and ports 80/443 are reachable.

6. Check the API through HTTPS:

   ```sh
   curl https://api.dyvafintrack.my.id/api/v1/health
   ```

   A healthy response reports the API and database as up. If the frontend is hosted on the root domain, set `CORS_ALLOWED_ORIGINS=https://dyvafintrack.my.id` in `.env`; use the frontend's exact origin (scheme and hostname, without a path or trailing slash).

### Update and back up

To deploy a code update, SSH into the VPS and run:

```sh
cd /opt/dyva-fin-be
git pull
docker compose --profile tools run --rm migrate
docker compose up -d --build app caddy
docker compose ps
```

Back up both PostgreSQL and `/var/lib/dyva-fin-be/uploads` regularly, and store copies off the VPS. For example, create a database dump from the PostgreSQL container with:

```sh
docker compose exec -T postgres sh -c 'pg_dump -U "$POSTGRES_USER" "$POSTGRES_DB"' > "$HOME/dyva-fin-db-$(date +%F).sql"
```

Copy the upload directory into the same backup set. `docker compose down` preserves the database volume; **do not** use `docker compose down -v` unless you intend to delete the database data.



# All paths below use `/api/v1`. Endpoints marked **Public** do not require authentication; others require a Bearer JWT.

## System

| Method | Endpoint | Description |
|---|---|---|
| GET | `/health` | Checks API and database health. Returns HTTP 200 when healthy, or 503 when unavailable/down. |

## Authentication

| Method | Endpoint | Description |
|---|---|---|
| POST | `/register` | Creates a user account using name, email, and password. Returns an authentication response. |
| POST | `/login` | Authenticates a user and returns their authentication token and user details. |
| POST | `/logout` | Logs out the authenticated user and invalidates their session/token usage. |

## Categories

| Method | Endpoint | Description |
|---|---|---|
| GET | `/categories` | Lists categories with pagination. Supports `page`, `limit`, `q`, and `active=true|false`. |
| GET | `/categories/:id` | Retrieves a category by UUID. |
| POST | `/categories` | Creates a budget category. |
| PATCH | `/categories/:id` | Updates a category's name or active status. |

## Vendors

| Method | Endpoint | Description |
|---|---|---|
| GET | `/vendors` | Lists vendors with pagination and optional `q` text search. |
| GET | `/vendors/:id` | Retrieves a vendor by UUID. |
| POST | `/vendors` | Creates a vendor with name, contact, bank account, and notes. |
| PATCH | `/vendors/:id` | Updates vendor information. |
| DELETE | `/vendors/:id` | Deletes a vendor. |

## Clients

| Method | Endpoint | Description |
|---|---|---|
| GET | `/clients` | Lists clients with pagination and optional `q` text search. |
| GET | `/clients/:id` | Retrieves a client by UUID. |
| POST | `/clients` | Creates a client with name and contact information. |
| PATCH | `/clients/:id` | Updates a client's information. |
| DELETE | `/clients/:id` | Deletes a client. |

## Projects

| Method | Endpoint | Description |
|---|---|---|
| GET | `/projects` | Lists projects with pagination. Supports `client_id`, `status`, and `q` filters. |
| GET | `/projects/:id` | Retrieves one project and its details. |
| POST | `/projects` | Creates a project with a required name; description and client, code, status, contract amount, and dates are optional. |
| PATCH | `/projects/:id` | Updates project details such as client, status, amount, and dates. |
| DELETE | `/projects/:id` | Deletes a project. |

## Transactions

| Method | Endpoint | Description |
|---|---|---|
| POST | `/transaction` | Creates a transaction with `project_id`, `direction`, `stage`, `date` (`YYYY-MM-DD`), `description`, and `amount`. |
| GET | `/transaction/:id` | Retrieves a transaction by UUID. |
| PATCH | `/transaction/:id` | Updates any subset of `direction`, `stage`, `date` (`YYYY-MM-DD`), `description`, and `amount`. |
| DELETE | `/transaction/:id` | Deletes a transaction. |
| PUT | `/transaction/:id/file` | Uploads or replaces the transaction's one supporting file (`multipart/form-data`, field `file`; maximum 10,000,000 bytes). |
| GET | `/transaction/:id/file` | Views a PDF/image inline or downloads an Office document. |
| DELETE | `/transaction/:id/file` | Deletes the transaction's supporting file. |
| GET | `/projects/:id/transactions` | Lists transactions belonging to a project. |

Transaction responses include `has_file` so clients can show attachment actions without exposing the server-side storage key.

Attachments accept PDF, JPG, PNG, DOCX, and XLSX. The API enforces a maximum file payload of exactly 10,000,000 bytes (decimal 10 MB). Files are stored outside the database under `UPLOAD_DIR` and referenced by a generated relative key in `transactions.file_link`.

Docker Compose mounts `UPLOAD_HOST_DIR` (default `./uploads`) at `/data/uploads`. For deployment, set `UPLOAD_HOST_DIR` to a persistent host directory such as `/var/app-data/uploads`, ensure the backend container can write to it, and include that directory alongside the PostgreSQL dump in backups. Do not expose the upload directory through a static web server; file access must go through the authenticated API. Because filesystem and database commits cannot be atomic, periodically reconcile old files against `transactions.file_link` and remove only unreferenced files older than an appropriate grace period.

## Termins

A termin represents a project payment milestone or installment.

| Method | Endpoint | Description |
|---|---|---|
| GET | `/projects/:id/termins` | Lists all termins belonging to a project. |
| POST | `/projects/:id/termins` | Creates a termin for a project. |
| GET | `/termins/:id` | Retrieves a specific termin. |
| PATCH | `/termins/:id` | Updates a termin or cancels it using `is_cancelled`. |

## Project Budgets

| Method | Endpoint | Description |
|---|---|---|
| GET | `/projects/:id/budgets` | Lists budget lines and usage totals for a project. |
| POST | `/projects/:id/budgets` | Adds a category budget amount to a project. |
| PATCH | `/projects/:id/budgets/:budgetId` | Updates a project's budget-line amount. |
| DELETE | `/projects/:id/budgets/:budgetId` | Deletes a project budget line. |

## Budget Extraction

These endpoints let users upload financial documents and convert them into temporary budget drafts.

| Method | Endpoint | Description |
|---|---|---|
| POST | `/projects/:id/budget-extractions` | Uploads a CSV, DOCX, or XLSX file and starts extraction. Returns an extraction/draft ID. |
| GET | `/budget-extractions/:id` | Retrieves an extraction draft and the extracted budget lines. |
| POST | `/budget-extractions/:id/confirm` | Confirms and saves extracted budget lines as real project budgets. |
| DELETE | `/budget-extractions/:id` | Deletes an extraction draft. |

Uploaded files are limited to the configured maximum size. The route code is in `extraction_handler.go`.

## Dashboard

| Method | Endpoint | Description |
|---|---|---|
| GET | `/dashboard/summary` | Returns overall dashboard totals and status counts, optionally filtered by client or project status. |
| GET | `/dashboard/projects` | Lists project usage summaries with pagination, filtering, and sorting. |
| GET | `/projects/:id/budget-summary` | Returns detailed budget usage and status information for one project. |

Available dashboard project sorting values include `percentage_desc`, `percentage_asc`, `name`, and `budget_desc`.

## Budget Warnings

| Method | Endpoint | Description |
|---|---|---|
| GET | `/warnings` | Lists budget lines that cross configured warning levels, with pagination. |
| GET | `/warnings/summary` | Returns warning totals grouped by warning level. |
| GET | `/warnings/thresholds` | Returns the configured `aman`, `waspada`, `kritis`, and `melebihi` thresholds. |

Warnings support `project_id`, `category_id`, `project_status`, and repeated/comma-separated `level` filters.

## Reports

| Method | Endpoint | Description |
|---|---|---|
| GET | `/projects/:id/report?format=pdf&include_transactions=true` | Downloads a project report as PDF or DOCX. |

`format` defaults to `pdf`; `include_transactions` is optional and defaults to `false`.

Route registration is implemented in `routes.go`.