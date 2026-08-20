# casa

Deploy compose stacks from your workstation to remote docker hosts. Compose
drives docker; casa drives compose.

Casa gathers up what a deployment needs (host, secrets, build source), hands it
to compose, and gets out of the way. The server stays a plain docker endpoint:
no agent, no server-side install, nothing living on the host outside docker
objects.

**Status:** early. The CLI is scaffolding at the moment and doesn't deploy
anything yet.

- [PHILOSOPHY.md](PHILOSOPHY.md) covers what Casa is for, who it's for, and the
  principles it's built on. Start there if you're deciding whether it fits how
  you work.
- [docs/FAQ.md](docs/FAQ.md) covers why not Kubernetes, Swarm, Ansible, or a
  management UI.

## Install

Requires the docker CLI with the compose plugin.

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
