POST {{authority}}/phemera.authority.v1.LoginService/Login
Content-Type: application/json
{"userName":"{{user}}","password":"{{password}}"}
HTTP 200
[Captures]
token: jsonpath "$.token"

POST {{authority}}/phemera.authority.v1.ProjectService/CreateProject
Authorization: Bearer {{token}}
Content-Type: application/json
{"name":"api-tests-worker-session"}
HTTP 200

POST {{authority}}/phemera.authority.v1.AssetService/CreateAsset
Authorization: Bearer {{token}}
Content-Type: application/json
{"projectName":"api-tests-worker-session","name":"bastion","ssh":{"target":{"host":"bastion.example","port":2222,"hostKey":"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"},"login":{"userName":"deploy","password":"worker-test-password"}}}
HTTP 200
[Captures]
asset_id: jsonpath "$.id"

# The user holds only the role project-administrator, which has no asset rule.
POST {{authority}}/phemera.authority.v1.TicketService/CreateTicket
Authorization: Bearer {{token}}
Content-Type: application/json
{"assetId":"{{asset_id}}"}
HTTP 403
[Asserts]
jsonpath "$.code" == "permission_denied"
jsonpath "$.message" == "access to the asset is denied"

POST {{authority}}/phemera.authority.v1.RoleService/CreateRole
Authorization: Bearer {{token}}
Content-Type: application/json
{"projectName":"api-tests-worker-session","name":"operator","assetRules":[{"labelSelector":{}}]}
HTTP 200

POST {{authority}}/phemera.authority.v1.BindingService/CreateBinding
Authorization: Bearer {{token}}
Content-Type: application/json
{"projectName":"api-tests-worker-session","roleName":"operator","userName":"{{user}}"}
HTTP 200
[Captures]
operator_binding_id: jsonpath "$.id"

POST {{authority}}/phemera.authority.v1.TicketService/CreateTicket
Authorization: Bearer {{token}}
Content-Type: application/json
{"assetId":"00000000-0000-4000-8000-000000000000"}
HTTP 403
[Asserts]
jsonpath "$.code" == "permission_denied"
jsonpath "$.message" == "access to the asset is denied"

POST {{authority}}/phemera.authority.v1.TicketService/CreateTicket
Authorization: Bearer {{token}}
Content-Type: application/json
{"assetId":"{{asset_id}}"}
HTTP 200
[Captures]
ticket: jsonpath "$.id"
[Asserts]
jsonpath "$.sessionGatewayAddress" == "127.0.0.1:18443"

# Only the internal listener exposes ticket validation.
POST {{authority}}/phemera.authority.internal.v1.TicketValidationService/CheckTicket
Authorization: Bearer {{token}}
Content-Type: application/json
{"ticket":"{{ticket}}"}
HTTP 404

# Validation leaves the ticket available for PrepareSession.
POST {{internal_authority}}/phemera.authority.internal.v1.TicketValidationService/CheckTicket
Content-Type: application/json
{"ticket":"{{ticket}}"}
HTTP 200
[Asserts]
jsonpath "$.valid" == true

POST {{authority}}/phemera.authority.internal.v1.WorkerSessionService/PrepareSession
Authorization: Bearer {{token}}
Content-Type: application/json
{"ticket":"{{ticket}}"}
HTTP 404

POST {{internal_authority}}/phemera.authority.internal.v1.WorkerSessionService/PrepareSession
Content-Type: application/json
{"ticket":"{{ticket}}"}
HTTP 200
[Asserts]
jsonpath "$.host" == "bastion.example"
jsonpath "$.port" == 2222
jsonpath "$.userName" == "deploy"
jsonpath "$.hostKey" == "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"
body not contains "worker-test-password"

# PrepareSession has redeemed the ticket.
POST {{internal_authority}}/phemera.authority.internal.v1.TicketValidationService/CheckTicket
Content-Type: application/json
{"ticket":"{{ticket}}"}
HTTP 200
[Asserts]
# ProtoJSON can omit a false scalar.
body matches /^\s*\{\s*("valid"\s*:\s*false\s*)?\}\s*$/

POST {{internal_authority}}/phemera.authority.internal.v1.WorkerSessionService/PrepareSession
Content-Type: application/json
{"ticket":"{{ticket}}"}
HTTP 403
[Asserts]
jsonpath "$.code" == "permission_denied"

POST {{authority}}/phemera.authority.internal.v1.WorkerSessionService/IssueSessionCredential
Authorization: Bearer {{token}}
Content-Type: application/json
{"ticket":"{{ticket}}","observedHostKey":"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"}
HTTP 404

POST {{internal_authority}}/phemera.authority.internal.v1.WorkerSessionService/IssueSessionCredential
Content-Type: application/json
{"ticket":"{{ticket}}","observedHostKey":"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"}
HTTP 200
[Asserts]
jsonpath "$.password" == "worker-test-password"

POST {{internal_authority}}/phemera.authority.internal.v1.WorkerSessionService/IssueSessionCredential
Content-Type: application/json
{"ticket":"{{ticket}}","observedHostKey":"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
body not contains "worker-test-password"

POST {{authority}}/phemera.authority.v1.TicketService/CreateTicket
Authorization: Bearer {{token}}
Content-Type: application/json
{"assetId":"{{asset_id}}"}
HTTP 200
[Captures]
unredeemed_ticket: jsonpath "$.id"

POST {{authority}}/phemera.authority.v1.TicketService/CreateTicket
Authorization: Bearer {{token}}
Content-Type: application/json
{"assetId":"{{asset_id}}"}
HTTP 200
[Captures]
redeemed_ticket: jsonpath "$.id"

POST {{internal_authority}}/phemera.authority.internal.v1.WorkerSessionService/PrepareSession
Content-Type: application/json
{"ticket":"{{redeemed_ticket}}"}
HTTP 200

# Check the same unredeemed ticket on both sides of the binding deletion.
POST {{internal_authority}}/phemera.authority.internal.v1.TicketValidationService/CheckTicket
Content-Type: application/json
{"ticket":"{{unredeemed_ticket}}"}
HTTP 200
[Asserts]
jsonpath "$.valid" == true

POST {{authority}}/phemera.authority.v1.BindingService/DeleteBinding
Authorization: Bearer {{token}}
Content-Type: application/json
{"projectName":"api-tests-worker-session","bindingId":"{{operator_binding_id}}"}
HTTP 200

POST {{internal_authority}}/phemera.authority.internal.v1.TicketValidationService/CheckTicket
Content-Type: application/json
{"ticket":"{{unredeemed_ticket}}"}
HTTP 200
[Asserts]
# ProtoJSON can omit a false scalar.
body matches /^\s*\{\s*("valid"\s*:\s*false\s*)?\}\s*$/

POST {{internal_authority}}/phemera.authority.internal.v1.WorkerSessionService/PrepareSession
Content-Type: application/json
{"ticket":"{{unredeemed_ticket}}"}
HTTP 403
[Asserts]
jsonpath "$.code" == "permission_denied"
jsonpath "$.message" == "access to the asset is denied"
body not contains "bastion.example"

POST {{internal_authority}}/phemera.authority.internal.v1.WorkerSessionService/IssueSessionCredential
Content-Type: application/json
{"ticket":"{{redeemed_ticket}}","observedHostKey":"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"}
HTTP 403
[Asserts]
jsonpath "$.code" == "permission_denied"
jsonpath "$.message" == "access to the asset is denied"
body not contains "worker-test-password"
