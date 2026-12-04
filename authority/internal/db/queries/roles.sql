-- name: InsertRole :exec
INSERT INTO roles (id, project_id, name, create_roles, escalate, create_bindings, bind, asset_rules)
VALUES (@id, @project_id, @name, @create_roles, @escalate, @create_bindings, @bind, @asset_rules);

-- name: GetRoleByName :one
SELECT id, project_id, name, create_roles, escalate, create_bindings, bind, asset_rules
FROM roles
WHERE project_id = @project_id AND lower(name) = lower(@name);

-- name: ListRolesOfProject :many
SELECT id, project_id, name, create_roles, escalate, create_bindings, bind, asset_rules
FROM roles
WHERE project_id = @project_id
ORDER BY lower(name);
