# EnvCrypt Server

The backend service for EnvCrypt, a secure, end-to-end encrypted environment variable management system. This server acts as a blind storage and coordination layer, enforcing access control and storing encrypted blobs without ever having access to the raw secrets or encryption keys.

## Features

-   **Zero-Knowledge Architecture**: The server never sees plaintext secrets. It only stores encrypted data.
-   **Granular Access Control**: Manages user roles (Admin/Member) and project permissions.
-   **Service Role Management**: Supports machine identities (CI/CD) with delegated access.
-   **RESTful API**: Provides endpoints for user management, project coordination, and blob storage.
-   **Database**: Uses PostgreSQL for robust data persistence, or SQLite for a single file setup.

## Architecture

The server handles:
1.  **User Identity**: Storing public keys and encrypted private key backups.
2.  **Project Metadata**: Tracking project ownership and membership.
3.  **Key Exchange**: Facilitating the exchange of wrapped project keys between users.
4.  **Blob Storage**: Storing immutable versions of encrypted environment variables.

## Getting Started

### Prerequisites

-   Go 1.24+
-   [sqlc](https://sqlc.dev) and [goose](https://github.com/pressly/goose)
-   PostgreSQL (optional, SQLite is the local default)
-   Docker (optional, for containerized deployment)

### Configuration

The server is configured via environment variables or a `.env` file. Copy `.env.example` to get started:

| Variable | Default | Description |
| --- | --- | --- |
| `ADDR` | `:8080` | Address to listen on |
| `ENV` | `production` | Any other value adds internal error details to API responses |
| `DATABASE_DRIVER` | `postgres` | `postgres` or `sqlite` |
| `DATABASE_URL` | required | Connection string for the database |

### Running Locally

```bash
cp .env.example .env

# Generate the database package
sqlc generate

# Run the migrations
goose up

# Run the server
go run ./cmd

# Run the tests
go test ./...
```

### Docker Deployment

The image is built from the generated `database` package, so run `sqlc generate` first.

```bash
sqlc generate

# SQLite
docker compose -f docker-compose.sqlite.yaml up --build

# PostgreSQL
docker compose -f docker-compose.postgres.yaml up --build
```

The API is then available on port `8081`. Put it behind a TLS proxy before exposing it.


## Contributing

1.  Fork the repository
2.  Create your feature branch (`git checkout -b feature/amazing-feature`)
3.  Commit your changes (`git commit -m 'Add some amazing feature'`)
4.  Push to the branch (`git push origin feature/amazing-feature`)
5.  Open a Pull Request
