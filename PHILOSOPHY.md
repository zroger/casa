# Philosophy

## The problem

Homelab deployment tooling has a gap in the middle, and I got tired of filling
it by hand.

Compose is nearly right. It's declarative, and everybody running containers
already knows it. But it describes a stack, not a deployment. A stack is
services, images, networks, volumes. A deployment needs a host, secrets, and a
build source. Compose leaves all of that to be assembled by hand.

Under all of it sits one assumption: compose expects the machine running it
to be the machine being deployed to. Run it locally and the assumption costs
you nothing, because it's true. Point it at a remote host and it quietly
stops being true, and nothing warns you. The same file you've been using
starts to mean something different, and file-based features go looking for
files that aren't there.

That distance between the machine you're on and the machine you're deploying
to is the problem.

Everything else I tried has the same shape of problem, or costs more than the
problem does. Kubernetes and other cluster orchestrators close the gap, and
there are good reasons to run one at home; I didn't want to operate that much
machinery for a few docker hosts. The [FAQ](docs/FAQ.md) covers the rest.

Casa fills the gap. It gathers up what a deployment needs from your
workstation, hands it to compose, and gets out of the way.

## Who Casa is for

Casa is for people who:

- deploy compose stacks from a workstation to remote docker hosts they fully
  control and otherwise leave alone;
- want infrastructure defined in code, with deploys that start because someone
  started them: a person, CI, or you pushing an uncommitted change just to
  tinker.

If that's not how you deploy, Casa isn't for you.

Casa assumes you know compose. It builds on compose directly and doesn't
re-explain it. Where this document is silent about some compose behavior, the
compose documentation is the answer.

## Principles

These aren't ranked, and they won't settle an argument on their own. When two
of them pull in different directions, I make the call and record it in
[docs/decisions.md](docs/decisions.md).

### Compose drives docker; casa drives compose

Casa assembles a deployment and hands it to compose. Everything after that is
compose's job.

The compose file stays vanilla. It should always be possible to hand a Casa
project's compose file straight to `docker compose` or the rest of the compose
ecosystem, so Casa never adds abstractions on top of the format or changes the
meaning of anything already in it. Everything Casa knows that compose doesn't
lives in Casa's own configuration, describing the deployment rather than the
stack.

Compose features work by default. One gets restricted only when it turns out
to depend on invisible local state, or to behave differently against a remote
host than it does locally, and the restriction and its reason go in
[docs/decisions.md](docs/decisions.md).

Casa does plenty that compose can't - assembling configuration, decrypting
secrets - and all of it happens on your workstation, before the handoff.

### Fail before the handoff

Casa checks what it can check while it's still on your workstation, and fails
there. A deployment that's missing a secret, mounts a host path it never named,
or uses a compose feature Casa restricts should stop before the first container
starts, with an error naming what's wrong.

This matters because there's no cleanup afterward: whatever compose left on the
host is what's there. Fixing the input and deploying again is the recovery
path, and that only works if failures land early and say what they are.

### The server is a pure target

Everything Casa creates on the server is a docker object, and everything Casa
does to the server goes through compose. No copying files to the host, no agent
running there, no server-side install. Casa doesn't open ssh sessions of its
own, either: if compose reaches the host over ssh, that's docker's business,
and Casa uses that channel for nothing else.

A change that needs the server to be anything more than a docker endpoint is
out of scope.

### Deploys depend only on named inputs

A deploy depends on your project directory and on the inputs you name there.
Nothing else gets in.

Compose will happily pick up more than that if you let it: a `DOCKER_HOST`
variable sitting in the environment, an implicit `.env` file, whichever docker
context happens to be active. Casa owns the compose invocation, so Casa owns
cleaning that up. Every credential and connection target has to be named,
never inherited.

Host paths are the same rule pointed at the server. Plenty of ordinary compose
files expect files to already be there: a bind-mounted config directory, a data
path a service needs. On your own machine you'd never think about it. Pointed
at a remote host, the same line is a bet that someone put the right file in the
right place, and Casa won't make that bet for you.

This is narrower than reproducibility: a stack that builds images pulls in base
images and packages that move on their own schedule, and Casa has no say in
that.

### Secrets stay encrypted at rest

Assume the workstation is a laptop that can be lost or stolen. Secrets should
never sit unencrypted at rest on disk as part of any workflow Casa asks you to
follow. A command that leaves a decrypted secret behind is a bug, however
convenient the command is.

Getting secrets to the host works like everything else that makes the trip.
You name the secret you want, and Casa hands it to compose on the way through,
decrypted only for as long as the deploy runs. No new mechanism, no side
channel. On the server, Casa trusts what docker trusts: an operator with root
on the host can see whatever docker knows.

Casa should make it easy to handle keys and secrets well, but keeping them safe
is your job. Your ssh keys and encryption keys are outside Casa's threat model,
as is the security of the machines and the network they sit on.

### Casa stays small

A single binary, few configuration options, one runtime dependency. Every
option is a promise to maintain and a behavior to explain, so new ones get
added reluctantly. An option that exists to paper over a default nobody liked
is a sign the default needs fixing. The same restraint applies inside: Casa's
own code should be boring enough that the reason for any given behavior is
easy to find.

## Non-goals

Things I decided Casa shouldn't do:

- High availability, clusters, multi-node scheduling: Casa targets independent
  docker hosts, not a cluster pretending to be one machine.
- Reconciliation loops and gitops controllers: deploys are initiated, not
  converged.
- Rollback: recovering by fixing the input and deploying again is simpler than
  keeping the history a rollback would need.
- Backups: stacks own their own backup strategy.

For why Casa isn't Swarm, Kubernetes, Ansible, or a management UI, see
[docs/FAQ.md](docs/FAQ.md).

## Contributions

Pull requests are welcome. Scope is not negotiable.

I built Casa for myself and published it in case it's useful to you in that
shape, so "I don't need this" is a reason you'll hear from me, especially about
a new configuration option. What I'll promise is that decisions get made and
written down in [docs/decisions.md](docs/decisions.md).

Changing what Casa does starts here rather than in the code. If a change
conflicts with a principle above, the principle wins, or this document changes
first. Open an issue about the principle before opening a pull request for the
behavior.
