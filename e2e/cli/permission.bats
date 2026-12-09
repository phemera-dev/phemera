bats_require_minimum_version 1.7.0

setup() {
    load common
    isolate
    # The tests share one database, so each one creates a project of its own.
    project=permissions-$BATS_TEST_NUMBER
    host_key=$(cut -d' ' -f1,2 "$BATS_TEST_DIRNAME/../../dev/ssh-host/ssh_host_ed25519_key.pub")
    asset=(--project-name "$project" --address bastion.example --host-key "$host_key" --user-name phemera --password)
}

delete_own_project_administrator_binding() {
    local administrator_binding_id
    administrator_binding_id=$(phemera -o json binding list --project-name "$project" | jq -r '.bindings[] | select(.roleName == "project-administrator") | .id')
    phemera binding delete --project-name "$project" "$administrator_binding_id"
}

@test "role create, asset create ssh and binding create fail with permission_denied for a user without a role in the project" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    phemera project create "$project"
    delete_own_project_administrator_binding

    run --separate-stderr phemera role create --project-name "$project" operator
    [ "$status" -eq 1 ]
    [ -z "$output" ]
    [[ $stderr == *"permission_denied: permission denied"* ]]

    run --separate-stderr phemera asset create ssh "${asset[@]}" bastion <<<"the password"
    [ "$status" -eq 1 ]
    [ -z "$output" ]
    [[ $stderr == *"permission_denied: permission denied"* ]]

    run --separate-stderr phemera binding create --project-name "$project" --role-name project-administrator --user-name "$PHEMERA_TEST_USER"
    [ "$status" -eq 1 ]
    [ -z "$output" ]
    [[ $stderr == *"permission_denied: permission denied"* ]]

    run phemera -o json role list --project-name "$project"
    [ "$(jq -r '.roles | length' <<<"$output")" = 1 ]
    run phemera -o json asset list --project-name "$project"
    [ "$(jq -r '.assets | length' <<<"$output")" = 0 ]
    run phemera -o json binding list --project-name "$project"
    [ "$(jq -r '.bindings | length' <<<"$output")" = 0 ]
}

@test "binding create fails with permission_denied for a role and a user that don't exist, for a user without a role in the project" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    phemera project create "$project"
    delete_own_project_administrator_binding

    run --separate-stderr phemera binding create --project-name "$project" --role-name auditor --user-name nobody
    [ "$status" -eq 1 ]
    [ -z "$output" ]
    [[ $stderr == *"permission_denied: permission denied"* ]]
}

@test "asset create ssh works for a user whose only role has create-assets, and role create fails" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    phemera project create "$project"
    phemera role create --project-name "$project" --create-assets asset-author
    phemera binding create --project-name "$project" --role-name asset-author --user-name "$PHEMERA_TEST_USER"
    delete_own_project_administrator_binding

    run phemera asset create ssh "${asset[@]}" bastion <<<"the password"
    [ "$status" -eq 0 ]
    [[ $output == ?*$'\t'bastion ]]

    run --separate-stderr phemera role create --project-name "$project" operator
    [ "$status" -eq 1 ]
    [[ $stderr == *"permission_denied: permission denied"* ]]
}

@test "asset create ssh with --label fails for a user whose only role has create-assets" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    phemera project create "$project"
    phemera role create --project-name "$project" --create-assets asset-author
    phemera binding create --project-name "$project" --role-name asset-author --user-name "$PHEMERA_TEST_USER"
    delete_own_project_administrator_binding

    run --separate-stderr phemera asset create ssh "${asset[@]}" --label env=prod bastion <<<"the password"
    [ "$status" -eq 1 ]
    [ -z "$output" ]
    [[ $stderr == *"permission_denied: permission denied"* ]]
}

@test "asset create ssh with --label works for a user whose only role has create-assets and update-asset-labels" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    phemera project create "$project"
    phemera role create --project-name "$project" --create-assets --update-asset-labels asset-author
    phemera binding create --project-name "$project" --role-name asset-author --user-name "$PHEMERA_TEST_USER"
    delete_own_project_administrator_binding

    run phemera asset create ssh "${asset[@]}" --label env=prod bastion <<<"the password"
    [ "$status" -eq 0 ]
    [[ $output == ?*$'\t'bastion ]]
}

@test "role create works for a user whose only role has create-roles and escalate, and binding create fails" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    phemera project create "$project"
    phemera role create --project-name "$project" --create-roles --escalate role-author
    phemera binding create --project-name "$project" --role-name role-author --user-name "$PHEMERA_TEST_USER"
    delete_own_project_administrator_binding

    run phemera role create --project-name "$project" --bind operator
    [ "$status" -eq 0 ]
    [[ $output == ?*$'\t'operator ]]

    run --separate-stderr phemera binding create --project-name "$project" --role-name operator --user-name "$PHEMERA_TEST_USER"
    [ "$status" -eq 1 ]
    [[ $stderr == *"permission_denied: permission denied"* ]]
}

@test "binding create works for a user whose only role has create-bindings and bind, and asset create ssh fails" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    phemera project create "$project"
    phemera role create --project-name "$project" --create-bindings --bind binder
    phemera role create --project-name "$project" operator
    phemera binding create --project-name "$project" --role-name binder --user-name "$PHEMERA_TEST_USER"
    delete_own_project_administrator_binding

    run phemera binding create --project-name "$project" --role-name operator --user-name "$PHEMERA_TEST_USER"
    [ "$status" -eq 0 ]
    [[ $output == ?*$'\t'operator$'\t'$PHEMERA_TEST_USER ]]

    run --separate-stderr phemera asset create ssh "${asset[@]}" bastion <<<"the password"
    [ "$status" -eq 1 ]
    [[ $stderr == *"permission_denied: permission denied"* ]]
}

@test "binding delete fails with permission_denied for a user whose only role has create-bindings, also for a binding that doesn't exist" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    phemera project create "$project"
    phemera role create --project-name "$project" --create-bindings binding-author
    id=$(phemera -o json binding create --project-name "$project" --role-name binding-author --user-name "$PHEMERA_TEST_USER" | jq -r .id)
    delete_own_project_administrator_binding

    run --separate-stderr phemera binding delete --project-name "$project" "$id"
    [ "$status" -eq 1 ]
    [ -z "$output" ]
    [[ $stderr == *"permission_denied: permission denied"* ]]

    run --separate-stderr phemera binding delete --project-name "$project" 5b0e7c1a-3f52-4d0c-9a41-6f2d8c7e9b13
    [ "$status" -eq 1 ]
    [ -z "$output" ]
    [[ $stderr == *"permission_denied: permission denied"* ]]

    run phemera -o json binding list --project-name "$project"
    [ "$(jq -r '.bindings | length' <<<"$output")" = 1 ]
    [ "$(jq -r '.bindings[0].id' <<<"$output")" = "$id" ]
}

@test "binding delete works for a user whose only role has create-bindings and bind" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    phemera project create "$project"
    phemera role create --project-name "$project" --create-bindings --bind binder
    id=$(phemera -o json binding create --project-name "$project" --role-name binder --user-name "$PHEMERA_TEST_USER" | jq -r .id)
    delete_own_project_administrator_binding

    run phemera binding delete --project-name "$project" "$id"
    [ "$status" -eq 0 ]
    [ -z "$output" ]

    run phemera -o json binding list --project-name "$project"
    [ "$(jq -r '.bindings | length' <<<"$output")" = 0 ]
}
