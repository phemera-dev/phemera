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

# Use the same authority and CA as the CLI. A running dev proxy uses a
# separate database and cannot redeem tickets issued by the test authority.
# This requires PHEMERA_TEST_DEV_SSH to be set to true as an ENV variable
# This can be axed/refactored once we have config file based initial setup
# or at least some initial seeding functionality.
start_test_proxy() {
    local log="$BATS_TEST_TMPDIR/proxy.log"
    PHEMERA_SSH_PROXY__LISTEN_ADDRESS=127.0.0.1:2022 \
    PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS="${PHEMERA_AUTHORITY__INTERNAL_API__LISTEN_ADDRESS:?}" \
    PHEMERA_SSH_PROXY__LOG__LEVEL=info \
    SSL_CERT_FILE="$PHEMERA_TEST_CA_FILE" \
        "${PHEMERA_TEST_SSH_PROXY:?run just test-e2e}" </dev/null >"$log" 2>&1 3>&- &
    test_proxy_pid=$!

    # Only proceed once our own proxy has bound the CLI's fixed port.
    for _ in {1..100}; do
        kill -0 "$test_proxy_pid" 2>/dev/null || break
        if grep -Fq 'ssh-proxy listening' "$log"; then
            return 0
        fi
        sleep 0.1
    done
    echo "Test proxy failed to start. Check that port 2022 is free." >&2
    cat "$log" >&2
    return 1
}

teardown() {
    if [[ -n ${test_proxy_pid:-} ]]; then
        kill "$test_proxy_pid" 2>/dev/null || true
        wait "$test_proxy_pid" || true
    fi
}

@test "connect opens a shell on the authorized development SSH host" {
    if [ "${PHEMERA_TEST_DEV_SSH:-}" != true ]; then
        skip "requires the SSH host from just dev-deps"
    fi

    start_test_proxy
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    project="connect-shell-$BATS_TEST_NUMBER-$$-$RANDOM"
    phemera project create "$project"
    host_key_file=$BATS_TEST_DIRNAME/../../dev/ssh-host/ssh_host_ed25519_key.pub
    asset=$(phemera -o json asset create ssh --project-name "$project" \
        --address 127.0.0.1:2222 --host-key "$(cut -d' ' -f1,2 "$host_key_file")" \
        --user-name phemera --password --label env=dev test-host <<<"phemera")
    asset_id=$(jq -er '.id' <<<"$asset")
    phemera role create --project-name "$project" --asset-labels env=dev operator
    phemera binding create --project-name "$project" --role-name operator --user-name "$PHEMERA_TEST_USER"

    run --separate-stderr timeout 30s phemera connect "$asset_id" <<< 'echo "connected-as-$(id -un)"; exit'
    if [[ $status != 0 || $output != *"connected-as-phemera"* ]]; then
        printf 'phemera connect exited with %s\n%s\n%s\n' "$status" "$stderr" "$output" >&2
        cat "$BATS_TEST_TMPDIR/proxy.log" >&2
        return 1
    fi
}
