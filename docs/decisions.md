# Decisions

Calls that the principles didn't settle on their own: two of them pulled in
different directions, or a compose feature turned out to need restricting.
Each entry says what was decided and why, so the reasoning outlives the
argument.

For the principles themselves, see [PHILOSOPHY.md](../PHILOSOPHY.md).

## age is linked as a library, not invoked as a binary

Casa has to encrypt and decrypt secrets, and there were two ways to get there:
shell out to the `age` command, or link `filippo.io/age`.

Shelling out would add a second runtime dependency and put "install age" in
front of anyone who wants to use secrets at all. "Casa stays small" asks for a
single binary and one runtime dependency, and that dependency is compose.
Linking the library keeps both: casa stays one binary, and the only thing it
still needs to find on your PATH is docker.

A compiled-in library is a different kind of promise from a runtime dependency.
It moves when casa is rebuilt, not when someone upgrades a tool on their
machine, so it cannot drift out from under a deploy.

What casa does not do is generate keys. `casa secrets add-recipient` takes a
public key you already have, and the identity file is one you wrote yourself,
normally with `age-keygen`. That is a deliberate gap rather than an oversight:
generating a key happens once, it is never part of a deploy, and age already
does it well. The cost is real - the first-run path sends you to another tool -
and it is accepted rather than papered over with a `casa keygen` that would
exist only to avoid mentioning age.
