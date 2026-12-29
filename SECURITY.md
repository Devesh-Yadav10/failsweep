# Security

## Reporting a problem

Please report security problems in private, with "Report a vulnerability" on the
Security page of this repository. Do not open a public issue. You will get an
answer within a week.

## What failsweep does to keep you safe

- It only connects to a database on your own computer, unless you allow another
  host by name.
- It only listens on 127.0.0.1, on a free port, while it runs.
- It never shows the address of your database with its password.
- Reports contain statements without their values. The folder `.failsweep` also
  keeps what your tests printed, and is kept out of Git. The Markdown summary
  leaves that part out.
- It sends nothing to anyone: no statistics, no update checks.

failsweep runs the command that you give it, or the one in `failsweep.json`. As
with a Makefile, look at that file before you run it in a project you do not
trust.

Use a test database. failsweep breaks connections on purpose.
