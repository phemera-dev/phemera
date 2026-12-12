-- name: InsertRole :exec
INSERT INTO roles (id, project_id, name, create_roles, escalate, create_bindings, bind, create_assets, update_asset_labels, asset_rules)
VALUES (@id, @project_id, @name, @create_roles, @escalate, @create_bindings, @bind, @create_assets, @update_asset_labels, @asset_rules);

-- name: GetRoleByName :one
SELECT id, project_id, name, create_roles, escalate, create_bindings, bind, create_assets, update_asset_labels, asset_rules
FROM roles
WHERE project_id = @project_id AND lower(name) = lower(@name);

-- name: ListRolesOfProject :many
SELECT id, project_id, name, create_roles, escalate, create_bindings, bind, create_assets, update_asset_labels, asset_rules
FROM roles
WHERE project_id = @project_id
ORDER BY lower(name);

-- name: ListRolesOfUserInProject :many
SELECT roles.id, roles.project_id, roles.name, roles.create_roles, roles.escalate, roles.create_bindings, roles.bind, roles.create_assets, roles.update_asset_labels, roles.asset_rules
FROM roles
JOIN bindings ON bindings.project_id = roles.project_id AND bindings.role_id = roles.id
WHERE bindings.project_id = @project_id AND bindings.user_id = @user_id
ORDER BY lower(roles.name);
