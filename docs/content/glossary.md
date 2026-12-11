# Glossary

This page says what the words in phemera's docs, code, issues and PEPs mean. phemera is an open source privileged access management tool, and PEPs (Phemera Enhancement Proposals) are its design documents in [phemera-dev/enhancements](https://github.com/phemera-dev/enhancements). These texts sometimes use one word for two things, or two words for one thing. For example, "session" can be your shell on a server, or the time you stay signed in to phemera. This page gives each word one meaning. If you write about phemera, use the words the way this page defines them, and link to an entry when a word could be misunderstood:

```md
The worker redeems the [admission ticket](https://phemera-dev.github.io/phemera/glossary/#admission-ticket).
```

Every term has its own anchor. If you link from an issue, a pull request or a PEP, use the full URL as above. If you link from another docs page, use a relative link that ends in `glossary.md#admission-ticket`.

Each entry says what a term means. It doesn't explain how the thing works, and it doesn't tell you whether the thing exists yet. phemera is in early development, and some terms name things that a PEP describes and nobody has built yet. An entry for such a term links to the PEP.

The "Also called" column lists other names that you may come across for the same thing, like an old name or a short form. If a name only appears in some places, those places follow it in parentheses. Not everything follows this page yet: [the last section](#inconsistent-words) lists the words that the code, the docs and the PEPs still use differently.

## Components

| Term | Meaning | Also called |
|---|---|---|
| **phemera**{ #phemera } | The product: an open source privileged access management tool. It decides who may reach production systems, for how long and with which permissions. | Phemera (the PEPs), tidegate (until November 2026) |
| **installation**{ #installation } | One running phemera: the authority with its database, and the gateways, workers and agents that belong to it. | instance ([PEP-0003]), setup, deployment ([PEP-0005]) |
| **operator**{ #operator } | The person or team that runs an installation: its machines, its network and its database. [PEP-0004] lists what phemera leaves to the operator. | |
| **administrator**{ #administrator } | A user who may manage phemera's own records. [PEP-0003] has two kinds: an organization administrator manages the organization, for example its users and projects, and a project administrator manages one project's roles and bindings. | admin |
| **component**{ #component } | One of the programs that make up phemera: the authority, the CLI, the web UI, a gateway, a worker or an agent. | |
| **authority**{ #authority } | The component that decides who may reach which target. It keeps the users, projects, assets, roles and bindings. An installation can run several copies of it, which are called replicas. | control plane (until October 2026) |
| **external API**{ #external-api } | The authority's API for users. The CLI and the web UI call it. | user-facing API, user API ([PEP-0005]), authority endpoint ([PEP-0002]) |
| **internal API**{ #internal-api } | The authority's API for phemera's other components, like gateways and workers. Its `WorkerSessionService` has the calls that workers use, like `PrepareSession`. [Configuration](authority/config.md) describes both APIs. | internal authority API ([PEP-0005]) |
| **secret engine**{ #secret-engine } | A store that keeps secret values for the authority, like an SSH asset's password. Each secret engine has a name, and the authority has one built in. See [Database](authority/database.md). | engine |
| **CLI**{ #cli } | `phemera`, the command line tool that users run on their own machine. See [CLI](cli/index.md). | |
| **web UI**{ #web-ui } | The browser interface for users, which calls the external API like the CLI does. See [PEP-0002]. | the browser |
| **data plane**{ #data-plane } | The components that a session's traffic goes through: the gateways and the workers. | |
| **gateway**{ #gateway } | A component that users connect to when they open a session. It forwards the session and never holds a target credential. There are two kinds: the session-gateway and the protocol gateways. | |
| **session-gateway**{ #session-gateway } | The gateway for all session traffic over HTTPS. The CLI, the browser and the protocol gateways connect to it, and it forwards each session to a worker. See [session-gateway](session-gateway/index.md). | web-gateway ([PEP-0002], until December 2026) |
| **protocol gateway**{ #protocol-gateway } | A gateway for one protocol's ordinary clients, like `ssh` or an RDP client, so that users don't need the phemera CLI. The PEPs call these clients native clients. See [PEP-0002]. | |
| **ssh-gateway**{ #ssh-gateway } | The protocol gateway for SSH. Users connect to it with plain `ssh`. See [PEP-0005]. | |
| **worker**{ #worker } | A component that carries sessions to targets. A worker serves one protocol and is either a proxy or a broker. | |
| **proxy**{ #proxy } | A worker that connects to its targets directly over the network. | |
| **broker**{ #broker } | A worker that reaches its targets through an agent. See [PEP-0002]. | |
| **agent**{ #agent } | A program that runs next to a target and opens the connection to a broker itself, so the target's network doesn't have to accept connections from phemera. See [PEP-0002]. | |
| **ssh-proxy**{ #ssh-proxy } | The worker for SSH, which is a proxy. See [ssh-proxy](ssh-proxy/index.md). | SSH worker |
| **internal mesh**{ #internal-mesh } | The connections between the authority, the gateways, the workers and the agents. In [PEP-0002], each one uses mutual TLS. | mesh |
| **workload identity**{ #workload-identity } | The identity that a component proves to other components in the internal mesh, for example that it is one particular ssh-proxy. Checking it is called workload authentication. See [PEP-0002]. | mesh identity ([PEP-0002]) |
| **trust zone**{ #trust-zone } | A part of the network with its own level of trust, and [PEP-0002] puts each component in one. The gateways, for example, are in the edge zone, which accepts connections from users' networks. | |

## Projects, roles and bindings

A target is a system that phemera gives access to, for example the SSH host `web-01.example.com`. phemera has no list of targets. Each project describes the targets it needs, and one such description is an asset: it says how phemera identifies the target and how it connects to it. If two projects need the same host, each of them has its own asset for it, and phemera treats the two as unrelated. Labels, roles and bindings always refer to assets. When you open a session, you name an asset, and the session connects you to the target that the asset describes.

| Term | Meaning | Also called |
|---|---|---|
| **organization**{ #organization } | An installation's users, identity providers, organization roles and projects together. An installation has exactly one organization. | |
| **user**{ #user } | A person who can sign in to phemera. [PEP-0003] also counts service accounts as users. | |
| **project**{ #project } | A named set of assets, together with the roles and bindings that give access to them. In [PEP-0003], groups and access policies belong to a project too. | |
| **target**{ #target } | A system that phemera gives access to, like an SSH host, a database or a Kubernetes cluster. A session connects a user to one target. phemera knows a target only through the assets that describe it. | host or SSH host (for a target that phemera reaches over SSH), underlying system ([PEP-0003]) |
| **asset**{ #asset } | One project's description of a target, which says how phemera identifies the target and connects to it. Every asset has a kind, and an asset of the kind SSH is called an SSH asset. Two projects can each have an asset for the same target. | access definition ([PEP-0003]) |
| **label**{ #label } | A key and a value on an asset, like `env=prod`. Roles select assets by their labels. | |
| **holder**{ #holder } | A user who has a role through a binding. | |
| **role**{ #role } | A named set of asset rules and project permissions in one project. | project role ([PEP-0003], where it has to be told apart from an organization role) |
| **asset rule**{ #asset-rule } | The part of a role that says for which assets its holders may open a session. In [PEP-0003], it also says what they may do on the target, like logging in over SSH as `deploy`. | asset access rule ([PEP-0003]), rule |
| **label selector**{ #label-selector } | The part of an asset rule that names the labels an asset must have for the rule to apply. | selector, `matchLabels` (the API and the CLI) |
| **project permission**{ #project-permission } | The part of a role that says what its holders may do with the project's roles and bindings. There are four: create roles, escalate, create bindings and bind. | project-wide permission ([PEP-0003]), permissions (the API, the code and the CLI) |
| **binding**{ #binding } | A record that gives a user a role in one project. In [PEP-0003], it can also give the role to a group, and it can expire. | role binding, project binding |
| **create roles**{ #create-roles } | The project permission that lets its holders create roles in the project. | `create_roles` (the API), `--create-roles` (the CLI) |
| **escalate**{ #escalate } | The project permission that lets its holders create a role with permissions that they don't have themselves. | |
| **create bindings**{ #create-bindings } | The project permission that lets its holders create bindings in the project. | `create_bindings` (the API), `--create-bindings` (the CLI) |
| **bind**{ #bind } | The project permission that lets its holders create a binding for a role with permissions that they don't have themselves. | |
| **project-administrator role**{ #project-administrator-role } | The role that the authority creates together with a project and gives to the user who created the project. It has every project permission and no asset rules. See [PEP-0003]. | |
| **group**{ #group } | A set of users and other groups in one project. See [PEP-0003]. | |
| **shared group**{ #shared-group } | A group that can also be used outside its project, for example in an organization binding. See [PEP-0003]. | |
| **standing access**{ #standing-access } | Access from a binding that doesn't expire. | standing binding ([PEP-0003]) |
| **temporary access**{ #temporary-access } | Access from a binding that expires. See [PEP-0003]. | temporary binding, time-limited binding ([PEP-0003]), time-limited grant ([PEP-0002]) |
| **access policy**{ #access-policy } | A rule that lets users request a role. It says who may request the role, who approves, and how long a user may hold the role at most. See [PEP-0003]. | |
| **access request**{ #access-request } | A user's request for a role under an access policy. See [PEP-0003]. | |
| **approver**{ #approver } | A user who may approve an access request under an access policy. See [PEP-0003]. | |
| **just-in-time access**{ #just-in-time-access } | Temporary access that comes from an approved access request. See [PEP-0003]. | JIT ([PEP-0002]) |
| **organization role**{ #organization-role } | A role for managing phemera itself, for example its users and projects. It doesn't give access to an asset by itself. See [PEP-0003]. | OrgRole |
| **organization binding**{ #organization-binding } | A record that gives an organization role to a user or to a shared group. See [PEP-0003]. | OrgBinding |
| **subject**{ #subject } | The user or group that a binding or an organization binding gives a role to. | |
| **project recovery**{ #project-recovery } | The permission in an organization role that lets its holder become administrator of a project. It's meant for a project that has no administrator left. See [PEP-0003]. | |

## Signing in

| Term | Meaning | Also called |
|---|---|---|
| **sign in**{ #sign-in } | To prove to the authority who you are. The command and the API call for it are named `login`. | log in |
| **identity provider**{ #identity-provider } | An outside service that signs users in for phemera, like an OIDC issuer. See [PEP-0003]. | IdP |
| **local password**{ #local-password } | A password that the authority checks itself, without an identity provider. [PEP-0003] calls signing in with one "local login". | |
| **break-glass account**{ #break-glass-account } | A user who can sign in with a local password and a second factor when the identity provider doesn't work. See [PEP-0003]. | |
| **first admin**{ #first-admin } | An installation's first user, created with `authority create-initial-admin`. See [First admin](authority/initial-admin.md). | initial admin, initial administrator |
| **login session**{ #login-session } | One sign-in by a user at the authority. It lasts until the user signs out or the session token expires. | session (the code, the API and the docs, where they are about signing in), CLI login session ([PEP-0005]) |
| **session token**{ #session-token } | The secret that identifies a login session. The authority returns it when a user signs in. | login token ([PEP-0005], [PEP-0006]), token (the API, the CLI and [Configuration](authority/config.md)) |
| **sign out**{ #sign-out } | To end a login session before its session token expires. The command and the API call for it are named `logout`. | log out |
| **revoke**{ #revoke } | To make a session token invalid before it expires, which happens when its user signs out. [PEP-0002] also uses the word for ending access early, for example when someone removes a binding. | |
| **connection**{ #connection } | What the CLI saves when you sign in: the authority's URL under a name, and the session token for as long as you stay signed in. The CLI's settings call the URL the server. See [Signing in and out](cli/sign-in.md). | saved connection |
| **registered public key**{ #registered-public-key } | An SSH public key that a user has stored at the authority, so that the authority can tell which user connects to the ssh-gateway. See [PEP-0005]. | |

## Sessions

| Term | Meaning | Also called |
|---|---|---|
| **session**{ #session } | A connection from a user to a target that goes through phemera, like a shell on an SSH host. | access session (the API and [Configuration](authority/config.md)), proxied session ([PEP-0005]) |
| **live session**{ #live-session } | The record that the authority keeps of a session. See [PEP-0005]. | session record ([PEP-0005]) |
| **access check**{ #access-check } | The authority's decision whether a user may open a session to an asset. See [PEP-0003]. | access decision ([PEP-0002]), authorization |
| **admission ticket**{ #admission-ticket } | A value that the authority issues when a user asks for a session to an asset. It belongs to that one session, is valid for a short time and can be redeemed once. | ticket, admission token ([PEP-0002]) |
| **redeem**{ #redeem } | To hand an admission ticket to the authority before connecting to the target, and get back what the session needs, like the target's address. A worker does this once for each ticket, with the API call `PrepareSession`. | consume ([PEP-0005] and the code) |
| **target credential**{ #target-credential } | The credential that a worker logs in to a target with, like a password or a short-lived SSH certificate. It's meant for the worker and not for the user. | session credential ([PEP-0005] and the API), secret (the API and the code, for one that an asset stores) |
| **claim**{ #claim } | To ask the authority for a session's target credential, after redeeming its admission ticket. A worker does this once for each ticket, with the API call `IssueSessionCredential`. | issue a session credential (the API) |
| **preamble**{ #preamble } | The first line on a connection to the ssh-proxy, before the SSH handshake. It contains the admission ticket. See [ssh-proxy](ssh-proxy/index.md#open-a-session). | |
| **target identity**{ #target-identity } | What a worker checks to make sure that it reached the right target, like an SSH host key or a TLS certificate. See [PEP-0002]. | |
| **host key**{ #host-key } | The public key that an SSH server proves its identity with. An SSH asset holds the host key that phemera expects from its target. The ssh-proxy also has a host key of its own. | |
| **target login**{ #target-login } | The account that phemera logs in as on a target, like `deploy` on an SSH host. | login ([PEP-0002], [PEP-0005]), user or user name (the API, the code and the CLI), account ([PEP-0003]) |
| **lease**{ #lease } | A short-lived permission for a running session to continue, which the worker has to renew at the authority. See [PEP-0005]. | |
| **recording**{ #recording } | A record of what happened in a session. See [PEP-0005]. | |
| **recording store**{ #recording-store } | The place where workers store recordings. See [PEP-0005]. | |
| **audit log**{ #audit-log } | The authority's record of changes and access checks. One entry in it is an audit event. See [PEP-0002]. | audit trail |

## Words that aren't used consistently yet { #inconsistent-words }

The tables above say what each word should mean. The code, the docs and the PEPs are older than this page and don't follow it everywhere. This section lists the mismatches we know about, so that you recognize them when you meet them and someone can fix them.

### Words that mean something else in some places

On this page, a session is a user's connection to a target. But the help for `phemera logout` says that the command will "end the session", and there it means the login session, which is a different thing. The words in this table all have that problem. When you meet one of them, check which meaning the text has in mind.

| Word | What it means on this page | What else it means, and where |
|---|---|---|
| session | A user's connection to a target, like a shell on an SSH host. | The login session. The help for `phemera logout` says "end the session", the API has a field `all_sessions` that signs a user out everywhere, and [Clocks](authority/clocks.md) writes "a session ends early" about a session token that expires early. |
| login | Nothing by itself. This page says "target login" for the account on a target and "sign in" for what a user does at the authority. | Both of them. [PEP-0002] and [PEP-0005] mean the target login in "which asset and login the user wants". The command `phemera login`, the API's `LoginService` and "a failed login" in [Logs](authority/logs.md) mean signing in. In the API, an `SSHLogin` is the target login together with its password or key. In [PEP-0005], `login` is also the name of an action that a user may be allowed on an asset. |
| user name | Nothing by itself. A user has a name, and the account on a target is the target login. | Both of them. `phemera asset create ssh --user-name deploy` sets the account that phemera logs in as on the host, while `phemera binding create --user-name alice` names the phemera user who gets the role. The API uses the field name `user_name` for both. |
| account | Nothing by itself. This page says "user" for a person and "target login" for the account on a target. | Both of them, in the same PEP. In [PEP-0003], "the SSH accounts" are target logins and "break-glass accounts" are users. [Signing in and out](cli/sign-in.md) also means users when it says that you can sign in at one URL with "two accounts". |
| target | A system that phemera gives access to. | The asset itself. The API describes an asset with "An asset is a target in one project", and its message `SSHTarget` holds the address and the host key that an asset stores. |
| host | A target that phemera reaches over SSH. | Any machine. [Clocks](authority/clocks.md) asks for time synchronization "on each host that runs a phemera component". In the API, the field `host` of an SSH asset holds only the DNS name or IP address. |
| token | The session token. | The admission ticket. [PEP-0002] calls it an admission token and then writes that the session-gateway "verifies the token". |
| instance | Nothing by itself. This page says "installation" for one running phemera and "replica" for one running copy of the authority. | Both of them. [PEP-0003] means an installation in "a Phemera instance serves exactly one organization". [Clocks](authority/clocks.md) means replicas in "if you run several instances of the authority", and in [PEP-0005] a certificate names a gateway's "workload type and instance". |
| connection | What the CLI saves when you sign in. | A network connection. That is the everyday meaning, and most texts have it in mind, including the entries for session and internal mesh on this page. |
| permissions | Everything that a role gives, asset rules included. The entries for bind and escalate use the word this way, and so does [PEP-0003]. | Only the four project permissions. In the API, the code and the CLI, a role has `permissions` and, next to them, asset rules. So when the API explains bind as "roles with permissions that they don't have themselves", it reads as if the asset rules didn't count. |
| role | A named set of asset rules and project permissions. | A kind of component, like gateway or worker. [PEP-0002] says that every connection in the internal mesh "checks the peer's identity against the role it expects", and [Configuration](authority/config.md) mentions "worker roles". These roles have nothing to do with users. |
| proxy | A worker that connects to its targets directly. | An ordinary reverse proxy that an operator puts in front of the authority, as in "behind a proxy that terminates TLS" in [TLS](authority/tls.md). [Running in Kubernetes](authority/kubernetes.md) uses the word the same way. |
| component | One of phemera's programs, and the CLI is one of them. | [Clocks](authority/clocks.md) writes "each host that runs a phemera component or uses the CLI", so there the CLI isn't a component. [PEP-0002] also uses the word for the parts inside the authority. |
| access request | A user's request for a role, which someone has to approve. | A user's request for an admission ticket. The API describes its `TicketService` with "records asset access requests", and no role or approval is involved there. |
| subject | The user or group that a binding gives a role to. | In [PEP-0003], also the users and groups that may request or approve under an access policy. In [PEP-0005], the user that a session is created for. |
| standing access | Access from a binding that doesn't expire. | [PEP-0002] has the rule "Zero standing access". It means that no user and no worker holds a long-lived credential for a target. It doesn't rule out bindings without an expiry, which the same PEP calls "standing bindings". |
| policy | Short for access policy. | The rules about access in general, as in "Policy, grants, secrets, and the audit log live in the authority" in [PEP-0002]. |
| preamble | The first line on a connection to the ssh-proxy. | [PEP-0005] mentions "session-stream preambles" and doesn't say what they are. The [ssh-proxy](ssh-proxy/index.md) page describes the line but never calls it a preamble. |
| admin | Short for administrator. | The first admin, who isn't an administrator in the sense of this page. `authority create-initial-admin` creates an ordinary user and gives it no role. |
| grant | This page has no entry for it. | [PEP-0002] and [PEP-0005] write "grant or binding", which reads as if a grant were something other than a binding. No PEP says what a grant is. |

### Things that have more than one name

Here it's the other way around: one thing has different names in different places. For example, [PEP-0002] calls one of several authority processes a replica, and [Clocks](authority/clocks.md) calls it an instance. The last column says which name this page uses, if it has picked one.

| What it is | What it's called, and where | On this page |
|---|---|---|
| One running copy of the authority | "replica" in [PEP-0002] and [PEP-0006], "instance" in [Clocks](authority/clocks.md) | replica |
| The record that the authority keeps of a session | "live session" and "session record" in [PEP-0005], "ledger of live sessions" in [PEP-0002] | live session |
| What an asset rule allows its holders to do on a target | "typed, protocol-specific permissions" in [PEP-0003], "action and qualifier" in [PEP-0005] | No name yet |
| The SSH key that an admission ticket is tied to | "the ticket's key" and the file `phemera-session-key` on the [ssh-proxy](ssh-proxy/index.md) page, "the client's key" in the ssh-proxy's code | No name yet |
| The part of the authority that keeps the passwords and keys for targets | "secret engine" in the code, "credential provider" in [PEP-0002] and [PEP-0005]. It isn't clear yet whether the two are the same thing. | secret engine |
| Ending a login session | "sign out" and "log out", but also "revokes the session token" in [Signing in and out](cli/sign-in.md) and "end the session" in the CLI's help | sign out |
| A worker asking for the target credential after it has redeemed a ticket | "claim" in the API's comments and the authority's code, "issue a session credential" in the names of the API calls, "fetches the password" on the [ssh-proxy](ssh-proxy/index.md) page | claim |
| phemera's design documents | "PEP" since November 2026. `AGENTS.md`, `MAINTAINERS.md` and one code comment still say "TEP", which is the old name. | PEP |

[PEP-0002]: https://github.com/phemera-dev/enhancements/tree/main/peps/0002-architecture
[PEP-0003]: https://github.com/phemera-dev/enhancements/tree/main/peps/0003-data-model
[PEP-0004]: https://github.com/phemera-dev/enhancements/tree/main/peps/0004-scope-and-assumptions
[PEP-0005]: https://github.com/phemera-dev/enhancements/tree/main/peps/0005-gateway-sessions
[PEP-0006]: https://github.com/phemera-dev/enhancements/tree/main/peps/0006-authority-storage
