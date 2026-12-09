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
| GET | `/projects/:id/transactions` | Lists project transactions with `page` (minimum 1) and `limit` (1-100) query parameters (defaults: page 1, limit 20). Returns `items`, `page`, `limit`, and `total`. |

Transaction responses include `has_file` so clients can show attachment actions without exposing the server-side storage key.

Attachments accept PDF, JPG, PNG, DOCX, and XLSX. The API enforces a maximum file payload of exactly 10,000,000 bytes (decimal 10 MB). Files are stored outside the database under `UPLOAD_DIR` and referenced by a generated relative key in `transactions.file_link`.

Docker Compose mounts `UPLOAD_HOST_DIR` (default `./uploads`) at `/data/uploads`. For deployment, set `UPLOAD_HOST_DIR` to a persistent host directory such as `/var/app-data/uploads`, ensure the backend container can write to it, and include that directory alongside the PostgreSQL dump in backups. Do not expose the upload directory through a static web server; file access must go through the authenticated API. Because filesystem and database commits cannot be atomic, periodically reconcile old files against `transactions.file_link` and remove only unreferenced files older than an appropriate grace period.

## AI Document Extraction

Reads money lines from **any document that contains a budget or spending section** (RAB, proposal, LPJ, laporan, kontrak, invoice, struk, nota, kwitansi) using OpenAI (`gpt-6-luna` by default). The AI first locates the relevant tables, skips narrative and income sections, and avoids double counting summary + detail tables. A person reviews the result, then confirms it: **budget lines become `planned` transactions and expense lines become `realized` transactions** (direction `out`).

Accepted files: PDF (including scans), JPG, PNG, WEBP, DOCX, XLSX, CSV, TXT. Files are sent to the AI as-is, so no document-parsing libraries are needed. HEIC photos are rejected (convert to JPG). Set `OPENAI_API_KEY` in `.env` (see `.env.example`); never commit the key.

| Method | Endpoint | Description |
|---|---|---|
| POST | `/projects/:id/budget-extractions` | Upload a document (`multipart/form-data`, field `file`) to read **planned costs**. Returns `202` with `extraction_id`. |
| POST | `/projects/:id/expense-extractions` | Same, but reads **actual spending**. |
| GET | `/extractions/:id` | Poll every 2-3 s until `status` is `done` or `failed`. |
| POST | `/extractions/:id/confirm` | Save reviewed lines as transactions: `{"date":"2026-11-30","lines":[{"description":"Sewa venue","amount":15000000,"date":"2026-12-01"}]}`. `date` fields are optional (line date → request date → document date → today). Returns `201` with `transactions`. |
| DELETE | `/extractions/:id` | Discard a draft. |

A finished extraction (`status: "done"`) contains `lines` (`description`, `source_text`, `section`, `line_type` = `item`/`discount`/`tax`/`fee`, `qty`, `unit`, `unit_price`, `amount`), `sum_of_lines`, `document_total`, `document_date`, `source_sections`, `unreadable_lines`, and `problems`: checks done in code (lines not adding up to the document total, qty × unit price mismatches, unreadable lines, nothing found), with messages in Indonesian for end users. Discount lines are negative; merge them into the item amounts before confirming, because transactions need a positive amount. On failure, `status` is `failed` with `error_code` (`no_text_extracted`, `unsupported_content`, `ai_unavailable`, `ai_invalid_output`, `timeout`) and `message`. Drafts are kept in memory for 24 hours and are lost on restart.

Route registration is implemented in `routes.go`.
