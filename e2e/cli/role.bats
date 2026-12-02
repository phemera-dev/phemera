bats_require_minimum_version 1.7.0

setup() {
    load common
    isolate
    # The tests share one database, so each one creates a project of its own.
    project=roles-$BATS_TEST_NUMBER
}

@test "role create prints the ID and the name of the new role" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    phemera project create "$project"

    run phemera role create --project-name "$project" operator
    [ "$status" -eq 0 ]
    [[ $output == ?*$'\t'operator ]]
}

@test "role create gives the role the permission of each flag and no other" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    phemera project create "$project"

    while read -r flag field; do
        run phemera -o json role create --project-name "$project" "$flag" "role$flag"
        [ "$status" -eq 0 ]
        [ "$(jq -c '.permissions | map_values(select(.)) | keys' <<<"$output")" = "[\"$field\"]" ]
    done <<'FLAGS'
--create-roles createRoles
--escalate escalate
--create-bindings createBindings
--bind bind
FLAGS
}

@test "role create without a permission flag creates a role without permissions" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    phemera project create "$project"
    project_id=$(phemera -o json project list | jq -r --arg name "$project" '.projects[] | select(.name == $name) | .id')

    run phemera -o json role create --project-name "$project" operator
    [ "$status" -eq 0 ]
    [ "$(jq -r .name <<<"$output")" = operator ]
    [ "$(jq -r .projectId <<<"$output")" = "$project_id" ]
    [ "$(jq -c .permissions <<<"$output")" = '{"createRoles":false,"escalate":false,"createBindings":false,"bind":false}' ]
}

@test "role create without an asset flag creates a role without asset rules" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    phemera project create "$project"

    run phemera -o json role create --project-name "$project" operator
    [ "$status" -eq 0 ]
    [ "$(jq -c .assetRules <<<"$output")" = '[]' ]
}

@test "role create gives the role one asset rule for each --asset-labels, with all of its labels" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    phemera project create "$project"

    run phemera -o json role create --project-name "$project" --asset-labels env=prod,team=payments --asset-labels canary= operator
    [ "$status" -eq 0 ]
    [ "$(jq -c .assetRules <<<"$output")" = '[{"labelSelector":{"matchLabels":{"env":"prod","team":"payments"}}},{"labelSelector":{"matchLabels":{"canary":""}}}]' ]
}

@test "role create --all-assets gives the role an asset rule with an empty label selector" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    phemera project create "$project"

    run phemera -o json role create --project-name "$project" --all-assets operator
    [ "$status" -eq 0 ]
    [ "$(jq -c .assetRules <<<"$output")" = '[{"labelSelector":{"matchLabels":{}}}]' ]
}

@test "role create refuses an empty --asset-labels and creates no role" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    phemera project create "$project"

    run --separate-stderr phemera role create --project-name "$project" --asset-labels "" operator
    [ "$status" -eq 1 ]
    [ -z "$output" ]
    [[ $stderr == *"--asset-labels: want at least one label like key=value, or --all-assets for every asset"* ]]

    # The name is still free.
    run phemera role create --project-name "$project" operator
    [ "$status" -eq 0 ]
}

@test "role create fails for an --asset-labels that the authority refuses" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    phemera project create "$project"

    run --separate-stderr phemera role create --project-name "$project" --asset-labels "my env=prod" operator
    [ "$status" -eq 1 ]
    [ -z "$output" ]
    [[ $stderr == *match_labels* ]]
}

@test "role create fails for a name that another role of the project has" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    phemera project create "$project"
    phemera role create --project-name "$project" operator

    run --separate-stderr phemera role create --project-name "$project" operator
    [ "$status" -eq 1 ]
    [ -z "$output" ]
    [[ $stderr == *"the role name is taken"* ]]
}

@test "role create fails for a project that doesn't exist" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"

    run --separate-stderr phemera role create --project-name "$project" operator
    [ "$status" -eq 1 ]
    [ -z "$output" ]
    [[ $stderr == *"project not found"* ]]
}

@test "role create wants exactly one name" {
    run --separate-stderr phemera role create --project-name "$project"
    [ "$status" -eq 1 ]
    [[ $stderr == *"want exactly one name"* ]]

    run --separate-stderr phemera role create --project-name "$project" first second
    [ "$status" -eq 1 ]
    [[ $stderr == *"want exactly one name"* ]]
}

@test "role create wants a project" {
    run --separate-stderr phemera role create operator
    [ "$status" -eq 1 ]
    [[ $stderr == *'Required flag "project-name" not set'* ]]
}
