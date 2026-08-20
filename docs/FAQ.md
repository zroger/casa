# FAQ

Mostly "why not use X instead," which is a fair question for every one of
these. The reasoning behind Casa's shape is in
[PHILOSOPHY.md](../PHILOSOPHY.md).

## Why not plain `docker compose` against a remote context?

Nothing wrong with it. It's exactly what Casa runs.

The gap is the assembly it takes to do that correctly: supplying the
deployment (host, secrets, build source) by hand every time, and working
around file-based features that assume the files exist on the machine running
the command. That assembly is the work Casa does.

## Why not Docker Swarm?

Swarm answers remote deployment by turning hosts into a cluster, and brings
overlay networking, a distinct service model, and some subtle divergences
from vanilla compose semantics along with it. If you want a cluster, that's a
fair trade. I wanted the hosts to stay independent and the compose file to
stay vanilla.

## Why not Kubernetes, k3s, and friends?

Plenty of people run k3s at home and get real value from it: the ecosystem, or
practice for a cluster they run at work. Casa assumes you'd rather not run a
control plane at all, and just want your compose files on a remote host.

## Why not Portainer, Komodo, Dockge, or another management UI?

These are resident management planes: software installed on or alongside the
target, holding state and configuration surface on the host. That's the
opposite of a pure target, and a pure target is most of the appeal: the
server has nothing on it but docker and what docker runs.

## Why not Ansible or another configuration management tool?

Ansible is excellent at general host configuration, which is precisely the
job a pure target eliminates. What's left over - templating files onto a
host, procedural deploy and uninstall steps, deep role hierarchies - is
weight without benefit once nothing lives on the host outside docker objects.

## Why not gitops, Flux-style?

A reconciliation loop assumes commit-then-converge. Casa deliberately
supports the opposite workflow too: push an uncommitted change from a laptop
to try something. Infrastructure in code, yes; git as the deployment
actuator, no.
