# Contributing

Thank you for helping. Small, focused changes are the easiest to review.

## Set up

You need Go 1.24 or newer. The tests need no database:

```
go test ./...
```

To try a change against a real Postgres, use the sample shops. Their tests all
pass, although the code has mistakes put in on purpose:

```
go build -o failsweep .
cd examples/go-shop
DATABASE_URL=postgres://postgres:postgres@localhost:5432/postgres ../../failsweep -- go test ./...
```

`sh examples/check.sh` runs both shops and compares the findings with the expected
ones. The same check runs for every pull request.

## Where things are

| Folder | What it does |
|---|---|
| `internal/sqltext` | Cuts SQL into statements, removes the values, tells reads from writes |
| `internal/pgwire` | Reads and writes messages of the Postgres protocol |
| `internal/pgproxy` | The proxy: records calls and makes one fail |
| `internal/sweep` | Plans the failures, runs the tests, judges the results |
| `internal/settings` | Finds the database, the settings and the kind of project |
| `internal/report` | Prints the results |
| `internal/fakepg` | A stand-in for Postgres, for the tests |

## Rules

- No dependencies outside Go's standard library in the main module.
- A false alarm is a bug. If you can, add the case to `TestJudge`.
- New behaviour comes with a test, and with a line in `CHANGELOG.md`.
- Write messages for people who have never heard of the Postgres protocol.
