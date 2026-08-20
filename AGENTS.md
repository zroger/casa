# AGENTS.md

Go CLI built with Cobra. See README.md for usage.

## Conventions

- Standard library `log/slog`, backed by `charm.land/log/v2`. Don't use `fmt.Println` for
  logging; use `slog`.
- `just check` before considering work done (fmt, lint, test).
- Idiomatic, conventional Go. No cleverness.
