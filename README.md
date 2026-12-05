# Chirpy

Chirpy is a small Twitter-like HTTP API written in Go, built as a practice project. Users can register, log in, and post short messages called "chirps". Data is stored in PostgreSQL.

## Features

- User registration, login, and account updates
- Password hashing with Argon2id
- JWT access tokens (1 hour) and revocable refresh tokens (60 days)
- Create, read, and delete chirps, with a 140-byte limit and a simple profanity filter
- Filter chirps by author and sort them by creation date
- "Chirpy Red" user upgrades through an API-key-protected webhook
- Health check, visit metrics, and a development-only reset endpoint

## Tech stack

- Go (standard library `net/http` for routing)
- PostgreSQL
- [sqlc](https://sqlc.dev/) for type-safe query code
- [goose](https://github.com/pressly/goose) for database migrations

## Getting started

### Prerequisites

- Go 1.27.3 or newer
- PostgreSQL
- goose: `go install github.com/pressly/goose/v3/cmd/goose@latest`
- sqlc (only needed if you change the SQL files)

### Setup

1. Clone the repository:

   ```bash
   git clone https://github.com/encode7419/chirpy.git
   cd chirpy
   ```

2. Create the database:

   ```bash
   createdb chirpy
   ```

3. Create a `.env` file in the project root:

   ```env
   DB_URL="postgres://USER:PASSWORD@localhost:5432/chirpy?sslmode=disable"
   PLATFORM="dev"
   JWT_SECRET="a-long-random-string"
   POLKA_KEY="your-webhook-api-key"
   ```

   | Variable     | Description                                         |
   |--------------|-----------------------------------------------------|
   | `DB_URL`     | PostgreSQL connection string (required)             |
   | `PLATFORM`   | Set to `dev` to enable `POST /admin/reset`          |
   | `JWT_SECRET` | Secret used to sign access tokens                   |
   | `POLKA_KEY`  | API key expected from the payment webhook           |

   You can generate a secret with `openssl rand -base64 64`.

4. Run the migrations:

   ```bash
   goose -dir sql/schema postgres "postgres://USER:PASSWORD@localhost:5432/chirpy" up
   ```

5. Start the server:

   ```bash
   go run .
   ```

   The server listens on `http://localhost:8080`.

## API reference

### Authentication

| Header                          | Used by                                    |
|---------------------------------|--------------------------------------------|
| `Authorization: Bearer <token>` | Endpoints that need an access or refresh token |
| `Authorization: ApiKey <key>`   | The webhook endpoint                       |

Errors are generally returned as JSON:

```json
{ "error": "Chirp is too long" }
```

### Users and sessions

| Method | Path           | Auth          | Description                          | Success |
|--------|----------------|---------------|--------------------------------------|---------|
| POST   | `/api/users`   | None          | Register a user                      | 201     |
| PUT    | `/api/users`   | Access token  | Update your email and password       | 200     |
| POST   | `/api/login`   | None          | Log in and receive both tokens       | 200     |
| POST   | `/api/refresh` | Refresh token | Get a new access token               | 200     |
| POST   | `/api/revoke`  | Refresh token | Revoke a refresh token               | 204     |

Registration, login, and updates all take the same body. Updates require both fields.

```json
{ "email": "user@example.com", "password": "your-password" }
```

Login response:

```json
{
  "id": "uuid",
  "created_at": "timestamp",
  "updated_at": "timestamp",
  "email": "user@example.com",
  "is_chirpy_red": false,
  "token": "access-token",
  "refresh_token": "refresh-token"
}
```

### Chirps

| Method | Path                    | Auth         | Description               | Success |
|--------|-------------------------|--------------|---------------------------|---------|
| POST   | `/api/chirps`           | Access token | Create a chirp            | 201     |
| GET    | `/api/chirps`           | None         | List chirps               | 200     |
| GET    | `/api/chirps/{chirpID}` | None         | Get a single chirp        | 200     |
| DELETE | `/api/chirps/{chirpID}` | Access token | Delete one of your chirps | 204     |

Create a chirp with:

```json
{ "body": "Hello, Chirpy!" }
```

The words `kerfuffle`, `sharbert`, and `fornax` are replaced with `****`.

Optional query parameters for `GET /api/chirps`:

| Parameter   | Description                                  |
|-------------|----------------------------------------------|
| `author_id` | Only return chirps from this user            |
| `sort`      | `asc` (default, oldest first) or `desc`      |

### Webhooks

| Method | Path                  | Auth    | Description                  | Success |
|--------|-----------------------|---------|------------------------------|---------|
| POST   | `/api/polka/webhooks` | API key | Upgrade a user to Chirpy Red | 204     |

```json
{ "event": "user.upgraded", "data": { "user_id": "uuid" } }
```

Other event types are ignored with a 204 response.

### Admin and static files

| Method | Path             | Description                                        |
|--------|------------------|----------------------------------------------------|
| GET    | `/api/healthz`   | Health check, returns `OK`                         |
| GET    | `/admin/metrics` | Page showing the number of visits to `/app/`       |
| POST   | `/admin/reset`   | Delete all users and reset the counter (`dev` only) |
| GET    | `/app/`          | Welcome page                                       |
| GET    | `/assets/`       | Static assets                                      |

## Example usage

```bash
# Register
curl -X POST http://localhost:8080/api/users \
  -d '{"email":"user@example.com","password":"your-password"}'

# Log in
curl -X POST http://localhost:8080/api/login \
  -d '{"email":"user@example.com","password":"your-password"}'

# Post a chirp, using the token from the login response
curl -X POST http://localhost:8080/api/chirps \
  -H "Authorization: Bearer <token>" \
  -d '{"body":"Hello, Chirpy!"}'

# List chirps, newest first
curl "http://localhost:8080/api/chirps?sort=desc"
```

## Project structure

```
.
├── main.go            # Server setup, routes, and handlers
├── public/            # Files served to clients
│   ├── index.html     # Welcome page
│   └── assets/        # Static files
├── internal/
│   ├── auth/          # Passwords, JWTs, tokens, API keys (with tests)
│   └── database/      # Code generated by sqlc
├── sql/
│   ├── schema/        # goose migrations
│   └── queries/       # sqlc queries
└── sqlc.yaml
```

## Development

Run the tests:

```bash
go test ./...
```

Regenerate the database code after editing anything in `sql/`:

```bash
sqlc generate
```
