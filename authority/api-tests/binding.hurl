POST {{authority}}/phemera.authority.v1.BindingService/CreateBinding
Content-Type: application/json
{"projectName": "api-tests-bindings", "roleName": "operator", "userName": "{{user}}"}
HTTP 401
[Asserts]
jsonpath "$.code" == "unauthenticated"
jsonpath "$.message" == "not signed in"

POST {{authority}}/phemera.authority.v1.BindingService/ListBindings
Content-Type: application/json
{"projectName": "api-tests-bindings"}
HTTP 401
[Asserts]
jsonpath "$.code" == "unauthenticated"
jsonpath "$.message" == "not signed in"

POST {{authority}}/phemera.authority.v1.BindingService/DeleteBinding
Content-Type: application/json
{"projectName": "api-tests-bindings", "bindingId": "5b0e7c1a-3f52-4d0c-9a41-6f2d8c7e9b13"}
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

POST {{authority}}/phemera.authority.v1.BindingService/CreateBinding
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-bindings", "roleName": "operator", "userName": "{{user}}"}
HTTP 403
[Asserts]
jsonpath "$.code" == "permission_denied"
jsonpath "$.message" == "permission denied"

POST {{authority}}/phemera.authority.v1.BindingService/ListBindings
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-bindings"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "project not found"

POST {{authority}}/phemera.authority.v1.BindingService/DeleteBinding
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-bindings", "bindingId": "5b0e7c1a-3f52-4d0c-9a41-6f2d8c7e9b13"}
HTTP 403
[Asserts]
jsonpath "$.code" == "permission_denied"
jsonpath "$.message" == "permission denied"

POST {{authority}}/phemera.authority.v1.ProjectService/CreateProject
Content-Type: application/json
Authorization: Bearer {{token}}
{"name": "api-tests-bindings"}
HTTP 200
[Captures]
project_id: jsonpath "$.id"

POST {{authority}}/phemera.authority.v1.BindingService/CreateBinding
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-bindings", "roleName": "operator", "userName": "{{user}}"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "role not found"

POST {{authority}}/phemera.authority.v1.RoleService/CreateRole
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-bindings", "name": "operator"}
HTTP 200

POST {{authority}}/phemera.authority.v1.BindingService/CreateBinding
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-bindings", "roleName": "operator", "userName": "nobody"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "user not found"

POST {{authority}}/phemera.authority.v1.BindingService/CreateBinding
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-bindings", "roleName": "Operator", "userName": "{{user}}"}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_argument"
jsonpath "$.message" contains "must start with a lowercase letter"

POST {{authority}}/phemera.authority.v1.BindingService/CreateBinding
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-bindings", "roleName": "operator", "userName": "{{user}}"}
HTTP 200
[Captures]
binding_id: jsonpath "$.id"
[Asserts]
jsonpath "$.id" matches "^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$"
jsonpath "$.projectId" == "{{project_id}}"
jsonpath "$.roleName" == "operator"
jsonpath "$.userName" == "{{user}}"

POST {{authority}}/phemera.authority.v1.BindingService/CreateBinding
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-bindings", "roleName": "operator", "userName": "{{user}}"}
HTTP 409
[Asserts]
jsonpath "$.code" == "already_exists"
jsonpath "$.message" == "the user already has the role"

POST {{authority}}/phemera.authority.v1.BindingService/ListBindings
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-bindings"}
HTTP 200
[Asserts]
jsonpath "$.bindings" count == 2
jsonpath "$.bindings[0].id" == "{{binding_id}}"
jsonpath "$.bindings[0].projectId" == "{{project_id}}"
jsonpath "$.bindings[0].roleName" == "operator"
jsonpath "$.bindings[0].userName" == "{{user}}"
jsonpath "$.bindings[1].roleName" == "project-administrator"

POST {{authority}}/phemera.authority.v1.BindingService/DeleteBinding
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-bindings", "bindingId": "5b0e7c1a-3f52-4d0c-9a41-6f2d8c7e9b13"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "binding not found"

POST {{authority}}/phemera.authority.v1.ProjectService/CreateProject
Content-Type: application/json
Authorization: Bearer {{token}}
{"name": "api-tests-bindings-other"}
HTTP 200

# A binding can only be deleted through the project it belongs to.
POST {{authority}}/phemera.authority.v1.BindingService/DeleteBinding
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-bindings-other", "bindingId": "{{binding_id}}"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "binding not found"

POST {{authority}}/phemera.authority.v1.BindingService/DeleteBinding
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-bindings", "bindingId": "{{binding_id}}"}
HTTP 200

POST {{authority}}/phemera.authority.v1.BindingService/ListBindings
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-bindings"}
HTTP 200
[Asserts]
jsonpath "$.bindings" count == 1
jsonpath "$.bindings[0].roleName" == "project-administrator"
