# AGENTS.md

Go CLI built with Cobra. See README.md for usage.

Read [PHILOSOPHY.md](PHILOSOPHY.md) before proposing anything that changes what
Casa does. It's the ground truth for scope and behavior: what belongs in Casa,
what doesn't, and why. When a change looks easy but conflicts with a principle
there, the principle wins, or the doc changes first. Calls that the principles
don't settle on their own get recorded in [docs/decisions.md](docs/decisions.md).
This file is only about how to work in the repo.

## Conventions

- Standard library `log/slog`, backed by `charm.land/log/v2`. Don't use `fmt.Println` for
  logging; use `slog`.
- `just check` before considering work done (fmt, lint, test).
- Idiomatic, conventional Go. No cleverness.
- In prose, `Casa` is the project and `casa` is the executable. Lowercase only
  where the command itself is meant, as in "compose drives docker; casa drives
  compose".
