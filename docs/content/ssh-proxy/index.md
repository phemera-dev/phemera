# ssh-proxy

The ssh-proxy is the SSH worker. It carries an SSH session from a user to a host. Unlike the [session-gateway](../session-gateway/index.md), which will validate admission tickets and route sessions, the worker connects to target hosts, verifies their identities and handles target credentials. The user never holds the host's password, because the ssh-proxy logs in to the host itself and relays the session.

Note that the ssh-proxy is a prototype. It accepts tickets that nobody signed. Unless you give it [the authority's address](#ask-the-authority-for-the-host), it connects every session to the test SSH host of the development environment. Only run it for development.

## Open a session

First, start phemera with `just dev` or `just kind`. Then create a key and open a session with it:

```sh
ssh-keygen -q -t ed25519 -N '' -f /tmp/phemera-session-key
ticket=$(ssh-keygen -lf /tmp/phemera-session-key.pub | cut -d ' ' -f 2)

ssh -i /tmp/phemera-session-key -o IdentitiesOnly=yes \
    -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null \
    -o ConnectTimeout=5 -o ServerAliveInterval=5 \
    -o ProxyCommand="sh -c '{ echo \"phemera-session-v1 $ticket\"; cat; } | nc 127.0.0.1 2022'" \
    session@ssh-proxy
```

This opens a shell on the test SSH host as its user `phemera`. To run a command instead, add it at the end, like with any `ssh` call.

A connection to the ssh-proxy starts with one line that names a ticket: `phemera-session-v1`, a space, the ticket and a line break. The SSH connection follows on the same connection. In the example, `ProxyCommand` sends that line. A ticket belongs to one SSH key, and the ssh-proxy refuses a client that doesn't hold this key. For now, a ticket is the SHA256 fingerprint of its key, as `ssh-keygen -lf` prints it.

The ssh-proxy ignores the user name that the client sends, which is `session` in the example. It creates a new host key every time it starts, so the example turns off the host key check of `ssh`.

## What the ssh-proxy does with a session

First, the ssh-proxy reads the ticket and checks that the client holds the ticket's key. Then it connects to the host and compares the key that the host presents with the host key it expects. Only if the two match, it fetches the password and logs in. A host with another key never gets the password. Finally, it relays the session between the client and the host.

The ssh-proxy relays shells and commands, with a terminal, changes of the terminal's size, and the variables `LANG` and `LC_*`. It refuses everything else: port forwarding in both directions, agent forwarding, X11 forwarding, subsystems like SFTP, every other variable and every other request.

If the ssh-proxy can't open the session, for example because the host doesn't answer, `ssh` reports that the channel failed to open. The reason is in the ssh-proxy's log.

[PEP-0005](https://github.com/phemera-dev/enhancements/tree/main/peps/0005-gateway-sessions) describes the whole path of a session and the ssh-proxy's part in it.

## Ask the authority for the host

First, start phemera with `just dev`. Then start a second ssh-proxy with the address of the authority's internal API:

```sh
PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS=127.0.0.1:8081 \
PHEMERA_SSH_PROXY__LISTEN_ADDRESS=127.0.0.1:2023 \
SSL_CERT_FILE=dev/tls/ca.pem \
bin/ssh-proxy
```

This ssh-proxy asks the authority which host a ticket is for, and trusts the CA of the development environment.

With the address set, the ssh-proxy redeems each ticket with the authority's `PrepareSession` call, which names the host, the user to log in as and the host key to expect. After the host presented that key, the ssh-proxy fetches the password with `IssueSessionCredential`. If the authority refuses a call or doesn't answer, the ssh-proxy opens no session.

The ssh-proxy calls the internal API over TLS and checks the authority's certificate against the CAs that the system trusts. On Linux, `SSL_CERT_FILE` names a file with the CAs to trust instead. The ssh-proxy has no certificate of its own yet, so the authority has to accept callers without one. [The authority's settings](../authority/config.md) describe how.

Note that no session opens this way yet. The authority only redeems a ticket that it issued, and the ssh-proxy still reads a ticket as the fingerprint of the client's key.

## Settings

You configure the ssh-proxy with environment variables:

```sh
PHEMERA_SSH_PROXY__LISTEN_ADDRESS=127.0.0.1:2200 \
PHEMERA_SSH_PROXY__LOG__FORMAT=text \
ssh-proxy
```

This makes the ssh-proxy listen on port 2200 of the local machine and write logs that are easy to read.

Every variable starts with `PHEMERA_SSH_PROXY__`. Two underscores separate the parts of a name. After the prefix, upper and lower case don't matter in names, or in values like `debug`. A setting keeps its default when its variable isn't set or is empty. If a value is invalid, or a variable starts with `PHEMERA_SSH_PROXY__` but isn't a setting, the ssh-proxy stops and lists each problem.

| Variable | Default | Values |
|---|---|---|
| `PHEMERA_SSH_PROXY__LISTEN_ADDRESS` | `127.0.0.1:2022` | A host and port, like `:2022` or `[::1]:2022` |
| `PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS` | None | The host and port of the authority's internal API, like `authority.example:8081` |
| `PHEMERA_SSH_PROXY__LOG__LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `PHEMERA_SSH_PROXY__LOG__FORMAT` | `json` | `json` for log collectors, or `text`, which is easier to read locally |
