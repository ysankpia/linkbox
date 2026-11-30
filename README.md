# Linkbox

A small bookmark manager in Go. One binary serves a JSON API and a no-build web UI, and keeps everything in a local SQLite file.

![Linkbox screenshot](docs/screenshot.png)

## Features

- Add, browse, search, filter, and delete bookmarks
- One optional tag per link, lowercased on save
- Search across titles and URLs, newest first
- HTML, CSS, and JavaScript embedded in the binary with `go:embed`
- SQLite storage with WAL, no external services
- Tests run against a real database, including the HTTP layer

## Quick start

```sh
go run ./cmd/linkbox
```

Open <http://localhost:8080>. The database file is created at `linkbox.db` in the working directory.

## Configuration

| Variable  | Default      | Purpose                |
| --------- | ------------ | ---------------------- |
| `ADDR`    | `:8080`      | HTTP listen address    |
| `DB_PATH` | `linkbox.db` | SQLite database file   |

`linkbox -version` prints the build version. Release binaries set it with `-ldflags "-X main.version=..."`.

## API

| Method   | Path                              | Result                                                      |
| -------- | --------------------------------- | ----------------------------------------------------------- |
| `GET`    | `/healthz`                        | `{"status":"ok"}`, or 503 when the database does not answer |
| `GET`    | `/api/links?q=&tag=&limit=&offset=` | Page of links, newest first                               |
| `POST`   | `/api/links`                      | 201 with the created link                                   |
| `GET`    | `/api/links/{id}`                 | The link, or 404                                            |
| `DELETE` | `/api/links/{id}`                 | 204, or 404                                                 |
| `GET`    | `/`                               | The web UI                                                  |
| `GET`    | `/static/*`                       | `app.js` and `styles.css`                                   |

List responses look like `{"items":[],"total":0,"limit":50,"offset":0}`. `limit` defaults to 50 and is capped at 200, `offset` defaults to 0, `q` matches titles and URLs with `LIKE`, and `tag` matches exactly.

A link needs an `http` or `https` URL of at most 2048 characters and a title of at most 200 characters. Its tag is optional, lowercased, and at most 40 characters. Unknown JSON fields are rejected and request bodies are capped at 1 MB.

Errors from a handler use `{"error":"message"}`. Router-generated 404 and 405 responses use Go's plain-text bodies.

```sh
curl -X POST localhost:8080/api/links \
  -H 'Content-Type: application/json' \
  -d '{"url":"https://go.dev","title":"The Go programming language","tag":"go"}'
```

## Development

```sh
make check   # gofmt check, go vet, go test -race, go build
make smoke   # build, start the real binary, exercise the HTTP API
make run     # go run ./cmd/linkbox
```

Other targets are `make build`, `make test`, `make fmt`, and `make vet`.

## CI/CD

`.github/workflows/ci.yml` runs on every push to `main` and on every pull request. It checks formatting with `gofmt`, runs `go vet`, runs the tests with the race detector, and builds all packages.

`.github/workflows/release.yml` runs on `v*` tags. It cross-compiles static binaries for Linux and macOS on amd64 and arm64, uploads the tarballs as workflow artifacts, and publishes a GitHub release with generated notes.

## Project layout

```text
cmd/linkbox/        entry point, configuration, graceful shutdown
internal/link/      Link model, validation, SQLite store
internal/httpapi/   routes, request parsing, JSON responses
web/                embedded index.html, app.js, styles.css
```

## License

MIT. See [LICENSE](LICENSE).
