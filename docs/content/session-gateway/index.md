# session-gateway

The session-gateway is the planned public entry point for sessions. Its role is to validate admission tickets and route sessions to workers. It must not connect to target assets, retrieve target credentials or call `WorkerSessionService`. The [ssh-proxy](../ssh-proxy/index.md) handles SSH, verifies the target host key and logs in to the target. Today, `phemera connect` still connects directly to the ssh-proxy.

The session-gateway accepts HTTP/1.1 `CONNECT` requests over TLS. It sends the ticket from the `Authorization: Bearer <ticket>` header to the configured ssh-proxy in the preamble the worker expects. It then relays SSH in both directions. The address in the request never determines which worker the gateway connects to.

Only run this prototype in isolated development. The gateway checks tickets with the authority before connecting to a worker; unauthenticated requests may therefore reach the authority without a gateway concurrency limit. Local signature verification is pending [#363](https://github.com/phemera-dev/phemera/issues/363). The ssh-proxy now redeems authority-issued tickets. The CLI still connects directly to the proxy until [#285](https://github.com/phemera-dev/phemera/issues/285) routes sessions through the gateway.

Until workload authentication ([#190](https://github.com/phemera-dev/phemera/issues/190)) is available, validation requires `PHEMERA_AUTHORITY__INTERNAL_API__DEV_ALLOW_UNAUTHENTICATED=true` and a trusted authority TLS certificate. The connection from the gateway to the worker runs without TLS.

The gateway calls `CheckTicket` on the authority at `PHEMERA_SESSION_GATEWAY__AUTHORITY__INTERNAL_API_ADDRESS`. The check verifies that the ticket is unexpired, unredeemed and still authorized for the SSH asset. It leaves redemption to the ssh-proxy. A rejected ticket returns `401 Unauthorized`. If the check fails or times out, the gateway returns `503 Service Unavailable`. In either case it opens no worker connection.

In `just dev`, the gateway and ssh-proxy call the authority at `127.0.0.1:8081`. In `just kind`, both use the cluster-only Service `authority-internal:8081`. Both setups set `SSL_CERT_FILE` for each component to trust the development CA. The [ssh-proxy](../ssh-proxy/index.md#ask-the-authority-for-the-host) redeems the ticket and gets the SSH target from the authority.

[PEP-0005](https://github.com/phemera-dev/enhancements/tree/main/peps/0005-gateway-sessions) describes the whole path of a session and the session-gateway's part in it.

## Send a request

First, start phemera with `just dev` or `just kind`. Then try opening a tunnel without a ticket:

```sh
curl --http1.1 --include --request CONNECT --request-target 127.0.0.1:8443 --cacert dev/tls/ca.pem https://127.0.0.1:8443/
```

The gateway answers with `401 Unauthorized` before it connects to the ssh-proxy. With `--cacert`, curl trusts the [local CA](../development.md#trust-the-local-ca) that issued the session-gateway's certificate.

To check that the gateway can reach the authority, send a well-formed UUID that the authority has never issued.

```sh
curl --http1.1 --include --request CONNECT --request-target 127.0.0.1:8443 \
    --header 'Authorization: Bearer 00000000-0000-4000-8000-000000000002' \
    --cacert dev/tls/ca.pem https://127.0.0.1:8443/
```

Expect `401 Unauthorized`. If you get `503 Service Unavailable`, check the authority address, CA trust and internal API settings.

## Certificate

Every setup needs a certificate and its key, because the session-gateway serves only HTTPS. If a file is missing, the session-gateway doesn't start and names the file.

By default, the session-gateway reads `tls.crt` and `tls.key` in `/etc/phemera/session-gateway/tls/`. Those are the file names in a Kubernetes TLS Secret, so in Kubernetes you can mount a Secret at that folder. If your files are somewhere else, set their paths in the [settings](#settings).

The rules for the key are the same as for the authority. The key has a minimum length, and the session-gateway checks the owner and the mode of the key file before it starts. The authority's page on [TLS](../authority/tls.md) explains both rules and shows how to mount the Secret in Kubernetes.

When you replace the files, the session-gateway uses the new certificate for new connections within a minute, without a restart. If it can't use the new files, it keeps the old certificate and logs an error.

## Settings

You configure the session-gateway with environment variables:

```sh
PHEMERA_SESSION_GATEWAY__LISTEN_ADDRESS=:9443 \
PHEMERA_SESSION_GATEWAY__TLS__CERT_FILE=/srv/tls/gateway.pem \
PHEMERA_SESSION_GATEWAY__TLS__KEY_FILE=/srv/tls/gateway-key.pem \
PHEMERA_SESSION_GATEWAY__LOG__FORMAT=text \
session-gateway
```

This makes the session-gateway listen on port 9443 on every network interface, read its certificate and key from `/srv/tls/` and write logs that are easy to read.

Every variable starts with `PHEMERA_SESSION_GATEWAY__`. Two underscores separate the parts of a name. After the prefix, upper and lower case don't matter in names, or in values like `debug`. A path is used as you write it. A setting keeps its default when its variable isn't set or is empty. If a value is invalid, or a variable starts with `PHEMERA_SESSION_GATEWAY__` but isn't a setting, the session-gateway stops and lists each problem.

The container image runs `/session-gateway` as the user 65532 and sets the listen address to `:8443`, so a container listens on every interface.

| Variable | Default | Values |
|---|---|---|
| `PHEMERA_SESSION_GATEWAY__AUTHORITY__INTERNAL_API_ADDRESS` | `127.0.0.1:8081` | Host and port of the authority's internal HTTPS API, such as `authority-internal:8081` in kind |
| `PHEMERA_SESSION_GATEWAY__SSH_PROXY_ADDRESS` | `127.0.0.1:2022` | The SSH worker's host and port, such as `ssh-proxy:2022` in kind |
| `PHEMERA_SESSION_GATEWAY__LISTEN_ADDRESS` | `127.0.0.1:8443` | A host and port, like `:8443` or `[::1]:8443` |
| `PHEMERA_SESSION_GATEWAY__TLS__CERT_FILE` | `/etc/phemera/session-gateway/tls/tls.crt` | Path to the certificate in PEM format, followed by any intermediate certificates |
| `PHEMERA_SESSION_GATEWAY__TLS__KEY_FILE` | `/etc/phemera/session-gateway/tls/tls.key` | Path to the certificate's private key in PEM format |
| `PHEMERA_SESSION_GATEWAY__LOG__LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `PHEMERA_SESSION_GATEWAY__LOG__FORMAT` | `json` | `json` for log collectors, or `text`, which is easier to read locally |
