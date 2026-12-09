POST {{authority}}/phemera.authority.v1.LoginService/Login
Content-Type: application/json
{"userName": "{{user}}", "password": "{{password}}"}
HTTP 200
[Captures]
token: jsonpath "$.token"

POST {{authority}}/phemera.authority.v1.ProjectService/CreateProject
Content-Type: application/json
Authorization: Bearer {{token}}
{"name": "api-tests-permissions"}
HTTP 200

POST {{authority}}/phemera.authority.v1.RoleService/CreateRole
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-permissions", "name": "asset-author", "permissions": {"createAssets": true}}
HTTP 200

POST {{authority}}/phemera.authority.v1.BindingService/CreateBinding
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-permissions", "roleName": "asset-author", "userName": "{{user}}"}
HTTP 200
[Captures]
author_binding_id: jsonpath "$.id"

POST {{authority}}/phemera.authority.v1.BindingService/ListBindings
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-permissions"}
HTTP 200
[Captures]
administrator_binding_id: jsonpath "$.bindings[1].id"
[Asserts]
jsonpath "$.bindings[1].roleName" == "project-administrator"

# From here on the user holds only the role asset-author in the project.
POST {{authority}}/phemera.authority.v1.BindingService/DeleteBinding
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-permissions", "bindingId": "{{administrator_binding_id}}"}
HTTP 200

POST {{authority}}/phemera.authority.v1.AssetService/CreateAsset
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-permissions", "name": "bastion", "ssh": {"target": {"host": "bastion.example", "port": 22, "hostKey": "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"}, "login": {"userName": "deploy", "password": "the password of deploy"}}}
HTTP 200

POST {{authority}}/phemera.authority.v1.AssetService/CreateAsset
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-permissions", "name": "labeled-bastion", "labels": {"env": "prod"}, "ssh": {"target": {"host": "bastion.example", "port": 22, "hostKey": "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"}, "login": {"userName": "deploy", "password": "the password of deploy"}}}
HTTP 403
[Asserts]
jsonpath "$.code" == "permission_denied"
jsonpath "$.message" == "permission denied"

POST {{authority}}/phemera.authority.v1.RoleService/CreateRole
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-permissions", "name": "operator"}
HTTP 403
[Asserts]
jsonpath "$.code" == "permission_denied"
jsonpath "$.message" == "permission denied"

POST {{authority}}/phemera.authority.v1.BindingService/CreateBinding
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-permissions", "roleName": "project-administrator", "userName": "{{user}}"}
HTTP 403
[Asserts]
jsonpath "$.code" == "permission_denied"
jsonpath "$.message" == "permission denied"

POST {{authority}}/phemera.authority.v1.BindingService/CreateBinding
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-permissions", "roleName": "no-such-role", "userName": "no-such-user"}
HTTP 403
[Asserts]
jsonpath "$.code" == "permission_denied"
jsonpath "$.message" == "permission denied"

# From here on the user holds no role in the project.
POST {{authority}}/phemera.authority.v1.BindingService/DeleteBinding
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-permissions", "bindingId": "{{author_binding_id}}"}
HTTP 200

POST {{authority}}/phemera.authority.v1.AssetService/CreateAsset
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-permissions", "name": "second-bastion", "ssh": {"target": {"host": "bastion.example", "port": 22, "hostKey": "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"}, "login": {"userName": "deploy", "password": "the password of deploy"}}}
HTTP 403
[Asserts]
jsonpath "$.code" == "permission_denied"
jsonpath "$.message" == "permission denied"

POST {{authority}}/phemera.authority.v1.AssetService/ListAssets
Content-Type: application/json
Authorization: Bearer {{token}}
{"projectName": "api-tests-permissions"}
HTTP 200
[Asserts]
jsonpath "$.assets" count == 1
