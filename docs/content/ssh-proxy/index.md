# ssh-proxy

The ssh-proxy carries an SSH session from a user to a host. The user never holds the host's password, because the ssh-proxy logs in to the host itself and relays the session.

Note that the ssh-proxy is a prototype. It accepts tickets that nobody signed, and the authority's internal API that it calls doesn't check yet who calls it. Only run it for development.

## Open a session

First, start phemera with `just dev` or `just kind`, sign in as the page on [development](../development.md) explains, and create a project. Then add the test SSH host as an asset named `test-host`. The command reads the host's password, `phemera`, from stdin:

```sh
echo phemera | phemera asset create ssh --project-name <project> --address 127.0.0.1:2222 \
    --host-key "$(cat dev/ssh-host/ssh_host_ed25519_key.pub)" \
    --user-name phemera --password test-host
```

The command prints the asset's ID. Open a shell on the host with it:

```sh
phemera connect <asset-id>
```

`phemera connect` asks the authority for a ticket, creates a key for the session and connects to the ssh-proxy on `127.0.0.1:2022`. The ssh-proxy redeems the ticket at the authority and logs in to the asset's host as the asset's user.

A connection to the ssh-proxy starts with one line that names a ticket: `phemera-session-v1`, a space, the ticket and a line break. The SSH connection follows on the same connection. Until the authority signs tickets, a ticket is the ticket ID that the authority returned, a dot and the SHA256 fingerprint of the client's key, as `ssh-keygen -lf` prints it, like `4f1c2a7e-9d3b-4c8a-b5e6-1a2b3c4d5e6f.SHA256:nThbg6kXUpJW...`. The ssh-proxy refuses a client that doesn't hold this key. The authority redeems a ticket once, within a minute after it issued it.

The ssh-proxy ignores the user name that the client sends. It creates a new host key every time it starts, so `phemera connect` doesn't check the ssh-proxy's host key.

## What the ssh-proxy does with a session

First, the ssh-proxy reads the ticket and checks that the client holds the ticket's key. Then it redeems the ticket at the authority, which returns the asset's host, user and host key. A ticket that the authority refuses opens no connection to any host. The ssh-proxy connects to the host and compares the key that the host presents with the host key it expects. Only if the two match, it asks the authority for the password and logs in. The authority checks the key again, and a host with another key never gets the password. Finally, it relays the session between the client and the host.

The ssh-proxy relays shells and commands, with a terminal, changes of the terminal's size, and the variables `LANG` and `LC_*`. It refuses everything else: port forwarding in both directions, agent forwarding, X11 forwarding, subsystems like SFTP, every other variable and every other request.

If the ssh-proxy can't open the session, for example because the authority refuses the ticket or the host doesn't answer, `ssh` reports that the channel failed to open. The reason is in the ssh-proxy's log.

[TEP-0005](https://github.com/phemera-dev/enhancements/tree/main/teps/0005-gateway-sessions) describes the whole path of a session. It calls the ssh-proxy the SSH worker.

## Settings

You configure the ssh-proxy with environment variables:

```sh
PHEMERA_SSH_PROXY__LISTEN_ADDRESS=127.0.0.1:2200 \
PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS=https://127.0.0.1:8081 \
PHEMERA_SSH_PROXY__AUTHORITY__TLS__CA_FILE=dev/tls/ca.pem \
PHEMERA_SSH_PROXY__LOG__FORMAT=text \
ssh-proxy
```

This makes the ssh-proxy listen on port 2200 of the local machine, call the authority's internal API on port 8081 and write logs that are easy to read.

Every variable starts with `PHEMERA_SSH_PROXY__`. Two underscores separate the parts of a name. After the prefix, upper and lower case don't matter in names, or in values like `debug`. A setting keeps its default when its variable isn't set or is empty. `PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS` is the only setting without a default, so the ssh-proxy doesn't start without it. If a value is invalid, or a variable starts with `PHEMERA_SSH_PROXY__` but isn't a setting, the ssh-proxy stops and lists each problem.

| Variable | Default | Values |
|---|---|---|
| `PHEMERA_SSH_PROXY__LISTEN_ADDRESS` | `127.0.0.1:2022` | A host and port, like `:2022` or `[::1]:2022` |
| `PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS` | None | The URL of the authority's internal API, like `https://authority-internal:8081`. Only HTTPS, with a host and an optional port, and no path. Required. |
| `PHEMERA_SSH_PROXY__AUTHORITY__TLS__CA_FILE` | `/etc/phemera/ssh-proxy/authority-ca/ca.crt` | Path to the CA certificates in PEM format that the internal API's certificate must come from. The ssh-proxy trusts no other CA for it, and reads the file once when it starts. |
| `PHEMERA_SSH_PROXY__LOG__LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `PHEMERA_SSH_PROXY__LOG__FORMAT` | `json` | `json` for log collectors, or `text`, which is easier to read locally |
