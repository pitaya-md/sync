//go:build e2e

package e2e

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func addMember(t *testing.T, owner *client, vaultID string, member *client, role string) {
	t.Helper()
	status, body, _ := owner.do("POST", "/vaults/v1/"+vaultID+"/invites/", map[string]string{"invitee_email": member.email, "role": role})
	token, _ := jsonMap(body)["invite_token"].(string)
	if status != 201 || token == "" {
		t.Fatalf("invite %s: %d %s", member.email, status, body)
	}
	status, body, _ = member.do("POST", "/vaults/v1/invites/accept", map[string]string{"token": token})
	if status != 200 {
		t.Fatalf("accept %s: %d %s", member.email, status, body)
	}
}

func listPaths(c *client, base, vaultID string) []string {
	_, body, _ := c.doOn(base, "GET", "/sync/v1/vaults/"+vaultID+"/files/list", nil, nil)
	var paths []string
	for _, f := range jsonList(body) {
		paths = append(paths, f["file_path"].(string))
	}
	return paths
}

func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}

func TestGroupsAndPathAccess(t *testing.T) {
	check := checker(t)
	alice := newUser(t, urlA, "Accessowner")
	bob := newUser(t, urlB, "Accesseditor")
	carol := newUser(t, urlA, "Accessviewer")
	vaultID := createVault(t, alice, "Access")
	addMember(t, alice, vaultID, bob, "editor")
	addMember(t, alice, vaultID, carol, "viewer")
	base := "/sync/v1/vaults/" + vaultID
	for _, p := range []string{"open.md", "team/a.md", "restricted/secret.md", "restricted/sub/deep.md"} {
		status, body, _ := alice.upload(urlA, vaultID, p, []byte(p))
		check("seed "+p, status == 201, status, string(body))
	}

	bobSSE := openSSE(bob, urlB, vaultID)
	status, body, _ := alice.do("PUT", "/vaults/v1/"+vaultID+"/access", map[string]any{"path": "restricted/", "restricted": true, "entries": []any{}})
	check("owner restricts a folder", status == 200 && jsonMap(body)["restricted"] == true, status, string(body))
	changed := bobSSE.waitFor("access_changed", 5*time.Second)
	check("access_changed reaches a member on the other instance", changed != nil, changed)

	ok := eventually(3*time.Second, func() bool {
		paths := listPaths(bob, urlB, vaultID)
		return contains(paths, "open.md") && !contains(paths, "restricted/secret.md") && !contains(paths, "restricted/sub/deep.md")
	})
	check("restricted folder is hidden from an editor", ok, listPaths(bob, urlB, vaultID))
	status, _, _ = bob.doOn(urlB, "GET", base+"/files?path="+url.QueryEscape("restricted/secret.md"), nil, nil)
	check("restricted download denied", status == 403, status)
	status, _, _ = bob.upload(urlB, vaultID, "restricted/new.md", []byte("x"))
	check("restricted upload denied", status == 403, status)

	status, _, _ = bob.do("GET", "/vaults/v1/"+vaultID+"/access", nil)
	check("editors cannot read access rules", status == 403, status)
	status, _, _ = bob.do("POST", "/vaults/v1/"+vaultID+"/groups", map[string]any{"name": "Nope"})
	check("editors cannot create groups", status == 403, status)

	status, body, _ = alice.do("POST", "/vaults/v1/"+vaultID+"/groups", map[string]any{"name": "Writers", "member_ids": []string{bob.userID}})
	group := jsonMap(body)
	groupID, _ := group["id"].(string)
	check("owner creates group", status == 201 && groupID != "" && len(group["member_ids"].([]any)) == 1, status, string(body))
	status, body, _ = alice.do("POST", "/vaults/v1/"+vaultID+"/groups", map[string]any{"name": "writers"})
	check("group names are unique per vault", status == 409 && jsonMap(body)["code"] == "group_name_taken", status, string(body))
	status, body, _ = bob.do("GET", "/vaults/v1/"+vaultID+"/groups", nil)
	check("members list groups", status == 200 && strings.Contains(string(body), "Writers"), status, string(body))

	status, _, _ = alice.do("PUT", "/vaults/v1/"+vaultID+"/access", map[string]any{"path": "restricted/", "restricted": true, "entries": []map[string]any{
		{"principal_type": "group", "principal_id": groupID, "level": "edit"},
	}})
	check("group granted edit on restricted folder", status == 200, status)
	status, body, _ = alice.do("PUT", "/vaults/v1/"+vaultID+"/access", map[string]any{"path": "restricted/sub/", "restricted": true, "entries": []any{}})
	check("nested restriction inside a granted folder", status == 200, status, string(body))
	ok = eventually(3*time.Second, func() bool {
		paths := listPaths(bob, urlB, vaultID)
		return contains(paths, "restricted/secret.md") && !contains(paths, "restricted/sub/deep.md")
	})
	check("group grant gives access, nested restriction still hides", ok, listPaths(bob, urlB, vaultID))
	status, _, _ = bob.upload(urlB, vaultID, "restricted/new.md", []byte("x"))
	check("group member writes in granted folder", status == 201, status)

	var skipped []map[string]string
	alice.upload(urlA, vaultID, "restricted/sub/leak.md", []byte("x"))
	alice.upload(urlA, vaultID, "restricted/visible.md", []byte("x"))
	got := bobSSE.waitMatch(5*time.Second, func(e map[string]string) bool { return strings.Contains(e["data"], "restricted/visible.md") }, &skipped)
	leaked := false
	for _, e := range skipped {
		leaked = leaked || strings.Contains(e["data"], "restricted/sub/")
	}
	check("SSE scope recomputed after access_changed without reconnect", got != nil && !leaked, got, skipped)

	status, _, _ = carol.upload(urlA, vaultID, "team/b.md", []byte("x"))
	check("viewer cannot write by default", status == 403, status)
	status, _, _ = alice.do("PUT", "/vaults/v1/"+vaultID+"/access", map[string]any{"path": "team/", "restricted": false, "entries": []map[string]any{
		{"principal_type": "user", "principal_id": carol.userID, "level": "edit"},
	}})
	check("viewer granted edit on folder", status == 200, status)
	ok = eventually(3*time.Second, func() bool {
		status, _, _ := carol.upload(urlB, vaultID, "team/b.md", []byte("x"))
		return status == 201
	})
	check("viewer with edit entry can write there", ok)
	status, _, _ = carol.upload(urlB, vaultID, "open2.md", []byte("x"))
	check("viewer still read-only elsewhere", status == 403, status)

	_, body, _ = carol.do("GET", "/vaults/v1/"+vaultID+"/overview", nil)
	overview := jsonMap(body)
	myAccess, _ := overview["my_access"].(map[string]any)
	check("viewer overview has compiled my_access and groups, no rules", myAccess["base"] == "view" && myAccess["all"] == false &&
		strings.Contains(string(body), `{"path":"team/","level":"edit"}`) && strings.Contains(string(body), `{"path":"restricted/","level":"none"}`) &&
		overview["access_rules"] == nil && len(overview["groups"].([]any)) == 1, string(body))
	_, body, _ = alice.do("GET", "/vaults/v1/"+vaultID+"/overview", nil)
	overview = jsonMap(body)
	myAccess, _ = overview["my_access"].(map[string]any)
	check("owner overview has access_rules and all access", myAccess["all"] == true && len(overview["access_rules"].([]any)) == 3, string(body))

	status, _, _ = alice.do("POST", base+"/files/rename", map[string]string{"old_path": "restricted/secret.md", "new_path": "archive/secret.md"})
	check("rename out of restricted folder", status == 200, status)
	_, body, _ = alice.do("GET", "/vaults/v1/"+vaultID+"/access", nil)
	check("folder restriction carried to the new folder", strings.Contains(string(body), `"path":"archive/","restricted":true`), string(body))
	ok = eventually(3*time.Second, func() bool {
		return !contains(listPaths(carol, urlB, vaultID), "archive/secret.md") && contains(listPaths(bob, urlB, vaultID), "archive/secret.md")
	})
	check("carried rule keeps the file restricted", ok)

	status, _, _ = alice.do("DELETE", "/vaults/v1/"+vaultID+"/groups/"+groupID, nil)
	check("owner deletes group", status == 204, status)
	ok = eventually(3*time.Second, func() bool { return !contains(listPaths(bob, urlB, vaultID), "restricted/visible.md") })
	check("deleting the group revokes its access", ok)

	ownerSSE := openSSE(alice, urlB, vaultID)
	status, _, _ = alice.do("DELETE", "/vaults/v1/"+vaultID+"/members/"+carol.userID, nil)
	check("owner removes viewer", status == 204, status)
	check("member removal publishes access_changed", ownerSSE.waitFor("access_changed", 5*time.Second) != nil)
	_, body, _ = alice.do("GET", "/vaults/v1/"+vaultID+"/access", nil)
	check("removing a member drops their entries", !strings.Contains(string(body), carol.userID) && !strings.Contains(string(body), `"path":"team/"`), string(body))
	status, _, _ = alice.do("PATCH", "/vaults/v1/"+vaultID+"/members/"+bob.userID, map[string]string{"role": "viewer"})
	check("role change", status == 200, status)
	check("role change publishes access_changed", ownerSSE.waitFor("access_changed", 5*time.Second) != nil)
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

func b64(b []byte) string {
	return base64.StdEncoding.EncodeToString(b)
}

func authKey() string {
	return base64.RawURLEncoding.EncodeToString(randomBytes(32))
}

func TestKeysPreloginAndReset(t *testing.T) {
	check := checker(t)

	unknown := uniqueEmail("ghost")
	_, body, _ := call(urlA, "POST", "/auth/v1/prelogin", map[string]string{"email": unknown}, nil)
	first := jsonMap(body)
	_, body, _ = call(urlB, "POST", "/auth/v1/prelogin", map[string]string{"email": strings.ToUpper(unknown)}, nil)
	second := jsonMap(body)
	kdf, _ := first["kdf"].(map[string]any)
	check("unknown email gets a deterministic fake salt on every instance", first["kdf_version"] == float64(1) && first["kdf_salt"] != nil &&
		first["kdf_salt"] == second["kdf_salt"] && kdf["algorithm"] == "argon2id" && kdf["memory_kib"] == float64(65536) &&
		kdf["iterations"] == float64(3) && kdf["parallelism"] == float64(1), first, second)

	email := uniqueEmail("kdf")
	salt, pub, wrapped, recovery := randomBytes(16), randomBytes(32), randomBytes(60), randomBytes(60)
	password := authKey()
	status, body := signUp(t, urlA, map[string]string{
		"email": email, "password": password, "display_name": "Kdf", "locale": "en",
		"kdf_salt": b64(salt), "public_key": b64(pub), "encrypted_private_key": b64(wrapped), "recovery_wrapped_private_key": b64(recovery),
	})
	check("register with kdf fields", status == 201, status, string(body))
	_, body, _ = call(urlB, "POST", "/auth/v1/prelogin", map[string]string{"email": email}, nil)
	check("prelogin returns the stored salt", jsonMap(body)["kdf_version"] == float64(1) && jsonMap(body)["kdf_salt"] == b64(salt), string(body))
	user := login(urlB, email, password)
	check("login with derived auth key", user != nil)
	if user == nil {
		return
	}
	_, body, _ = call(urlA, "POST", "/auth/v1/login", map[string]string{"email": email, "password": password, "device_id": user.device, "device_name": "e2e", "device_type": "desktop"}, nil)
	lr := jsonMap(body)
	check("login payload carries kdf and wrapped identity", lr["kdf_version"] == float64(1) && lr["public_key"] == b64(pub) && lr["encrypted_private_key"] == b64(wrapped), string(body))
	_, body, _ = user.do("GET", "/account/v1/me/keys", nil)
	keys := jsonMap(body)
	check("keys endpoint", keys["kdf_version"] == float64(1) && keys["kdf_salt"] == b64(salt) && keys["has_recovery"] == true, string(body))

	status, _, _ = user.do("PUT", "/account/v1/me/password", map[string]string{"current_password": password, "new_password": authKey()})
	check("kdf user must send rewrapped key on password change", status == 400, status)
	newSalt, newWrapped, newPassword := randomBytes(16), randomBytes(60), authKey()
	status, _, _ = user.do("PUT", "/account/v1/me/password", map[string]string{
		"current_password": password, "new_password": newPassword, "kdf_salt": b64(newSalt), "encrypted_private_key": b64(newWrapped),
	})
	check("password change rewraps identity", status == 204, status)
	_, body, _ = call(urlA, "POST", "/auth/v1/prelogin", map[string]string{"email": email}, nil)
	check("prelogin reflects the new salt", jsonMap(body)["kdf_salt"] == b64(newSalt), string(body))
	password = newPassword

	legacyEmail := uniqueEmail("legacykeys")
	status, body = signUp(t, urlA, map[string]string{
		"email": legacyEmail, "password": "password123", "display_name": "Legacykeys", "locale": "en",
	})
	check("legacy register without salt", status == 201, status, string(body))
	legacy := login(urlA, legacyEmail, "password123")
	check("legacy login", legacy != nil)
	if legacy == nil {
		return
	}
	_, body, _ = call(urlA, "POST", "/auth/v1/login", map[string]string{"email": legacy.email, "password": "password123", "device_id": legacy.device, "device_name": "e2e", "device_type": "desktop"}, nil)
	lr = jsonMap(body)
	_, hasPub := lr["public_key"]
	check("legacy login payload", lr["kdf_version"] == float64(0) && hasPub && lr["public_key"] == nil && lr["encrypted_private_key"] == nil, string(body))
	legacy.token, _ = lr["access_token"].(string)

	vaultID := createVault(t, user, "Keys")
	addMember(t, user, vaultID, legacy, "editor")
	status, _, _ = user.do("PUT", "/vaults/v1/"+vaultID+"/keys/me", map[string]string{"encrypted_key": b64(randomBytes(93))})
	check("owner stores own sealed vault key", status == 200, status)
	status, _, _ = user.do("PUT", "/vaults/v1/"+vaultID+"/keys/"+legacy.userID, map[string]string{"encrypted_key": b64(randomBytes(93))})
	check("owner grants legacy member", status == 200, status)
	_, body, _ = user.do("GET", "/vaults/v1/"+vaultID+"/members/", nil)
	check("members expose public keys", strings.Contains(string(body), b64(pub)), string(body))

	ownerSSE := openSSE(user, urlB, vaultID)
	upgradeSalt, upgradePub, upgradeWrapped, upgradePassword := randomBytes(16), randomBytes(32), randomBytes(60), authKey()
	status, _, _ = legacy.do("PUT", "/account/v1/me/keys", map[string]string{
		"current_password": "wrong", "password": upgradePassword,
		"kdf_salt": b64(upgradeSalt), "public_key": b64(upgradePub), "encrypted_private_key": b64(upgradeWrapped),
	})
	check("key upgrade checks current password", status == 401, status)
	status, body, _ = legacy.do("PUT", "/account/v1/me/keys", map[string]string{
		"current_password": "password123", "password": upgradePassword,
		"kdf_salt": b64(upgradeSalt), "public_key": b64(upgradePub), "encrypted_private_key": b64(upgradeWrapped),
	})
	check("legacy account upgrades keys", status == 200 && jsonMap(body)["kdf_version"] == float64(1) && jsonMap(body)["has_recovery"] == false, status, string(body))
	keyChanged := ownerSSE.waitFor("member_key_changed", 5*time.Second)
	check("member_key_changed published across instances", keyChanged != nil && strings.Contains(keyChanged["data"], legacy.userID), keyChanged)
	status, _, _ = legacy.do("GET", "/vaults/v1/"+vaultID+"/keys/me", nil)
	check("stale vault key dropped after identity change", status == 404, status)
	_, body, _ = user.do("GET", "/vaults/v1/"+vaultID+"/keys/pending", nil)
	check("pending list carries identity details", strings.Contains(string(body), `"display_name":"Legacykeys"`) && strings.Contains(string(body), legacy.email) && strings.Contains(string(body), b64(upgradePub)), string(body))
	status, _, _ = call(urlB, "POST", "/auth/v1/token/refresh", map[string]string{"refresh_token": legacy.refresh}, nil)
	check("key upgrade keeps sessions", status == 200, status)
	check("old password no longer works", login(urlA, legacy.email, "password123") == nil)
	check("derived password works", login(urlB, legacy.email, upgradePassword) != nil)
	status, body, _ = legacy.do("PUT", "/account/v1/me/recovery", map[string]string{"recovery_wrapped_private_key": b64(randomBytes(60))})
	check("recovery key stored", status == 200 && jsonMap(body)["has_recovery"] == true, status, string(body))

	status, _, _ = call(urlA, "POST", "/account/v1/password/forgot", map[string]string{"email": email}, nil)
	check("forgot password for kdf user", status == 202, status)
	mail, _ := waitEmail(t, email, "password_reset", 0)
	resetToken := tokenFrom(mail.Text, tokenRe)
	for i := 0; i < 2; i++ {
		status, body, _ = call(urlB, "POST", "/account/v1/password/reset/prepare", map[string]string{"token": resetToken}, nil)
		prepared := jsonMap(body)
		check("reset prepare returns identity without consuming the token", status == 200 && prepared["public_key"] == b64(pub) && prepared["recovery_wrapped_private_key"] == b64(recovery), status, string(body))
	}
	status, _, _ = call(urlA, "POST", "/account/v1/password/reset/prepare", map[string]string{"token": "bogus"}, nil)
	check("reset prepare rejects unknown tokens", status == 404, status)
	resetSalt, resetWrapped, resetPassword := randomBytes(16), randomBytes(60), authKey()
	status, body, _ = call(urlA, "POST", "/account/v1/password/reset", map[string]string{
		"token": resetToken, "password": resetPassword,
		"kdf_salt": b64(resetSalt), "public_key": b64(pub), "encrypted_private_key": b64(resetWrapped),
	}, nil)
	check("reset with kdf fields", status == 200, status, string(body))
	check("login with reset auth key", login(urlB, email, resetPassword) != nil)
	check("previous password rejected", login(urlB, email, password) == nil)
	_, body, _ = call(urlA, "POST", "/auth/v1/prelogin", map[string]string{"email": email}, nil)
	check("prelogin returns the reset salt", jsonMap(body)["kdf_salt"] == b64(resetSalt), string(body))
	owner := login(urlA, email, resetPassword)
	status, _, _ = owner.do("GET", "/vaults/v1/"+vaultID+"/keys/me", nil)
	check("reset with the same identity keeps vault keys", status == 200, status)
}

var teamInviteRe = regexp.MustCompile(`/team-invite/([A-Za-z0-9_\-]+)`)

func TestTeamInviteEmail(t *testing.T) {
	check := checker(t)
	owner := newUser(t, urlA, "TeamOwner")
	guest := newUser(t, urlB, "TeamGuest")
	status, body, _ := owner.do("POST", "/teams/v1/", map[string]string{"name": "Studio"})
	if status != 201 {
		t.Fatalf("create team: %d %s", status, body)
	}
	teamID := jsonMap(body)["id"].(string)
	invite := func(sent int) string {
		status, body, _ := owner.do("POST", "/teams/v1/"+teamID+"/invites/", map[string]string{"invitee_email": guest.email})
		if status != 201 {
			t.Fatalf("invite: %d %s", status, body)
		}
		mail, _ := waitEmail(t, guest.email, "team_invite", sent)
		token := tokenFrom(mail.Text, teamInviteRe)
		if token == "" {
			t.Fatalf("no team invite link in %q", mail.Text)
		}
		return token
	}

	token := invite(0)
	status, page, _ := call(urlB, "GET", "/team-invite/"+token, nil, nil)
	check("landing page opens the app", status == 200 && strings.Contains(string(page), "pitaya://team-invite/"+token+"?server="+url.QueryEscape(urlB)), status)
	status, _, _ = call(urlB, "POST", "/team-invite/"+token+"/decline", url.Values{}, nil)
	check("decline from the page", status == 200, status)
	notice, _ := waitEmail(t, owner.email, "team_invite_declined", 0)
	check("inviter hears about the refusal", strings.Contains(notice.Text, "Studio"), notice.Subject)

	ownerEvents, guestEvents := openStream(owner, urlB+"/account/v1/events"), openStream(guest, urlA+"/account/v1/events")
	token = invite(1)
	check("the guest hears about the invite", guestEvents.waitFor("invites_changed", 5*time.Second) != nil)
	check("the owner hears about the pending invite", ownerEvents.waitFor("team_changed", 5*time.Second) != nil)
	status, body, _ = guest.do("POST", "/teams/v1/invites/accept", map[string]string{"token": token})
	changed := ownerEvents.waitFor("team_changed", 5*time.Second)
	check("the owner hears about the new member on the other instance", strings.Contains(changed["data"], teamID), changed)
	check("the guest hears about the new team", guestEvents.waitFor("teams_changed", 5*time.Second) != nil)
	check("accept by token from another instance", status == 200, status, string(body))
	status, body, _ = guest.do("GET", "/teams/v1/", nil)
	check("team appears for the guest", status == 200 && len(jsonList(body)) == 1, string(body))
}

func TestOnlyOneDeviceCreatesTheMissingIdentity(t *testing.T) {
	check := checker(t)
	address, salt, password := uniqueEmail("nokeys"), randomBytes(16), authKey()
	status, body := signUp(t, urlA, map[string]string{
		"email": address, "password": password, "display_name": "Nokeys", "kdf_salt": b64(salt),
	})
	check("register with the salt only", status == 201, status, string(body))
	account := login(urlA, address, password)
	_, body, _ = account.do("GET", "/account/v1/me/keys", nil)
	keys := jsonMap(body)
	check("the account has a salt and no identity", keys["kdf_version"] == float64(1) && keys["kdf_salt"] == b64(salt) && keys["public_key"] == nil && keys["encrypted_private_key"] == nil, string(body))

	const devices = 6
	type attempt struct {
		status    int
		body      map[string]any
		publicKey string
	}
	attempts := make(chan attempt, devices)
	for device := range devices {
		go func() {
			publicKey := b64(randomBytes(32))
			base := []string{urlA, urlB}[device%2]
			status, body, _ := account.doOn(base, "PUT", "/account/v1/me/keys", map[string]any{
				"only_if_missing": true, "current_password": password, "password": password,
				"kdf_salt": b64(salt), "public_key": publicKey, "encrypted_private_key": b64(randomBytes(60)),
			}, nil)
			attempts <- attempt{status, jsonMap(body), publicKey}
		}()
	}
	var winners []string
	for range devices {
		result := <-attempts
		if result.status == 200 {
			winners = append(winners, result.publicKey)
			continue
		}
		check("the others learn that keys exist", result.status == 409 && result.body["code"] == "keys_exist", result.status, result.body)
	}
	_, body, _ = account.do("GET", "/account/v1/me/keys", nil)
	check("one identity wins and stays", len(winners) == 1 && jsonMap(body)["public_key"] == winners[0], winners, string(body))
	check("the password still works", login(urlB, address, password) != nil)
}

func TestHistoryCleanupDuringUploads(t *testing.T) {
	check := checker(t)
	owner := newUser(t, urlA, "Cleaner")
	vaultID := createVault(t, owner, "Cleanup")
	base := "/sync/v1/vaults/" + vaultID
	const files, versions = 12, 12
	content := func(file, version int) string {
		return fmt.Sprintf("%s file %d version %d", runID, file, version)
	}
	path := func(file int) string { return fmt.Sprintf("note-%02d.md", file) }
	for file := range files {
		owner.upload(urlA, vaultID, path(file), []byte(content(file, 1)))
	}
	owner.upload(urlA, vaultID, "gone.md", []byte("deleted text"))
	owner.do("DELETE", base+"/files?path=gone.md", nil)

	stop, cleaned := make(chan struct{}), make(chan string, 1)
	go func() {
		for {
			status, body, _ := owner.doOn(urlB, "POST", base+"/history/purge", map[string]any{"before": time.Now().UTC().Format(time.RFC3339Nano)}, nil)
			if status != 200 {
				cleaned <- fmt.Sprintf("%d %s", status, body)
				return
			}
			select {
			case <-stop:
				cleaned <- ""
				return
			default:
			}
		}
	}()
	var uploads sync.WaitGroup
	for file := range files {
		uploads.Add(1)
		go func() {
			defer uploads.Done()
			for version := 2; version <= versions; version++ {
				if status, body, _ := owner.upload(urlA, vaultID, path(file), []byte(content(file, version))); status != 201 {
					t.Errorf("upload %d/%d: %d %s", file, version, status, body)
				}
			}
		}()
	}
	uploads.Wait()
	close(stop)
	failure := <-cleaned
	check("cleanup runs beside uploads", failure == "", failure)

	owner.do("POST", base+"/history/purge", map[string]any{"before": time.Now().UTC().Format(time.RFC3339Nano)})
	intact := true
	for file := range files {
		status, body, _ := owner.do("GET", base+"/files?path="+path(file), nil)
		intact = intact && status == 200 && string(body) == content(file, versions)
	}
	check("every current version survives", intact)
	_, body, _ := owner.do("GET", base+"/history/usage", nil)
	usage := jsonMap(body)
	check("nothing is left to free", usage["reclaimable_bytes"] == float64(0), string(body))
	status, body, _ := owner.do("GET", base+"/files/history?path="+path(0), nil)
	entries := jsonList(body)
	check("every version stays listed", status == 200 && len(entries) == versions && entries[0]["purged"] == true && entries[versions-1]["purged"] == nil, string(body))
	status, _, _ = owner.do("POST", base+"/files/restore?path=gone.md", nil)
	check("a purged file cannot be restored", status == 404, status)
	status, _, _ = owner.upload(urlA, vaultID, "gone.md", []byte("back"))
	check("its path can be used again", status == 201, status)

	var total float64
	_, body, _ = owner.do("GET", base+"/files/list", nil)
	for _, file := range jsonList(body) {
		total += file["size_bytes"].(float64)
	}
	_, body, _ = owner.do("GET", "/account/v1/overview", nil)
	used := jsonMap(body)["vaults"].([]any)[0].(map[string]any)["storage_used_bytes"]
	check("vault storage matches the kept content", used == total, used, total)
}

func TestSignInCodeWorksOnceAcrossInstances(t *testing.T) {
	check := checker(t)
	user := newUser(t, urlA, "Browser")
	stranger := newUser(t, urlB, "Stranger")
	verifier := authKey()
	challenge := sha256.Sum256([]byte(verifier))
	redirect := "http://[::1]:51123/signed-in"
	status, body, _ := call(urlA, "POST", "/auth/v1/authorize", map[string]string{
		"email": user.email, "password": "password123", "redirect_uri": redirect, "code_challenge_method": "S256",
		"code_challenge": base64.RawURLEncoding.EncodeToString(challenge[:]), "state": "state-0123456789",
	}, nil)
	code, _ := jsonMap(body)["code"].(string)
	check("authorize on one instance", status == 200 && code != "", status, string(body))
	exchange := func(base, device string) (int, map[string]any) {
		status, body, _ := call(base, "POST", "/auth/v1/token", map[string]string{
			"code": code, "code_verifier": verifier, "redirect_uri": redirect,
			"device_id": device, "device_name": "e2e", "device_type": "desktop",
		}, nil)
		return status, jsonMap(body)
	}
	status, answer := exchange(urlB, stranger.device)
	check("the device of another account does not spend the code", status == 409 && answer["code"] == "device_conflict", status, answer)

	const devices = 6
	type attempt struct {
		device string
		status int
		answer map[string]any
	}
	attempts := make(chan attempt, devices)
	for i := range devices {
		go func() {
			device := uuid.NewString()
			status, answer := exchange([]string{urlB, urlA}[i%2], device)
			attempts <- attempt{device, status, answer}
		}()
	}
	var winners []attempt
	for range devices {
		result := <-attempts
		if result.status == 200 {
			winners = append(winners, result)
			continue
		}
		check("the code is refused after its use", result.status == 400 && result.answer["code"] == "code_invalid", result.status, result.answer)
	}
	check("the code opens one session", len(winners) == 1, winners)
	_, body, _ = user.do("GET", "/devices/v1/", nil)
	check("a refused exchange leaves no device", len(jsonList(body)) == 2, string(body))
	if len(winners) == 1 {
		token, _ := winners[0].answer["access_token"].(string)
		session := &client{base: urlB, device: winners[0].device, token: token}
		status, body, _ = session.do("GET", "/account/v1/me", nil)
		check("the session works", status == 200 && jsonMap(body)["email"] == user.email, status, string(body))
	}
}
