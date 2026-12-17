package server

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/vijayvenkatj/envcrypt/database"
	_ "modernc.org/sqlite"
)

type body map[string]any

type testUser struct {
	id, email, access, refresh string
	privateKey                 *ecdh.PrivateKey
}

type testAPI struct {
	*testing.T
	q       *database.Queries
	handler http.Handler
}

func newTestAPI(t *testing.T) *testAPI {
	db, err := sql.Open("sqlite", "file::memory:?_time_format=sqlite&_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	migrations, _ := filepath.Glob("../db/sqlite_migrations/*.sql")
	for _, path := range migrations {
		migration, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		up, _, _ := strings.Cut(string(migration), "-- +goose Down")
		if _, err := db.Exec(up); err != nil {
			t.Fatal(path, err)
		}
	}

	q := database.New(db)
	return &testAPI{T: t, q: q, handler: RequestMiddleware(NewRouter(q, db, false))}
}

func (api *testAPI) post(path, session string, req body, want int) body {
	api.Helper()
	payload, _ := json.Marshal(req)
	r := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(payload))
	r.Header.Set("X-Session-ID", session)
	w := httptest.NewRecorder()
	api.handler.ServeHTTP(w, r)
	if w.Code != want {
		api.Fatalf("%s: got %d, want %d: %s", path, w.Code, want, w.Body)
	}
	var resp body
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	return resp
}

func (api *testAPI) register(email string) testUser {
	api.Helper()
	privateKey, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		api.Fatal(err)
	}
	blob := []byte("blob")
	resp := api.post("/users/create", "", body{
		"email": email, "password": "password", "public_key": privateKey.PublicKey().Bytes(),
		"encrypted_user_private_key": blob, "private_key_salt": blob, "private_key_nonce": blob,
		"recovery_encrypted_private_key": blob, "recovery_kdf_salt": blob, "recovery_nonce": blob,
	}, http.StatusCreated)
	session := resp["session"].(map[string]any)
	return testUser{
		id:         resp["user"].(map[string]any)["id"].(string),
		email:      email,
		access:     session["access_token"].(string),
		refresh:    session["refresh_token"].(string),
		privateKey: privateKey,
	}
}

func wrapped(label string, extra body) body {
	req := body{"wrapped_prk": []byte(label), "wrap_nonce": []byte("nonce"), "ephemeral_public_key": []byte("key")}
	for key, value := range extra {
		req[key] = value
	}
	return req
}

func (api *testAPI) project(user testUser, name string) string {
	api.Helper()
	api.post("/projects/create", user.access, wrapped(user.email, body{"name": name}), http.StatusCreated)
	return api.post("/projects/get", user.access, body{"project_name": name}, http.StatusOK)["project_id"].(string)
}

func (api *testAPI) push(user testUser, projectID string, prkVersion, want int) body {
	api.Helper()
	return api.post("/env/create", user.access, body{
		"project_id": projectID, "env_name": "prod", "cipher_text": []byte("secret"), "nonce": []byte("nonce"),
		"wrapped_dek": []byte("dek"), "dek_nonce": []byte("nonce"), "encryption_version": 2, "prk_version": prkVersion,
	}, want)
}

func rotation(init body, projectID string) body {
	commit := body{"project_id": projectID, "expected_prk_version": init["prk_version"]}
	prks, roles, deks := []body{}, []body{}, []body{}
	for _, member := range init["member_public_keys"].([]any) {
		prks = append(prks, wrapped("rotated", body{"user_id": member.(map[string]any)["user_id"]}))
	}
	for _, role := range init["service_role_public_keys"].([]any) {
		roles = append(roles, wrapped("rotated", body{"service_role_id": role.(map[string]any)["service_role_id"]}))
	}
	for _, dek := range init["wrapped_deks"].([]any) {
		deks = append(deks, body{"env_version_id": dek.(map[string]any)["env_version_id"], "new_wrapped_dek": []byte("rotated"), "new_dek_nonce": []byte("nonce")})
	}
	commit["new_wrapped_prks"], commit["new_service_role_prks"], commit["new_wrapped_deks"] = prks, roles, deks
	return commit
}

func TestIdentityComesFromSession(t *testing.T) {
	api := newTestAPI(t)
	victim, eve := api.register("victim@example.com"), api.register("eve@example.com")
	vault, evil := api.project(victim, "vault"), api.project(eve, "evil")
	api.push(victim, vault, 1, http.StatusCreated)

	spoofed := body{"user_id": victim.id, "admin_id": victim.id, "created_by": victim.id, "user_email": victim.email, "project_name": "vault", "project_id": vault, "env_name": "prod"}
	if projects := api.post("/projects/list", eve.access, spoofed, http.StatusOK)["projects"].([]any); len(projects) != 1 {
		t.Fatalf("eve sees %d projects", len(projects))
	}
	api.post("/projects/get", eve.access, spoofed, http.StatusNotFound)
	api.post("/projects/keys", eve.access, spoofed, http.StatusNotFound)
	api.post("/projects/delete", eve.access, spoofed, http.StatusNotFound)
	api.post("/projects/rotate/init", eve.access, spoofed, http.StatusForbidden)
	api.post("/projects/audit", eve.access, spoofed, http.StatusForbidden)
	api.post("/projects/snapshot/export", eve.access, spoofed, http.StatusNotFound)
	api.post("/env/search", eve.access, spoofed, http.StatusForbidden)
	api.post("/env/search/all", eve.access, spoofed, http.StatusForbidden)
	api.post("/env/create", eve.access, spoofed, http.StatusForbidden)

	api.post("/projects/audit", victim.access, spoofed, http.StatusOK)
	snapshot := api.post("/projects/snapshot/export", victim.access, spoofed, http.StatusOK)
	snapshot["new_project_name"] = "copy"
	api.post("/projects/snapshot/import", eve.access, snapshot, http.StatusForbidden)
	api.post("/projects/snapshot/import", victim.access, snapshot, http.StatusCreated)

	dek := api.post("/projects/rotate/init", victim.access, spoofed, http.StatusOK)["wrapped_deks"].([]any)[0].(map[string]any)
	commit := rotation(api.post("/projects/rotate/init", eve.access, body{"project_id": evil}, http.StatusOK), evil)
	commit["new_wrapped_deks"] = []body{{"env_version_id": dek["env_version_id"], "new_wrapped_dek": []byte("broken"), "new_dek_nonce": []byte("broken")}}
	api.post("/projects/rotate/commit", eve.access, commit, http.StatusConflict)
	if env := api.post("/env/search", victim.access, spoofed, http.StatusOK); env["wrapped_dek"] != dek["wrapped_dek"] {
		t.Fatal("eve's rotation changed the victim's key")
	}
}

func TestSessionsAreRequired(t *testing.T) {
	api := newTestAPI(t)
	alice, bob := api.register("alice@example.com"), api.register("bob@example.com")
	projectID := api.project(alice, "app")
	api.push(alice, projectID, 1, http.StatusCreated)

	for _, path := range []string{"/users/search", "/users/logout", "/users/recovery/complete", "/projects/list", "/env/search"} {
		api.post(path, "", body{"user_id": alice.id, "email": alice.email, "password": "stolen"}, http.StatusUnauthorized)
	}

	api.post("/users/refresh", "", body{"user_id": alice.id}, http.StatusUnauthorized)
	api.post("/users/refresh", "", body{"user_id": alice.id, "refresh_token": bob.refresh}, http.StatusUnauthorized)
	api.post("/users/refresh", "", body{"user_id": alice.id, "refresh_token": alice.refresh}, http.StatusOK)

	role := api.post("/service_role/create", alice.access, body{"service_role_name": "ci", "repo_principal": "repo:acme/app:ref:refs/heads/main", "service_role_public_key": []byte("key")}, http.StatusCreated)["service_role"].(map[string]any)
	api.post("/service_role/perms", bob.access, body{"repo_principal": role["repo_principal"]}, http.StatusForbidden)
	delegate := wrapped("ci", body{"repo_principal": role["repo_principal"], "project_id": projectID, "env_name": "prod"})
	api.post("/service_role/delegate", alice.access, delegate, http.StatusOK)
	api.post("/service_role/delegate", alice.access, delegate, http.StatusOK)
	delegate["env_name"] = "dev"
	api.post("/service_role/delegate", alice.access, delegate, http.StatusConflict)
	hijack := wrapped("ci", body{"repo_principal": role["repo_principal"], "project_id": api.project(bob, "evil"), "env_name": "prod"})
	api.post("/service_role/delegate", bob.access, hijack, http.StatusForbidden)

	session, err := api.q.CreateCISession(t.Context(), database.CreateCISessionParams{
		ID:            uuid.New(),
		ServiceRoleID: uuid.NullUUID{UUID: uuid.MustParse(role["id"].(string)), Valid: true},
		ProjectID:     uuid.NullUUID{UUID: uuid.MustParse(projectID), Valid: true},
		Env:           sql.NullString{String: "prod", Valid: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	api.post("/env/ci/search", "", body{"project_id": projectID, "env_name": "prod"}, http.StatusUnauthorized)
	api.post("/env/ci/search", "", body{"project_id": projectID, "env_name": "prod", "session_id": alice.access}, http.StatusUnauthorized)
	api.post("/env/ci/search", "", body{"project_id": projectID, "env_name": "dev", "session_id": session.ID}, http.StatusForbidden)
	api.post("/env/ci/search", "", body{"project_id": projectID, "env_name": "prod", "session_id": session.ID}, http.StatusOK)
	api.post("/projects/list", session.ID.String(), body{}, http.StatusForbidden)

	api.post("/projects/rotate/commit", alice.access, rotation(api.post("/projects/rotate/init", alice.access, body{"project_id": projectID}, http.StatusOK), projectID), http.StatusOK)
	keys := api.post("/service_role/project-keys", "", body{"project_id": projectID, "env": "prod", "session_id": session.ID}, http.StatusOK)
	if keys["wrapped_prk"] != base64.StdEncoding.EncodeToString([]byte("rotated")) {
		t.Fatal("rotation left the service role with the old key")
	}

	api.post("/users/logout", alice.access, nil, http.StatusOK)
	api.post("/projects/list", alice.access, body{}, http.StatusUnauthorized)
	api.post("/users/refresh", "", body{"user_id": alice.id, "refresh_token": alice.refresh}, http.StatusUnauthorized)
}

func TestRevokeRotateGrant(t *testing.T) {
	api := newTestAPI(t)
	admin, member := api.register("admin@example.com"), api.register("member@example.com")
	projectID := api.project(admin, "app")
	access := func(email string, revoked bool, extra body, want int) {
		t.Helper()
		req := body{"project_name": "app", "user_email": email, "is_revoked": revoked}
		for key, value := range extra {
			req[key] = value
		}
		api.post("/projects/access", admin.access, req, want)
	}

	access(member.email, false, wrapped("member", nil), http.StatusNotFound)
	api.post("/projects/addUser", admin.access, wrapped("member", body{"project_name": "app", "user_id": member.id}), http.StatusCreated)
	api.push(member, projectID, 1, http.StatusCreated)
	api.post("/projects/rotate/init", member.access, body{"project_id": projectID}, http.StatusForbidden)

	access(admin.email, true, nil, http.StatusBadRequest)
	access(member.email, true, nil, http.StatusOK)
	api.post("/projects/get", member.access, body{"project_name": "app"}, http.StatusForbidden)
	api.push(member, projectID, 1, http.StatusForbidden)
	denied := api.post("/projects/audit", admin.access, body{"project_id": projectID, "action": "project.access", "status": "failure"}, http.StatusOK)
	if logs := denied["logs"].([]any); len(logs) != 1 {
		t.Fatalf("the refused access was logged %d times", len(logs))
	}

	init := api.post("/projects/rotate/init", admin.access, body{"project_id": projectID}, http.StatusOK)
	if members := init["member_public_keys"].([]any); len(members) != 1 {
		t.Fatalf("rotation hands the new key to %d members", len(members))
	}
	commit := rotation(init, projectID)
	api.push(admin, projectID, 1, http.StatusCreated)
	api.post("/projects/rotate/commit", admin.access, commit, http.StatusConflict)
	commit = rotation(api.post("/projects/rotate/init", admin.access, body{"project_id": projectID}, http.StatusOK), projectID)
	deks := commit["new_wrapped_deks"].([]body)
	commit["new_wrapped_deks"] = []body{deks[0], deks[0]}
	api.post("/projects/rotate/commit", admin.access, commit, http.StatusConflict)
	commit["new_wrapped_deks"] = deks
	api.post("/projects/rotate/commit", admin.access, commit, http.StatusOK)

	access(member.email, false, nil, http.StatusBadRequest)
	access(member.email, false, wrapped("regranted", nil), http.StatusOK)
	project := api.post("/projects/get", member.access, body{"project_name": "app"}, http.StatusOK)
	if project["wrapped_prk"] != base64.StdEncoding.EncodeToString([]byte("regranted")) || project["prk_version"] != 2.0 {
		t.Fatalf("member got a stale key: %v", project)
	}
	api.push(member, projectID, 1, http.StatusConflict)
	if pushed := api.push(member, projectID, 2, http.StatusCreated); pushed["version"] != 3.0 {
		t.Fatalf("pushed version %v", pushed["version"])
	}
}

func TestProjectNames(t *testing.T) {
	api := newTestAPI(t)
	alice, eve := api.register("alice@example.com"), api.register("eve@example.com")
	evil := api.project(eve, "app")
	api.post("/projects/addUser", eve.access, wrapped("evil", body{"project_name": "app", "user_id": alice.id}), http.StatusCreated)

	if own := api.project(alice, "app"); own == evil {
		t.Fatal("alice's own project is shadowed by eve's")
	}
	api.post("/projects/create", alice.access, wrapped("alice", body{"name": "app"}), http.StatusConflict)
	api.post("/projects/create", alice.access, wrapped("alice", body{"name": ""}), http.StatusBadRequest)
	api.post("/users/create", "", body{"email": "", "password": ""}, http.StatusBadRequest)
}

func TestRecoveryNeedsThePrivateKey(t *testing.T) {
	api := newTestAPI(t)
	alice := api.register("alice@example.com")
	init := api.post("/users/recovery/init", "", body{"email": alice.email}, http.StatusOK)

	decode := func(key string) []byte {
		value, err := base64.StdEncoding.DecodeString(init[key].(string))
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	publicKey, err := ecdh.X25519().NewPublicKey(decode("ephemeral_public_key"))
	if err != nil {
		t.Fatal(err)
	}
	secret, err := alice.privateKey.ECDH(publicKey)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := hkdf.Key(sha256.New, secret, nil, "envcrypt-recovery-session", 32)
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	session, err := gcm.Open(nil, decode("wrap_nonce"), decode("wrapped_session"), nil)
	if err != nil {
		t.Fatal(err)
	}

	blob := []byte("new")
	api.post("/users/recovery/complete", uuid.UUID(session).String(), body{"password": "new password", "encrypted_user_private_key": blob, "private_key_salt": blob, "private_key_nonce": blob}, http.StatusOK)
	api.post("/projects/list", alice.access, body{}, http.StatusUnauthorized)
	api.post("/users/refresh", "", body{"user_id": alice.id, "refresh_token": alice.refresh}, http.StatusUnauthorized)
	api.post("/users/login", "", body{"email": alice.email, "password": "password"}, http.StatusUnauthorized)
	api.post("/users/login", "", body{"email": alice.email, "password": "new password"}, http.StatusOK)
}
