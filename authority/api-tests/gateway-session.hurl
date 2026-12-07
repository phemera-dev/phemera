POST {{authority}}/phemera.authority.v1.LoginService/Login
Content-Type: application/json
{"userName":"{{user}}","password":"{{password}}"}
HTTP 200
[Captures]
token: jsonpath "$.token"

POST {{authority}}/phemera.authority.v1.ProjectService/CreateProject
Authorization: Bearer {{token}}
Content-Type: application/json
{"name":"api-tests-gateway-session"}
HTTP 200

POST {{authority}}/phemera.authority.v1.AssetService/CreateAsset
Authorization: Bearer {{token}}
Content-Type: application/json
{"projectName":"api-tests-gateway-session","name":"bastion","ssh":{"target":{"host":"bastion.example","port":2222,"hostKey":"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"},"login":{"userName":"deploy","password":"gateway-test-password"}}}
HTTP 200
[Captures]
asset_id: jsonpath "$.id"

POST {{authority}}/phemera.authority.v1.TicketService/CreateTicket
Authorization: Bearer {{token}}
Content-Type: application/json
{"assetId":"{{asset_id}}"}
HTTP 200
[Captures]
ticket: jsonpath "$.id"

POST {{authority}}/phemera.authority.v1.GatewaySessionService/PrepareSession
Authorization: Bearer {{token}}
Content-Type: application/json
{"ticket":"{{ticket}}"}
HTTP 404

POST {{internal_authority}}/phemera.authority.v1.GatewaySessionService/PrepareSession
Content-Type: application/json
{"ticket":"{{ticket}}"}
HTTP 200
[Captures]
session: jsonpath "$.sessionId"
[Asserts]
jsonpath "$.host" == "bastion.example"
jsonpath "$.port" == 2222
jsonpath "$.userName" == "deploy"
jsonpath "$.hostKey" == "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"
body not contains "gateway-test-password"

POST {{internal_authority}}/phemera.authority.v1.GatewaySessionService/PrepareSession
Content-Type: application/json
{"ticket":"{{ticket}}"}
HTTP 403
[Asserts]
jsonpath "$.code" == "permission_denied"

POST {{authority}}/phemera.authority.v1.GatewaySessionService/IssueSessionCredential
Authorization: Bearer {{token}}
Content-Type: application/json
{"sessionId":"{{session}}","observedHostKey":"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"}
HTTP 404

POST {{internal_authority}}/phemera.authority.v1.GatewaySessionService/IssueSessionCredential
Content-Type: application/json
{"sessionId":"{{session}}","observedHostKey":"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"}
HTTP 200
[Asserts]
jsonpath "$.password" == "gateway-test-password"

POST {{internal_authority}}/phemera.authority.v1.GatewaySessionService/IssueSessionCredential
Content-Type: application/json
{"sessionId":"{{session}}","observedHostKey":"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
body not contains "gateway-test-password"
