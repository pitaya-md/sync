-- name: SaveGitHubConnection :execrows
INSERT INTO github_connections (user_id, github_id, login)
VALUES (@user_id, @github_id, @login)
ON CONFLICT (user_id) DO UPDATE SET login = EXCLUDED.login, connected_at = now()
WHERE github_connections.github_id = EXCLUDED.github_id;

-- name: DeleteGitHubConnection :exec
DELETE FROM github_connections WHERE user_id = @user_id;

-- name: GetProfile :one
SELECT g.github_id, g.login, g.connected_at,
    COALESCE(p.enabled, false)::boolean AS enabled, COALESCE(p.bio, '')::text AS bio, COALESCE(p.site, '')::text AS site
FROM github_connections g
LEFT JOIN public_profiles p ON p.user_id = g.user_id
WHERE g.user_id = @user_id;

-- name: SaveProfile :exec
INSERT INTO public_profiles (user_id, enabled, bio, site)
VALUES (@user_id, @enabled, @bio, @site)
ON CONFLICT (user_id) DO UPDATE SET enabled = EXCLUDED.enabled, bio = EXCLUDED.bio, site = EXCLUDED.site;

-- name: GetPublishedProfile :one
SELECT g.github_id, g.login, u.display_name, u.avatar_key, p.bio, p.site
FROM (
    SELECT * FROM github_connections WHERE lower(login) = lower(@login::text) ORDER BY connected_at DESC LIMIT 1
) g
JOIN public_profiles p ON p.user_id = g.user_id AND p.enabled
JOIN users u ON u.id = g.user_id;
