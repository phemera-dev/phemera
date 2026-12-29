# ssh-proxy

The ssh-proxy carries SSH sessions from users to target hosts. The [session-gateway](../session-gateway/index.md) checks tickets and routes sessions. The worker verifies the target host key and logs in without giving the user the target password.

Only run this prototype in isolated development. Both `just dev` and `just kind` configure the proxy to [ask the authority for the host](#ask-the-authority-for-the-host).

## Open a session

Start `just dev` or `just kind`, [trust the local CA](../development.md#trust-the-local-ca) and [sign in](../development.md#sign-in). Run the following commands from the repository root as the initial administrator. Replace `alice` with your signed-in username.

Create a project and register the test SSH server once per development database. The proxy reaches it at `127.0.0.1:2222` in both setups. In kind, the server shares the proxy's pod. Enter the test host password `phemera` at the asset prompt.

```sh
phemera project create ssh-demo
phemera asset create ssh --project-name ssh-demo \
    --address 127.0.0.1:2222 \
    --host-key "$(cat dev/ssh-host/ssh_host_ed25519_key.pub)" \
    --user-name phemera --label env=demo --password test-host
phemera role create --project-name ssh-demo --asset-labels env=demo operator
phemera binding create --project-name ssh-demo --role-name operator --user-name alice
phemera asset list --project-name ssh-demo
```

The project administrator can create assets but needs an asset rule to connect. The binding above grants access to assets labeled `env=demo` in this project.

Run `phemera connect <asset-id>` with the ID from the asset list. The CLI requests a fresh ticket and connects to the advertised session-gateway over TLS. The gateway checks the ticket and sends the preamble to the proxy. A successful session opens a shell as `phemera` on the test host. This exercises the gateway, proxy and authority. To test the gateway separately, [send a CONNECT request](../session-gateway/index.md#send-a-request).

## What the ssh-proxy does with a session

The proxy reads the ticket sent by the gateway before the SSH handshake with the CLI. Keep the gateway-to-proxy connection on a trusted network because that hop is unencrypted. The CLI sends the ticket to the gateway over TLS. The CLI proves possession of an SSH key, but the ticket is not yet bound to that key.

The proxy generates its own SSH host key each time it starts. The CLI currently accepts the proxy's key without verification. On the separate SSH connection to the target, the proxy [verifies the target's host key](#ask-the-authority-for-the-host).

The ssh-proxy relays shells and commands, with a terminal, changes of the terminal's size, and the variables `LANG` and `LC_*`. It refuses everything else: port forwarding in both directions, agent forwarding, X11 forwarding, subsystems like SFTP, every other variable and every other request.

If the ssh-proxy can't open the session, for example because the host doesn't answer, `ssh` reports that the channel failed to open. The reason is in the ssh-proxy's log.

[PEP-0005](https://github.com/phemera-dev/enhancements/tree/main/peps/0005-gateway-sessions) describes the whole path of a session and the ssh-proxy's part in it.

## Ask the authority for the host

The proxy uses `PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS` to reach the authority. Both development setups configure it and trust the local CA. The SSH target comes from the asset associated with the ticket.

The proxy calls `PrepareSession` before connecting to the target. The authority redeems the ticket and returns the target address, login name and expected SSH host key.

1. During the SSH handshake, the proxy compares the key the target presents with the key returned by `PrepareSession`. If they differ, the proxy closes the connection without requesting the password.
2. If the keys match, the proxy sends the observed host key and the ticket to `IssueSessionCredential`. The authority independently compares the reported key with the key stored for the asset before releasing the password.

If either check fails, the target receives no password. The ticket has already been redeemed, so a retry requires a fresh ticket. The session also fails if the authority refuses either call or is unreachable.

The internal API uses TLS. Until workload authentication is available, the development authority accepts calls without a client certificate. Keep this API isolated.

The proxy requires an authority address and refuses to start if it is missing or empty. In development, register the test host at `127.0.0.1:2222` as an SSH asset as described in [Open a session](#open-a-session). The authority checks access and redeems the ticket for that asset like any other.

## Settings

You configure the ssh-proxy with environment variables:

```sh
PHEMERA_SSH_PROXY__LISTEN_ADDRESS=127.0.0.1:2200 \
PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS=127.0.0.1:8081 \
SSL_CERT_FILE=dev/tls/ca.pem \
PHEMERA_SSH_PROXY__LOG__FORMAT=text \
ssh-proxy
```

This makes the ssh-proxy listen on port 2200 of the local machine and write logs that are easy to read.

Every variable starts with `PHEMERA_SSH_PROXY__`. Two underscores separate the parts of a name. After the prefix, upper and lower case don't matter in names, or in values like `debug`. A setting keeps its default when its variable isn't set or is empty. If a value is invalid, or a variable starts with `PHEMERA_SSH_PROXY__` but isn't a setting, the ssh-proxy stops and lists each problem.

| Variable | Default | Values |
|---|---|---|
| `PHEMERA_SSH_PROXY__LISTEN_ADDRESS` | `127.0.0.1:2022` | A host and port, like `:2022` or `[::1]:2022` |
| `PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS` | None | Required host and port of the authority's internal HTTPS API, such as `127.0.0.1:8081`. |
| `PHEMERA_SSH_PROXY__LOG__LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `PHEMERA_SSH_PROXY__LOG__FORMAT` | `json` | `json` for log collectors, or `text`, which is easier to read locally |
