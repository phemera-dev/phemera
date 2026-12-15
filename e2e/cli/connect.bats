bats_require_minimum_version 1.7.0

setup() {
    load common
    isolate
    # The tests share one database, so each one creates a project of its own.
    project=connect-$BATS_TEST_NUMBER
}

create_prod_asset() {
    local host_key_file=$BATS_TEST_DIRNAME/../../dev/ssh-host/ssh_host_ed25519_key.pub
    phemera -o json asset create ssh --project-name "$project" --address bastion.example \
        --host-key "$(cut -d' ' -f1,2 "$host_key_file")" --user-name phemera \
        --private-key-file "${host_key_file%.pub}" --label env=prod bastion | jq -r '.id'
}

@test "connect requires exactly one asset ID in UUID format" {
    run --separate-stderr phemera connect
    [ "$status" -eq 255 ]
    [[ $stderr == *"want exactly one asset ID"* ]]

    run --separate-stderr phemera connect invalid
    [ "$status" -eq 255 ]
    [[ $stderr == *"want an asset ID in UUID format"* ]]
}

@test "connect fails with permission_denied for an asset that doesn't exist" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    run --separate-stderr phemera connect 00000000-0000-4000-8000-000000000000
    [ "$status" -eq 255 ]
    [ -z "$output" ]
    [[ $stderr == *"permission_denied: access to the asset is denied"* ]]
}

@test "connect fails with permission_denied for the creator of the project, whose role has no asset rule" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    phemera project create "$project"
    asset_id=$(create_prod_asset)

    run --separate-stderr phemera connect "$asset_id"
    [ "$status" -eq 255 ]
    [ -z "$output" ]
    [[ $stderr == *"permission_denied: access to the asset is denied"* ]]
}

@test "connect fails with permission_denied for a user whose role selects assets with another label" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    phemera project create "$project"
    asset_id=$(create_prod_asset)
    phemera role create --project-name "$project" --asset-labels env=staging operator
    phemera binding create --project-name "$project" --role-name operator --user-name "$PHEMERA_TEST_USER"

    run --separate-stderr phemera connect "$asset_id"
    [ "$status" -eq 255 ]
    [ -z "$output" ]
    [[ $stderr == *"permission_denied: access to the asset is denied"* ]]
}
