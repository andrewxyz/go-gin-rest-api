# go-gin-rest-api

A user CRUD REST API built with [Gin](https://github.com/gin-gonic/gin) and PostgreSQL.

## Endpoints

| Method | Path | Description |
|---|---|---|
| GET | `/users` | Get all users |
| GET | `/users/:id` | Get a single user |
| POST | `/users` | Create a new user |
| PUT | `/users/:id` | Update a user |
| DELETE | `/users/:id` | Delete a user |

## Project structure

Folders appear in the order a request travels through them, matching [Code flow](#code-flow).

```
.
├── cmd/rest_api/
│   └── main.go                  entry point: wires every layer
├── api/server/
│   ├── server.go                HTTP server, graceful shutdown
│   └── routes/
│       └── routes.go            maps paths to handlers
├── configs/
│   ├── config.go                env loader, CORS policy
│   └── dev.env                  local settings
├── internal/app/rest_api/
│   ├── handlers/
│   │   └── userHandler.go       binds JSON, validates, sets status codes
│   ├── services/
│   │   └── userService.go       business rules, error mapping
│   ├── repositories/
│   │   └── userRepository.go    SQL statements for users
│   ├── database/
│   │   ├── sqlClient.go         connection pool, startup ping
│   │   └── baseRepository.go    generic SelectSingle, SelectMultiple, Insert
│   ├── entities/
│   │   └── userEntity.go        database row shape
│   ├── models/
│   │   ├── error.go             ErrorResponse
│   │   └── dtos/
│   │       └── userDto.go       requests, responses, mapping
│   └── constants/
│       └── constants.go         env keys, header names
├── go.mod
└── README.md
```

By convention a Go package is named after its folder, and every package here follows it, so no import needs an alias. The one exception is `cmd/rest_api/` holding `package main`, which is how Go expects a binary's folder to be named.

## Setup

### 1. Database

Run this in your PostgreSQL database (`my_database` in the examples):

```sql
CREATE SCHEMA IF NOT EXISTS my_schema;

CREATE TABLE my_schema.users (
    id           SERIAL PRIMARY KEY,
    first_name   VARCHAR(50)  NOT NULL,
    last_name    VARCHAR(50)  NOT NULL,
    email        VARCHAR(254) NOT NULL UNIQUE,
    phone_number VARCHAR(30)  NOT NULL
);
```

If you run it as a user other than the application's user, transfer ownership:

```sql
ALTER SCHEMA my_schema OWNER TO my_username;
ALTER TABLE my_schema.users OWNER TO my_username;
```

### 2. Configuration

Set these in `configs/dev.env`:

```
# Server configuration
SERVER_ADDRESS=localhost:8080

# CORS configuration
CORS_ALLOWED_ORIGIN=http://localhost:3000

# Database driver and connection source
DB_DRIVER=postgres
DB_SOURCE=postgresql://my_username:my_password@localhost:5432/my_database?sslmode=disable&search_path=my_schema
```

- `search_path` selects the schema. Without it, PostgreSQL normally uses `public`.
- URL-encode special characters in the password. For example, `p@ss#1` becomes `p%40ss%231`.
- Do not commit real credentials.

### 3. Run

From the project root, because `configs/dev.env` is loaded by relative path:

```
go mod tidy
go run ./cmd/rest_api
```

Restart the application after changing `dev.env`.

## Testing with curl

`-i` shows the status code. Replace `1` with an existing user ID. The API responses do not include the ID, so look it up in the database.

### Git Bash, Linux, macOS

```bash
# Create
curl -i -X POST http://localhost:8080/users \
  -H "Content-Type: application/json" \
  -d '{"first_name":"John","last_name":"Smith","email":"john@example.com","phone_number":"08123456789"}'

# Get all
curl -i http://localhost:8080/users

# Get one
curl -i http://localhost:8080/users/1

# Update (all four fields are required)
curl -i -X PUT http://localhost:8080/users/1 \
  -H "Content-Type: application/json" \
  -d '{"first_name":"Johnny","last_name":"Smith","email":"johnny@example.com","phone_number":"08987654321"}'

# Delete
curl -i -X DELETE http://localhost:8080/users/1
```

### Windows PowerShell 5.1

Use `curl.exe`, because `curl` is an alias for `Invoke-WebRequest`. Quotes inside the JSON need backslashes.

```powershell
# Create
curl.exe -i -X POST http://localhost:8080/users -H "Content-Type: application/json" -d '{\"first_name\":\"John\",\"last_name\":\"Smith\",\"email\":\"john@example.com\",\"phone_number\":\"08123456789\"}'

# Get all
curl.exe -i http://localhost:8080/users

# Get one
curl.exe -i http://localhost:8080/users/1

# Update
curl.exe -i -X PUT http://localhost:8080/users/1 -H "Content-Type: application/json" -d '{\"first_name\":\"Johnny\",\"last_name\":\"Smith\",\"email\":\"johnny@example.com\",\"phone_number\":\"08987654321\"}'

# Delete
curl.exe -i -X DELETE http://localhost:8080/users/1
```

### Expected status codes

| Request | Success | Errors |
|---|---|---|
| POST `/users` | 201 | 400 invalid input or email in use, 500 |
| GET `/users` | 200 | 500 |
| GET `/users/:id` | 200 | 400 non-numeric ID, 404, 500 |
| PUT `/users/:id` | 204, empty body | 400 invalid ID or input, or email in use, 404, 500 |
| DELETE `/users/:id` | 200 | 400 non-numeric ID, 404, 500 |

## Code flow

Every request passes through:

```
client
  → Gin router (gin.Default: logger and recovery)
  → CORS middleware
  → route (routes.go)
  → handler → service → repository → BaseSQLRepository → PostgreSQL
```

`cmd/rest_api/main.go` wires the layers: database client → repository → service → handler → routes.

### GET `/users`

```
handler.GetAllUsers
└─ service.GetAllUsers
   ├─ repo.GetAllUsers
   │  └─ SelectMultiple(mapUsers)
   │     SQL: SELECT ... FROM users u
   │     ✗ query/scan error ──────────────► 500
   └─ response.MapUsersResponse ──────────► 200 {"users":[...]}
```

### GET `/users/:id`

```
handler.GetUser
├─ strconv.Atoi(id)       ✗ not a number ─► 400
└─ service.GetUser
   ├─ repo.FindById
   │  └─ SelectSingle(mapUser)
   │     SQL: SELECT ... WHERE u.id = $1
   │     ✗ no rows ───────────────────────► 404
   │     ✗ other error ───────────────────► 500
   └─ response.MapUserResponse ───────────► 200 {user}
```

### POST `/users`

```
handler.CreateUser
├─ ShouldBindJSON         ✗ invalid ──────► 400
└─ service.CreateUser
   ├─ checkIfEmailExists
   │  └─ repo.FindByEmail
   │     SQL: SELECT ... WHERE u.email = $1
   │     ✗ email found ───────────────────► 400
   │     ✗ database error ────────────────► 500
   ├─ request.ToUser
   ├─ repo.Create
   │  └─ Insert
   │     SQL: INSERT INTO users ... RETURNING id
   │     ✗ error ─────────────────────────► 500
   └─ response.FromUser ──────────────────► 201 {user + message}
```

### PUT `/users/:id`

```
handler.UpdateUser
├─ strconv.Atoi(id)       ✗ not a number ─► 400
├─ ShouldBindJSON         ✗ invalid ──────► 400
└─ service.UpdateUser
   ├─ repo.FindById       ✗ no rows ──────► 404
   │                      ✗ other error ──► 500
   ├─ email changed? → checkIfEmailExists
   │                      ✗ email found ──► 400
   │                      ✗ other error ──► 500
   ├─ request.ToUser, then set ID
   └─ repo.Update
      └─ ExecuteQuery
         SQL: UPDATE users SET ... WHERE id = $5
         ✗ error ─────────────────────────► 500
         ✓ ───────────────────────────────► 204 (empty body)
```

### DELETE `/users/:id`

```
handler.DeleteUser
├─ strconv.Atoi(id)       ✗ not a number ─► 400
└─ service.DeleteUser
   ├─ repo.FindById       ✗ no rows ──────► 404
   │                      ✗ other error ──► 500
   └─ repo.DeleteUser
      └─ ExecuteQuery
         SQL: DELETE FROM users WHERE id = $1
         ✗ error ─────────────────────────► 500
         ✓ ───────────────────────────────► 200 {"message":"User deleted"}
```

## Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| `could not import ... (no required module provides package ...)` | The package folder does not exist, or the import path is wrong | Imports must start with `github.com/andrewxyz/go-gin-rest-api/` and match the folder path |
| `dtos redeclared in this block` or `undefined: models` | A file's folder and package do not match the imports | Keep DTOs in `models/dtos/` and `ErrorResponse` in `models/` |
| `should be direct` warnings in `go.mod` | Imported modules are marked `// indirect` | Run `go mod tidy` |
| VS Code still shows fixed errors | Stale language server | Run **Go: Restart Language Server** |
| 500 on `/users`; PostgreSQL reports `relation "users" does not exist` | The table is missing, or is in a schema outside `search_path` | Create the table and check `search_path` |
| `permission denied` for the schema or table | The application's user lacks privileges | Transfer ownership as shown in [Database](#1-database) |

## Possible improvements

These are not implemented yet.

**Log database errors.** The service returns a generic 500 and discards the cause. Using `github.com/rs/zerolog/log`, add this to each internal error branch:

```go
log.Error().Err(err).Msg("get all users")
```

**Return `[]` instead of `null` for an empty user list.** In `GetAllUsers`:

```go
response := &dtos.GetAllUsersResponse{Users: []*dtos.UserResponse{}}
```

**Include the user ID in responses.** Add this field to `UserResponse` and set it in both mapping functions:

```go
ID int `json:"id"`
```
