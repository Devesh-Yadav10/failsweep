# failsweep

**Find out what your program does when its database fails, before your users do.**

Your tests check that everything works when nothing goes wrong. failsweep runs
those same tests again and again, and each time it makes **one** Postgres call
fail. Then it tells you where your program saves something twice, loses data
without a word, crashes, or waits for ever.

- **No new tests and no change in your code.** It is a small proxy between your tests and your database.
- **Any language.** It understands the Postgres protocol, not your framework.
- **Every problem is confirmed** by a second run before you see it.
- **One file, no dependencies, nothing sent to anyone.**

## Example

This code tries again when the connection breaks. It looks careful, and its
test passes:

```go
err := s.charge(ctx, user, amount)
if err != nil && !isAnswer(err) { // no answer from the database, so try again
	err = s.charge(ctx, user, amount)
}
```

```
$ cd examples/go-shop
$ failsweep --test TestChargeBad --hangs 0

1. DUPLICATE WRITE  3adab4c9
   test     TestChargeBad
   failure  the database did the work, and the connection closed before the answer
   at       commit after insert into charges_bad (username, amount) values (?)
   result   2 rows were saved instead of 1 by: insert into charges_bad (username, amount) values (?)
   means    The database had saved the work, but the answer got lost. The program tried again and saved it a second time.
   fix      Make the second try harmless: send a unique key with the write (ON CONFLICT DO NOTHING), or look first whether it was saved.
   again    failsweep replay 3adab4c9

1 finding in 1 test, 4 failures tried in 3.6s.
  1 handled, 2 recovered
```

The payment was saved, only the answer got lost, and the customer paid twice.
`failsweep replay` shows it step by step:

```
  connection 3   begin                                                    BEGIN
  connection 3   insert into charges_bad (username, amount) values (?)    INSERT 0 1
  connection 3   commit                                                   COMMIT, but THE ANSWER WAS LOST
  connection 4   begin                                                    BEGIN
  connection 4   insert into charges_bad (username, amount) values (?)    INSERT 0 1
  connection 4   commit                                                   COMMIT
```

The code is in [examples/go-shop](examples/go-shop).

## Install

With Go 1.24 or newer:

```
go install github.com/OMD-123/failsweep@latest
```

Or download one file for Linux, macOS or Windows from the
[releases](https://github.com/OMD-123/failsweep/releases).

## Use

You need tests that use a Postgres database on your own computer. Put
`failsweep --` in front of the command that runs them:

```
failsweep -- npm test
failsweep -- pytest
failsweep -- go test ./...
```

failsweep finds the address of the database in `DATABASE_URL`, in similar
variables, or in your `.env` files. If it does not, tell it:

```
failsweep --db postgres://me:secret@localhost:5432/shop_test -- npm test
```

Every failure is one more run of your tests, so run one test at a time if you
can. This writes a `failsweep.json` that does so for Go, Vitest, Jest, pytest
and Cargo:

```
failsweep init
failsweep --dry-run     # shows what would be tried
failsweep
```

When it finds something:

```
failsweep replay 3adab4c9                                   # run it again and show every step
failsweep accept 3adab4c9 --reason "only a visitor counter" # it is fine, do not report it again
```

By default it stops after 10 minutes, with the most dangerous failures tried
first. `failsweep help` lists all flags, and [docs/settings.md](docs/settings.md)
explains the settings.

## What it finds

| Finding | What it means |
|---|---|
| duplicate write | The program tried again and saved the same thing twice |
| silent loss | Data was not saved, and nobody was told |
| crash | One failed call stopped the whole program |
| stuck | The program waits for ever |
| ignored error | A call failed, and the program went on as if nothing was wrong |
| hidden error | The program reported something else, such as "name already taken" |

A test that fails with a clear error is *not* a finding. That is what should
happen. [docs/how-it-works.md](docs/how-it-works.md) explains the failures and
how each finding is noticed.

## In CI

failsweep ends with exit code 1 when there are findings, and writes a summary
in GitHub Actions by itself:

```yaml
- run: go install github.com/OMD-123/failsweep@latest
- run: failsweep --budget 15m
  env:
    DATABASE_URL: postgres://postgres:postgres@localhost:5432/postgres
```

To start in an existing project, use `--fail-on serious` (duplicate writes, lost
data and crashes) or `--fail-on never`.

## Know its limits

- **It cannot know what you meant.** Some findings are on purpose. Look at the
  code before you change anything, and before you report a bug to someone else.
- **It only tries what your tests run.** It finds most in tests that use your
  program the way a user does.
- **Postgres only**, without encryption between the tests and the database.
- **Not for tests that start their own database**, for example with
  Testcontainers. Give those tests a database that is already running.
- **It takes time.** 100 failures with a test that takes 2 seconds are more than
  3 minutes.
- **Use a test database.** It breaks connections on purpose. It refuses any
  database that is not on your computer, unless you allow it by name.

## Tried on real projects

An early version ran on three open source web applications, two in Go and one in
TypeScript, without changing their code:

- It tried 864 failures. The programs dealt well with 843 of them (98%).
- 16 reports were left. They led to four real mistakes, such as a database error
  that is shown as "user already exists", and to a missing time limit for
  database calls in all three projects.
- 3 of the 16 were about errors that the authors ignore on purpose.

So do not expect a long list. Expect a few places that no other test shows you.

## Compared with other tools

[Toxiproxy](https://github.com/Shopify/toxiproxy) also breaks connections, for
any protocol. You choose each failure and write a test for it. failsweep knows
which statement it breaks, chooses the failures itself, and judges the result
without new tests. If you need slow networks, or something other than Postgres,
use Toxiproxy.

## Help

Bug reports are welcome, and false alarms count as bugs. See
[CONTRIBUTING.md](CONTRIBUTING.md). Please report security problems
[in private](SECURITY.md).

MIT licensed.
