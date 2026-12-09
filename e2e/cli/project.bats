bats_require_minimum_version 1.7.0

setup() {
    load common
    isolate
    # The tests share one database, so each one creates a project of its own.
    name=payments-$BATS_TEST_NUMBER
}

@test "project create prints the new project, and project list shows it" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"

    run phemera project create "$name"
    [ "$status" -eq 0 ]
    [[ $output == ?*$'\t'"$name" ]]
    id=${output%%$'\t'*}

    run phemera project list
    [ "$status" -eq 0 ]
    [[ ${lines[0]} == ID*NAME ]]
    grep -qE "^$id +$name\$" <<<"$output"
}

@test "project create and project list print json" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"

    run phemera -o json project create "$name"
    [ "$status" -eq 0 ]
    [ "$(jq -r .name <<<"$output")" = "$name" ]
    id=$(jq -r .id <<<"$output")

    run phemera -o json project list
    [ "$status" -eq 0 ]
    [ "$(jq -r --arg id "$id" '.projects[] | select(.id == $id) | .name' <<<"$output")" = "$name" ]
}

@test "project create gives the creator the role project-administrator, with every permission and no asset rules" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    phemera project create "$name"

    run phemera -o json role list --project-name "$name"
    [ "$status" -eq 0 ]
    [ "$(jq -r '.roles | length' <<<"$output")" = 1 ]
    [ "$(jq -r '.roles[0].name' <<<"$output")" = project-administrator ]
    [ "$(jq -c '.roles[0].permissions' <<<"$output")" = '{"createRoles":true,"escalate":true,"createBindings":true,"bind":true,"createAssets":true,"updateAssetLabels":true}' ]
    [ "$(jq -c '.roles[0].assetRules' <<<"$output")" = '[]' ]

    run phemera -o json binding list --project-name "$name"
    [ "$status" -eq 0 ]
    [ "$(jq -r '.bindings | length' <<<"$output")" = 1 ]
    [ "$(jq -r '.bindings[0].roleName' <<<"$output")" = project-administrator ]
    [ "$(jq -r '.bindings[0].userName' <<<"$output")" = "$PHEMERA_TEST_USER" ]
}

@test "project create fails for a name that another project has" {
    sign_in login "$PHEMERA_TEST_AUTHORITY"
    phemera project create "$name"

    run --separate-stderr phemera project create "$name"
    [ "$status" -eq 1 ]
    [ -z "$output" ]
    [[ $stderr == *"the project name is taken"* ]]
}

@test "project create wants exactly one name" {
    run --separate-stderr phemera project create
    [ "$status" -eq 1 ]
    [[ $stderr == *"want exactly one name"* ]]

    run --separate-stderr phemera project create first second
    [ "$status" -eq 1 ]
    [[ $stderr == *"want exactly one name"* ]]
}

@test "project list wants no arguments" {
    run --separate-stderr phemera project list "$name"
    [ "$status" -eq 1 ]
    [ -z "$output" ]
    [[ $stderr == *"want no arguments"* ]]
}

@test "an unknown project subcommand fails and names a similar one" {
    run --separate-stderr phemera project lsit
    [ "$status" -eq 1 ]
    [[ $stderr == *'unknown command "lsit". Did you mean "list"?'* ]]
}

@test "project without a subcommand prints its subcommands" {
    run phemera project
    [ "$status" -eq 0 ]
    [[ $output == *create*list* ]]
}
