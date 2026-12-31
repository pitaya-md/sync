//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/job"
	"github.com/pitaya-md/sync/internal/platform/bus"
	"github.com/pitaya-md/sync/internal/platform/config"
	"github.com/pitaya-md/sync/internal/platform/fake"
	"github.com/pitaya-md/sync/internal/platform/postgres"
	"github.com/pitaya-md/sync/internal/server"
	"github.com/pitaya-md/sync/internal/subscription"
	"github.com/pitaya-md/sync/internal/subscription/stripetest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubbornBlobs struct {
	*fake.BlobStorage
	refuse bool
}

func (b *stubbornBlobs) Delete(ctx context.Context, key string) error {
	if b.refuse {
		return errors.New("storage does not answer")
	}
	return b.BlobStorage.Delete(ctx, key)
}

type sentNowhere struct{}

func (sentNowhere) Send(context.Context, domain.OutboxEmail) error { return nil }

type deletionWorld struct {
	t       *testing.T
	pool    *pgxpool.Pool
	handler http.Handler
	stripe  *stripetest.Gateway
	blobs   *stubbornBlobs
	repos   server.Repositories
}

type account struct {
	id    uuid.UUID
	email string
	app   map[string]string
	token string
	page  map[string]string
}

func newDeletionWorld(t *testing.T) *deletionWorld {
	t.Helper()
	pool := integrationPool(t)
	for key, value := range map[string]string{
		"PITAYA_DATABASE_URL": os.Getenv("PITAYA_TEST_DATABASE_URL"), "PITAYA_AUTH_ACCESS_TOKEN_SECRET": "deletion-test-secret-with-32-characters",
		"PITAYA_PROTECTION": "off", "PITAYA_SERVER_PUBLIC_URL": "https://sync.example.com", "PITAYA_SERVER_SITE_URL": "https://example.com",
		"PITAYA_MAIL_DRIVER": "log", "PITAYA_FEATURE_EMAIL_VERIFICATION": "false",
		"PITAYA_SUBSCRIPTION_ENABLED": "true", "PITAYA_SUBSCRIPTION_STRIPE_SECRET_KEY": "sk_test_x",
		"PITAYA_SUBSCRIPTION_STRIPE_PRICE_ID": "price_x", "PITAYA_SUBSCRIPTION_STRIPE_WEBHOOK_SECRET": "whsec_x",
	} {
		t.Setenv(key, value)
	}
	cfg, err := config.Load()
	require.NoError(t, err)
	w := &deletionWorld{t: t, pool: pool, stripe: stripetest.NewGateway(), blobs: &stubbornBlobs{BlobStorage: fake.NewBlobStorage()}}
	w.repos = server.PostgresRepositories(pool, w.blobs)
	w.repos.Presence = fake.NewCollabPresenceRepository()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	w.handler = server.New(ctx, cfg, server.Infra{Pool: pool, Repos: w.repos, Bus: bus.NewMemory(), Mailer: sentNowhere{}, Stripe: w.stripe}).Handler()
	return w
}

func (w *deletionWorld) send(method, path string, payload any, headers map[string]string) *httptest.ResponseRecorder {
	w.t.Helper()
	body, raw := payload.([]byte)
	if !raw {
		var err error
		body, err = json.Marshal(payload)
		require.NoError(w.t, err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	rec := httptest.NewRecorder()
	w.handler.ServeHTTP(rec, req)
	return rec
}

func (w *deletionWorld) created(path string, payload any, headers map[string]string) uuid.UUID {
	w.t.Helper()
	rec := w.send(http.MethodPost, path, payload, headers)
	require.Equal(w.t, http.StatusCreated, rec.Code, rec.Body.String())
	var out struct {
		ID uuid.UUID `json:"id"`
	}
	require.NoError(w.t, json.NewDecoder(rec.Body).Decode(&out))
	return out.ID
}

func (w *deletionWorld) join(name, email string) *account {
	w.t.Helper()
	rec := w.send(http.MethodPost, "/auth/v1/register", map[string]string{
		"email": email, "password": "password123", "display_name": name, "kdf_salt": "AAAAAAAAAAAAAAAAAAAAAA==",
	}, nil)
	require.Equal(w.t, http.StatusCreated, rec.Code, rec.Body.String())
	device := uuid.NewString()
	rec = w.send(http.MethodPost, "/auth/v1/login", map[string]string{
		"email": email, "password": "password123", "device_id": device, "device_name": name + "'s laptop", "device_type": "desktop",
	}, nil)
	require.Equal(w.t, http.StatusOK, rec.Code, rec.Body.String())
	var tokens struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	require.NoError(w.t, json.NewDecoder(rec.Body).Decode(&tokens))
	user, err := w.repos.Users.GetByEmail(context.Background(), email)
	require.NoError(w.t, err)

	rec = w.send(http.MethodPost, "/account/web/session", map[string]string{"email": email, "password": "password123"}, nil)
	require.Equal(w.t, http.StatusOK, rec.Code, rec.Body.String())
	cookie := rec.Result().Cookies()[0]
	return &account{
		id: user.ID, email: email, token: tokens.RefreshToken,
		app:  map[string]string{"Authorization": "Bearer " + tokens.AccessToken, "X-Device-ID": device},
		page: map[string]string{"Cookie": cookie.Name + "=" + cookie.Value, "X-Account-ID": user.ID.String()},
	}
}

func (w *deletionWorld) add(vaultID uuid.UUID, person *account, role domain.VaultRole, withKey bool) {
	w.t.Helper()
	ctx, now := context.Background(), time.Now()
	require.NoError(w.t, w.repos.Members.Add(ctx, &domain.VaultMember{VaultID: vaultID, UserID: person.id, Role: role, JoinedAt: now}))
	if withKey {
		require.NoError(w.t, w.repos.Keys.Upsert(ctx, &domain.VaultKey{VaultID: vaultID, UserID: person.id, EncryptedKey: []byte("sealed"), CreatedAt: now, UpdatedAt: now}))
	}
}

func (w *deletionWorld) write(vaultID uuid.UUID, person *account, path string) {
	w.t.Helper()
	headers := map[string]string{"Content-Type": "application/octet-stream", "X-File-Path": path, "X-Local-Hash": "sha256:0011223344556677", "X-Content-Type": "text/markdown"}
	for key, value := range person.app {
		headers[key] = value
	}
	rec := w.send(http.MethodPost, "/sync/v1/vaults/"+vaultID.String()+"/files", []byte("ciphertext"), headers)
	require.Equal(w.t, http.StatusCreated, rec.Code, rec.Body.String())
}

func (w *deletionWorld) delete(person *account, password string, vaults, teams []map[string]any) *httptest.ResponseRecorder {
	w.t.Helper()
	return w.send(http.MethodPost, "/account/web/me/deletion", map[string]any{"password": password, "vaults": vaults, "teams": teams}, person.page)
}

func (w *deletionWorld) strings(query string, args ...any) []string {
	w.t.Helper()
	rows, err := w.pool.Query(context.Background(), query, args...)
	require.NoError(w.t, err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var value string
		require.NoError(w.t, rows.Scan(&value))
		out = append(out, value)
	}
	require.NoError(w.t, rows.Err())
	return out
}

func (w *deletionWorld) tables() []string {
	return w.strings(`SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE' ORDER BY 1`)
}

func (w *deletionWorld) contents() map[string]string {
	w.t.Helper()
	contents := map[string]string{}
	for _, table := range w.tables() {
		if table == "account_sessions" {
			continue
		}
		contents[table] = w.strings(`SELECT coalesce(md5(string_agg(t::text, E'\n' ORDER BY t::text)), '') FROM ` + table + ` t`)[0]
	}
	return contents
}

func (w *deletionWorld) tablesNaming(text string) []string {
	w.t.Helper()
	var naming []string
	for _, table := range w.tables() {
		if w.strings(`SELECT count(*)::text FROM `+table+` t WHERE position(lower($1) in lower(t::text)) > 0`, text)[0] != "0" {
			naming = append(naming, table)
		}
	}
	return naming
}

func (w *deletionWorld) columnsPointingTo(userID uuid.UUID) []string {
	w.t.Helper()
	var pointing []string
	for _, column := range w.strings(`SELECT c.table_name || '.' || c.column_name FROM information_schema.columns c
		JOIN information_schema.tables t USING (table_schema, table_name)
		WHERE c.table_schema = 'public' AND c.data_type = 'uuid' AND t.table_type = 'BASE TABLE' ORDER BY 1`) {
		table, name, _ := strings.Cut(column, ".")
		if w.strings(`SELECT count(*)::text FROM `+table+` WHERE `+name+` = $1`, userID)[0] != "0" {
			pointing = append(pointing, column)
		}
	}
	return pointing
}

func (w *deletionWorld) owner(table string, id uuid.UUID) string {
	w.t.Helper()
	found := w.strings(`SELECT owner_id::text FROM `+table+` WHERE id = $1`, id)
	return strings.Join(found, "")
}

func passTo(id uuid.UUID, person *account) map[string]any {
	return map[string]any{"id": id, "new_owner": person.id}
}

func remove(id uuid.UUID) map[string]any {
	return map[string]any{"id": id, "delete": true}
}

func TestDeletingAnAccount(t *testing.T) {
	w := newDeletionWorld(t)
	ctx, now := context.Background(), time.Now()
	mark := uuid.NewString()[:8]
	w.join("First", "first-"+mark+"@example.com")
	lia := w.join("Lia-"+mark, "lia-"+mark+"@example.com")
	ana := w.join("Ana", "ana-"+mark+"@example.com")
	bia := w.join("Bia", "bia-"+mark+"@example.com")
	caio := w.join("Caio", "caio-"+mark+"@example.com")

	vault := func(name, mode string, person *account, team uuid.UUID) uuid.UUID {
		payload := map[string]any{"name": name, "encryption_mode": mode}
		if team != uuid.Nil {
			payload["team_id"] = team
		}
		return w.created("/vaults/v1/", payload, person.app)
	}
	alone := vault("Alone", "e2e", lia, uuid.Nil)
	shared := vault("Shared", "e2e", lia, uuid.Nil)
	w.add(shared, ana, domain.VaultRoleEditor, true)
	w.add(shared, bia, domain.VaultRoleEditor, false)
	w.add(shared, caio, domain.VaultRoleGuest, true)
	of := vault("Of Ana", "e2e", ana, uuid.Nil)
	w.add(of, lia, domain.VaultRoleEditor, true)
	teamOfLia := w.created("/teams/v1/", map[string]string{"name": "Studio"}, lia.app)
	require.NoError(t, w.repos.Teams.AddMember(ctx, &domain.TeamMember{TeamID: teamOfLia, UserID: ana.id, Role: domain.TeamRoleMember, CreatedAt: now}))
	teamOfAna := w.created("/teams/v1/", map[string]string{"name": "Press"}, ana.app)
	require.NoError(t, w.repos.Teams.AddMember(ctx, &domain.TeamMember{TeamID: teamOfAna, UserID: lia.id, Role: domain.TeamRoleAdmin, CreatedAt: now}))
	ofPress := vault("Of Press", "managed", lia, teamOfAna)

	w.write(alone, lia, "diary.md")
	w.write(shared, lia, "plan.md")
	w.write(of, lia, "chapter.md")
	kept := w.strings(`SELECT encrypted_blob_key FROM file_snapshots WHERE vault_id = ANY($1)`, []uuid.UUID{shared, of})
	gone := w.strings(`SELECT encrypted_blob_key FROM file_snapshots WHERE vault_id = $1`, alone)
	for _, share := range []domain.NoteShare{
		{ID: "a" + mark, VaultID: of, FilePath: "chapter.md", CreatedBy: lia.id, BlobKey: "shares/a" + mark},
		{ID: "b" + mark, VaultID: of, FilePath: "other.md", CreatedBy: ana.id, BlobKey: "shares/b" + mark},
	} {
		key := share.BlobKey
		share.WrappedKey = []byte("k")
		_, err := w.repos.Shares.Create(ctx, &share)
		require.NoError(t, err)
		require.NoError(t, w.repos.Shares.UpdateContent(ctx, share.ID, 1, key, 1))
		_, err = w.blobs.Upload(ctx, key, strings.NewReader("x"), 1, "")
		require.NoError(t, err)
	}
	gone, kept = append(gone, "shares/a"+mark), append(kept, "shares/b"+mark)

	require.NoError(t, w.repos.Profiles.Connect(ctx, lia.id, domain.GitHubAccount{ID: rand.Int64(), Login: "lia-" + mark}))
	require.NoError(t, w.repos.Profiles.Save(ctx, lia.id, domain.ProfileText{Enabled: true, Bio: "Writes"}))
	require.Equal(t, http.StatusCreated, w.send(http.MethodPost, "/account/v1/page-link", nil, lia.app).Code)
	require.NoError(t, w.repos.Teams.CreateInvite(ctx, &domain.TeamInvite{
		ID: uuid.New(), TeamID: teamOfAna, InviterID: ana.id, InviteeEmail: lia.email, Role: domain.TeamRoleMember, TokenHash: mark, ExpiresAt: now.Add(time.Hour), CreatedAt: now,
	}))

	checkout := w.send(http.MethodPost, "/account/web/billing/checkout", map[string]string{"return_url": "https://example.com/pricing"}, lia.page)
	require.Equal(t, http.StatusOK, checkout.Code, checkout.Body.String())
	plan := "sub_" + mark
	w.stripe.Pay("cs_1", subscription.StripeSubscription{ID: plan, Status: "active", PeriodStart: now, PeriodEnd: now.AddDate(0, 1, 0)})
	require.Equal(t, http.StatusOK, w.send(http.MethodPost, "/account/web/billing/refresh", nil, lia.page).Code)

	preview := w.send(http.MethodGet, "/account/web/me/deletion", nil, lia.page)
	require.Equal(t, http.StatusOK, preview.Code, preview.Body.String())
	var shown struct {
		SharedVaults []struct {
			Name      string `json:"name"`
			NewOwners []struct {
				UserID uuid.UUID `json:"user_id"`
			} `json:"new_owners"`
		} `json:"shared_vaults"`
		DeletedVaults []string `json:"deleted_vaults"`
		PassedVaults  []string `json:"passed_vaults"`
		HasPlan       bool     `json:"has_plan"`
	}
	require.NoError(t, json.Unmarshal(preview.Body.Bytes(), &shown))
	require.Len(t, shown.SharedVaults, 1)
	require.Len(t, shown.SharedVaults[0].NewOwners, 1, "neither a guest nor someone without the key")
	assert.Equal(t, ana.id, shown.SharedVaults[0].NewOwners[0].UserID)
	assert.Equal(t, []string{"Alone"}, shown.DeletedVaults)
	assert.Equal(t, []string{"Of Press"}, shown.PassedVaults)
	assert.True(t, shown.HasPlan)

	vaults, teams := []map[string]any{passTo(shared, ana)}, []map[string]any{passTo(teamOfLia, ana)}
	before := w.contents()
	refused := func(name string, status int, code string, answer *httptest.ResponseRecorder) {
		t.Helper()
		assert.Equal(t, status, answer.Code, name)
		assert.Contains(t, answer.Body.String(), code, name)
		assert.Equal(t, before, w.contents(), name)
	}
	refused("wrong password", http.StatusUnauthorized, "invalid_credentials", w.delete(lia, "not this one", vaults, teams))
	refused("undecided vault", http.StatusConflict, "ownership_pending", w.delete(lia, "password123", nil, teams))
	refused("undecided team", http.StatusConflict, "ownership_pending", w.delete(lia, "password123", vaults, nil))
	refused("owner without the key", http.StatusConflict, "ownership_pending", w.delete(lia, "password123", []map[string]any{passTo(shared, bia)}, teams))
	refused("vault that was never shared", http.StatusConflict, "ownership_pending", w.delete(lia, "password123", append(vaults, remove(alone)), teams))
	w.stripe.ReadErr = errors.New("stripe does not answer")
	refused("stripe cannot be read", http.StatusServiceUnavailable, "billing_unavailable", w.delete(lia, "password123", vaults, teams))
	w.stripe.ReadErr, w.stripe.CancelErr = nil, errors.New("stripe does not cancel")
	refused("stripe does not cancel", http.StatusServiceUnavailable, "billing_unavailable", w.delete(lia, "password123", vaults, teams))
	w.stripe.CancelErr = nil

	answers := make([]int, 4)
	var wg sync.WaitGroup
	for i := range answers {
		wg.Go(func() { answers[i] = w.delete(lia, "password123", vaults, teams).Code })
	}
	wg.Wait()
	assert.Contains(t, answers, http.StatusNoContent)
	for _, answer := range answers {
		assert.Contains(t, []int{http.StatusNoContent, http.StatusUnauthorized}, answer)
	}

	canceled, err := w.stripe.GetSubscription(ctx, plan)
	require.NoError(t, err)
	assert.Equal(t, "canceled", canceled.Status)
	assert.Equal(t, http.StatusUnauthorized, w.send(http.MethodGet, "/account/v1/me", nil, lia.app).Code)
	assert.Equal(t, http.StatusUnauthorized, w.send(http.MethodGet, "/account/web/me", nil, lia.page).Code)

	assert.Empty(t, w.owner("vaults", alone))
	assert.Equal(t, ana.id.String(), w.owner("vaults", shared))
	assert.Equal(t, ana.id.String(), w.owner("vaults", ofPress))
	assert.Equal(t, ana.id.String(), w.owner("teams", teamOfLia))
	assert.Equal(t, []string{"owner", "owner"}, w.strings(`SELECT role FROM vault_members WHERE user_id = $1 AND vault_id = ANY($2)`, ana.id, []uuid.UUID{shared, ofPress}))
	assert.Equal(t, []string{"owner"}, w.strings(`SELECT role FROM team_members WHERE team_id = $1`, teamOfLia))

	assert.Equal(t, []string{"devices.user_id", "file_latest.created_by", "file_latest.last_modified_by", "file_snapshots.created_by", "refresh_tokens.user_id", "sync_events.actor_id", "users.id"}, w.columnsPointingTo(lia.id))
	assert.Equal(t, []string{"email_outbox"}, w.tablesNaming(mark + "@example.com")[:1])
	assert.Equal(t, []string{"email_outbox"}, w.tablesNaming("lia-"+mark))
	assert.ElementsMatch(t, []string{"account_deleted " + lia.email, "ownership_received " + ana.email, "ownership_received " + ana.email, "ownership_received " + ana.email},
		w.strings(`SELECT template || ' ' || to_address FROM email_outbox WHERE template IN ('account_deleted', 'ownership_received') AND to_address LIKE '%' || $1 || '%'`, mark))
	history := w.send(http.MethodGet, "/sync/v1/vaults/"+of.String()+"/files/history?path=chapter.md", nil, ana.app)
	assert.Equal(t, http.StatusOK, history.Code)
	assert.Contains(t, history.Body.String(), domain.DeletedAccountName)
	assert.Contains(t, history.Body.String(), `"author_deleted":true`)

	renew := func(token string) *httptest.ResponseRecorder {
		return w.send(http.MethodPost, "/auth/v1/token/refresh", map[string]string{"refresh_token": token}, nil)
	}
	assert.Contains(t, renew(lia.token).Body.String(), "account_deleted")
	assert.Contains(t, renew("unknown").Body.String(), "invalid_credentials")
	assert.Equal(t, http.StatusOK, renew(ana.token).Code)

	janitor := job.NewBlobJanitor(w.repos.Tx, w.repos.BlobQueue, w.blobs, time.Hour)
	w.blobs.refuse = true
	_, err = janitor.RunOnce(ctx)
	require.NoError(t, err)
	stored := func(key string) bool {
		exists, err := w.blobs.Exists(ctx, key)
		require.NoError(t, err)
		return exists
	}
	for _, key := range append(gone, kept...) {
		assert.True(t, stored(key), key)
	}
	w.blobs.refuse = false
	_, err = w.pool.Exec(ctx, `UPDATE blob_deletions SET next_attempt_at = now()`)
	require.NoError(t, err)
	_, err = janitor.RunOnce(ctx)
	require.NoError(t, err)
	for _, key := range gone {
		assert.False(t, stored(key), key)
	}
	for _, key := range kept {
		assert.True(t, stored(key), key)
	}

	again := w.join("Lia", lia.email)
	assert.NotEqual(t, lia.id, again.id)
	assert.Equal(t, http.StatusNoContent, w.delete(again, "password123", nil, nil).Code)
}

func TestDeletingAnAccountClosesAnOpenCheckout(t *testing.T) {
	w := newDeletionWorld(t)
	mark := uuid.NewString()[:8]
	w.join("First", "first-"+mark+"@example.com")
	lia := w.join("Lia", "lia-"+mark+"@example.com")
	require.Equal(t, http.StatusOK, w.send(http.MethodPost, "/account/web/billing/checkout", map[string]string{"return_url": "https://example.com/pricing"}, lia.page).Code)

	assert.Equal(t, http.StatusNoContent, w.delete(lia, "password123", nil, nil).Code)
	checkout, err := w.stripe.GetCheckout(context.Background(), "cs_1")
	require.NoError(t, err)
	assert.False(t, checkout.Open)
}

func TestTheAccountThatRunsTheServerStaysWhileThereAreOthers(t *testing.T) {
	w := newDeletionWorld(t)
	mark := uuid.NewString()[:8]
	lia := w.join("Lia", "lia-"+mark+"@example.com")
	w.join("Ana", "ana-"+mark+"@example.com")
	_, err := w.pool.Exec(context.Background(), `UPDATE users SET is_instance_admin = true WHERE id = $1`, lia.id)
	require.NoError(t, err)

	rec := w.delete(lia, "password123", nil, nil)
	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.Contains(t, rec.Body.String(), "instance_admin")
}

func TestADeletedAccountGainsNothingFromARequestThatWaited(t *testing.T) {
	w := newDeletionWorld(t)
	ctx, mark := context.Background(), uuid.NewString()[:8]
	ana := w.join("Ana", "ana-"+mark+"@example.com")
	lia := w.join("Lia", "lia-"+mark+"@example.com")
	_, err := w.pool.Exec(ctx, `UPDATE users SET email_verified_at = now() WHERE id = ANY($1)`, []uuid.UUID{ana.id, lia.id})
	require.NoError(t, err)
	vault := w.created("/vaults/v1/", map[string]string{"name": "Of Ana", "encryption_mode": "managed"}, ana.app)
	team := w.created("/teams/v1/", map[string]string{"name": "Press"}, ana.app)
	vaultInvite := w.created("/vaults/v1/"+vault.String()+"/invites/", map[string]string{"invitee_email": lia.email, "role": "editor"}, ana.app)
	teamInvite := w.created("/teams/v1/"+team.String()+"/invites", map[string]string{"invitee_email": lia.email, "role": "member"}, ana.app)
	requests := []struct {
		path    string
		payload map[string]string
	}{
		{"/vaults/v1/", map[string]string{"name": "Orphan " + mark, "encryption_mode": "e2e"}},
		{"/teams/v1/", map[string]string{"name": "Orphan " + mark}},
		{"/vaults/v1/invites/accept", map[string]string{"invite_id": vaultInvite.String()}},
		{"/teams/v1/invites/accept", map[string]string{"invite_id": teamInvite.String()}},
	}

	elsewhere := integrationPool(t)
	accounts := postgres.NewErasureRepository(elsewhere)
	answers := make([]*httptest.ResponseRecorder, len(requests))
	var wg sync.WaitGroup
	require.NoError(t, postgres.NewTransactor(elsewhere).RunInTx(ctx, func(locked context.Context) error {
		user, err := accounts.Lock(locked, lia.id)
		require.NoError(t, err)
		for i, request := range requests {
			wg.Go(func() { answers[i] = w.send(http.MethodPost, request.path, request.payload, lia.app) })
		}
		require.Eventually(t, func() bool {
			var waiting int
			err := elsewhere.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting)
			return err == nil && waiting == len(requests)
		}, 5*time.Second, 10*time.Millisecond)
		return accounts.Erase(locked, user)
	}))
	wg.Wait()

	for i, answer := range answers {
		assert.Equal(t, http.StatusNotFound, answer.Code, requests[i].path+" "+answer.Body.String())
	}
	assert.Equal(t, []string{"devices.user_id", "refresh_tokens.user_id", "users.id"}, w.columnsPointingTo(lia.id))
	assert.Empty(t, w.tablesNaming("Orphan "+mark))
}
