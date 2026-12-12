POST {{authority}}/phemera.authority.v1.RoleService/CreateRole
Content-Type: application/json
{"projectName": "api-tests-roles", "name": "operator"}
HTTP 401
[Asserts]
jsonpath "$.code" == "unauthenticated"
jsonpath "$.message" == "not signed in"

POST {{authority}}/phemera.authority.v1.RoleService/ListRoles
Content-Type: application/json
{"projectName": "api-tests-roles"}
HTTP 401
[Asserts]
jsonpath "$.code" == "unauthenticated"
jsonpath "$.message" == "not signed in"

POST {{authority}}/phemera.authority.v1.LoginService/Login
Content-Type: application/json
{"userName": "{{user}}", "password": "{{password}}"}
HTTP 200
[Captures]
token: jsonpath "$.token"

POST {{authority}}/phemera.authority.v1.RoleService/CreateRole
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-roles", "name": "operator"}
HTTP 403
[Asserts]
jsonpath "$.code" == "permission_denied"
jsonpath "$.message" == "permission denied"

POST {{authority}}/phemera.authority.v1.RoleService/ListRoles
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-roles"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "project not found"

POST {{authority}}/phemera.authority.v1.ProjectService/CreateProject
Content-Type: application/json
Authorization: Bearer {{token}}
{"name": "api-tests-roles"}
HTTP 200
[Captures]
project_id: jsonpath "$.id"

POST {{authority}}/phemera.authority.v1.RoleService/ListRoles
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-roles"}
HTTP 200
[Asserts]
jsonpath "$.roles" count == 1
jsonpath "$.roles[0].name" == "project-administrator"

POST {{authority}}/phemera.authority.v1.RoleService/CreateRole
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-roles", "name": "Operator"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" contains "must start with a lowercase letter"

POST {{authority}}/phemera.authority.v1.RoleService/CreateRole
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-roles", "name": "operator", "permisions": {"createRoles": true}}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" contains "permisions"

POST {{authority}}/phemera.authority.v1.RoleService/CreateRole
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-roles", "name": "operator", "permissions": {"createRoles": true, "bind": true}}
HTTP 200
[Captures]
operator_id: jsonpath "$.id"
[Asserts]
jsonpath "$.id" matches "^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$"
jsonpath "$.projectId" == "{{project_id}}"
jsonpath "$.name" == "operator"
jsonpath "$.permissions.createRoles" == true
jsonpath "$.permissions.bind" == true
jsonpath "$.permissions.escalate" not exists
jsonpath "$.permissions.createBindings" not exists

POST {{authority}}/phemera.authority.v1.RoleService/CreateRole
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-roles", "name": "operator"}
HTTP 409
[Asserts]
jsonpath "$.code" == "already_exists"
jsonpath "$.message" == "the role name is taken"

POST {{authority}}/phemera.authority.v1.RoleService/CreateRole
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-roles", "name": "prod-operator", "assetRules": [{"labelSelector": {"matchLabels": {"env": "prod", "team": "payments"}}}, {"labelSelector": {"matchLabels": {"canary": ""}}}]}
HTTP 200
[Asserts]
jsonpath "$.assetRules" count == 2
jsonpath "$.assetRules[0].labelSelector.matchLabels.env" == "prod"
jsonpath "$.assetRules[0].labelSelector.matchLabels.team" == "payments"
jsonpath "$.assetRules[1].labelSelector.matchLabels.canary" == ""

# A rule with an empty label selector selects every asset of the project.
POST {{authority}}/phemera.authority.v1.RoleService/CreateRole
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-roles", "name": "every-asset", "assetRules": [{"labelSelector": {}}]}
HTTP 200
[Asserts]
jsonpath "$.assetRules" count == 1
jsonpath "$.assetRules[0].labelSelector" exists
jsonpath "$.assetRules[0].labelSelector.matchLabels" not exists

POST {{authority}}/phemera.authority.v1.RoleService/CreateRole
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-roles", "name": "no-selector", "assetRules": [{}]}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" contains "asset_rules[0].label_selector: value is required"

POST {{authority}}/phemera.authority.v1.RoleService/CreateRole
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-roles", "name": "no-selector", "assetRules": [{"labelSelector": null}]}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" contains "asset_rules[0].label_selector: value is required"

# The refused requests created no role, so the name is still free.
POST {{authority}}/phemera.authority.v1.RoleService/CreateRole
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-roles", "name": "no-selector"}
HTTP 200
[Asserts]
jsonpath "$.assetRules" not exists

POST {{authority}}/phemera.authority.v1.RoleService/CreateRole
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-roles", "name": "bad-label", "assetRules": [{"labelSelector": {"matchLabels": {"my env": "prod"}}}]}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" contains "asset_rules[0].label_selector.match_labels"

POST {{authority}}/phemera.authority.v1.RoleService/ListRoles
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-roles"}
HTTP 200
[Asserts]
jsonpath "$.roles" count == 5
jsonpath "$.roles[0].name" == "every-asset"
jsonpath "$.roles[0].assetRules" count == 1
jsonpath "$.roles[0].assetRules[0].labelSelector" exists
jsonpath "$.roles[0].assetRules[0].labelSelector.matchLabels" not exists
jsonpath "$.roles[1].name" == "no-selector"
jsonpath "$.roles[1].assetRules" not exists
jsonpath "$.roles[2].id" == "{{operator_id}}"
jsonpath "$.roles[2].projectId" == "{{project_id}}"
jsonpath "$.roles[2].name" == "operator"
jsonpath "$.roles[2].permissions.createRoles" == true
jsonpath "$.roles[2].permissions.bind" == true
jsonpath "$.roles[2].permissions.escalate" not exists
jsonpath "$.roles[2].permissions.createBindings" not exists
jsonpath "$.roles[3].name" == "prod-operator"
jsonpath "$.roles[3].assetRules" count == 2
jsonpath "$.roles[3].assetRules[0].labelSelector.matchLabels.env" == "prod"
jsonpath "$.roles[3].assetRules[0].labelSelector.matchLabels.team" == "payments"
jsonpath "$.roles[3].assetRules[1].labelSelector.matchLabels.canary" == ""
jsonpath "$.roles[4].name" == "project-administrator"
