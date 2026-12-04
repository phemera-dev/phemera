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

@test "authority migrate installs the prepared target column on a fresh database" {
    run authority migrate
    [ "$status" -eq 0 ]

    run "${psql[@]}" "$PHEMERA_AUTHORITY__DATABASE__URL" --tuples-only --no-align --command \
        "SELECT data_type, is_nullable FROM information_schema.columns
         WHERE table_schema = 'public' AND table_name = 'tickets' AND column_name = 'prepared_target'"
    [ "$status" -eq 0 ]
    [ "$output" = "jsonb|YES" ]
}
