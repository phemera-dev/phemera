bats_require_minimum_version 1.7.0

load database

setup() {
    create_database
}

teardown() {
    drop_database
}

@test "authority says to run authority migrate when the database has no schema" {
    PHEMERA_AUTHORITY__DATABASE__MIGRATE_ON_START=false run --separate-stderr authority
    [ "$status" -eq 1 ]
    [[ $stderr == *"Run authority migrate first"* ]]
}

@test "authority migrate installs ticket redemption columns on a fresh database" {
    run authority migrate
    [ "$status" -eq 0 ]

    run "${psql[@]}" "$PHEMERA_AUTHORITY__DATABASE__URL" --tuples-only --no-align --command \
        "SELECT column_name, data_type, is_nullable FROM information_schema.columns
         WHERE table_schema = 'public' AND table_name = 'tickets'
           AND column_name IN ('created_at', 'expires_at', 'redeemed_at', 'prepared_at', 'credential_issued_at', 'session_id', 'prepared_target')
         ORDER BY column_name"
    [ "$status" -eq 0 ]
    [ "$output" = $'created_at|timestamp with time zone|NO\ncredential_issued_at|timestamp with time zone|YES\nexpires_at|timestamp with time zone|NO\nprepared_at|timestamp with time zone|YES\nredeemed_at|timestamp with time zone|YES' ]
}
