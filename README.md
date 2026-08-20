# casa

A CLI built with [Cobra](https://github.com/spf13/cobra).

## Install

```
go install github.com/zroger/casa@latest
```

## Usage

```
casa --help
```

Global flags:

- `--verbose` - log at INFO level to stderr
- `--debug` - log at DEBUG level to stderr, with timestamps (defaults from the `DEBUG` env var)
- `--version` - print the build version

### Shell completion

```
# bash
source <(casa completion bash)

# zsh
casa completion zsh > "${fpath[1]}/_casa"

# fish
casa completion fish > ~/.config/fish/completions/casa.fish
```

Run `casa completion --help` for permanent installation instructions.

## Development

Requires [just](https://github.com/casey/just), [golangci-lint](https://golangci-lint.run), and [prek](https://prek.j178.dev).

```
just build   # build bin/casa
just test    # run tests
just lint    # run golangci-lint
just check   # fmt, lint, and test
just hooks   # install pre-commit hooks
```

## License

MIT, see [LICENSE](LICENSE).
