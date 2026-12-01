# Clocks

Every phemera setup needs synchronized clocks. Run NTP or another time synchronization on each host that runs a phemera component or uses the CLI, and in Kubernetes on each node. phemera doesn't check whether the clocks agree, so a clock that drifts goes unnoticed.

The authority decides by its own clock when a session token expires. When it issues a token, it adds `PHEMERA_AUTHORITY__LOGIN__TOKEN_LIFETIME` to its current time and stores the result in the [database](database.md). On each call, it compares that time with its current time again. The database's clock plays no part. If you run several instances of the authority, a token expires by the clock of the instance that answers the call. So if their clocks disagree, a session ends early or lasts longer than the lifetime you set.

The CLI checks the authority's [TLS](tls.md) certificate against the clock of the computer it runs on. If that clock is far off, the CLI can refuse a valid certificate or accept an expired one.
