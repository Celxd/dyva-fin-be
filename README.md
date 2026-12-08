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
## AI Document Extraction

Reads money lines from **any document that contains a budget or spending section** (RAB, proposal, LPJ, laporan, kontrak, invoice, struk, nota, kwitansi) using OpenAI (`gpt-6-luna` by default). The AI first locates the relevant tables, skips narrative and income sections, and avoids double counting summary + detail tables.

**Accepted files:** PDF (including scans), JPG, PNG, WEBP, DOCX, XLSX, CSV. PDFs and photos are sent to the AI as-is; DOCX/XLSX/CSV are converted to text first. HEIC photos are rejected (convert to JPG).

**Setup:** set `OPENAI_API_KEY` (and optionally the other `OPENAI_*` / `EXTRACTION_*` variables) in `.env`. See `.env.example`.

### Endpoints (all require `Authorization: Bearer <token>`)

| Method | Path | Description |
| :--- | :--- | :--- |
| `POST` | `/api/v1/projects/:id/budget-extractions` | Upload a document (`multipart/form-data`, field `file`) to read **planned costs**. Returns `202` with `extraction_id`. |
| `POST` | `/api/v1/projects/:id/expense-extractions` | Same, but reads **actual spending**. |
| `GET` | `/api/v1/extractions/:id` | Poll every 2-3 s until `status` is `done` or `failed`. |
| `POST` | `/api/v1/extractions/:id/confirm` | Save a **budget** extraction: `{"lines":[{"category_id":"…","budget_amount":1500000}]}`. Expense extractions cannot be confirmed yet (`409`). |
| `DELETE` | `/api/v1/extractions/:id` | Discard a draft. |

`/api/v1/budget-extractions/:id` still works as an alias of `/api/v1/extractions/:id`.

### Result (`status: "done"`)

```json
{
  "extraction_id": "…",
  "project_id": "…",
  "kind": "budget",
  "status": "done",
  "source_sections": ["Lampiran 2 - Rincian Anggaran (hal. 12)"],
  "lines": [
    {
      "line_no": 1,
      "source_text": "Sewa gedung 2 hari x Rp 7.500.000",
      "description": "Sewa gedung",
      "section": "Lampiran 2 - Rincian Anggaran (hal. 12)",
      "line_type": "item",
      "qty": 2, "unit": "hari", "unit_price": 7500000,
      "suggested_category_name": "Venue",
      "category_id": "…",
      "budget_amount": 15000000
    }
  ],
  "sum_of_lines": 15000000,
  "document_total": 15000000,
  "unreadable_lines": [],
  "problems": []
}
```

- `line_type`: `item`, `discount` (negative amount), `tax`, or `fee`.
- `budget_amount` is the line total in rupiah for both kinds (planned cost or actual spend).
- `category_id` is set when the AI picked one of the active categories; otherwise `null`.
- `problems` lists what a person should check before saving (lines not adding up to the document total, qty × unit price mismatches, unreadable lines, lines without a category, nothing found). Messages are in Indonesian for end users.
- On failure, `status` is `failed` with `error_code` (`no_text_extracted`, `unsupported_content`, `ai_unavailable`, `ai_invalid_output`, `timeout`) and `message`.
