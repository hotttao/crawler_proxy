//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/golang-migrate/migrate/v4"
	migratepg "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/google/uuid"
	"media_harness/crawler_proxy/biz/dal"
	"media_harness/crawler_proxy/biz/dal/model"
	credentialrepo "media_harness/crawler_proxy/biz/dal/repo/credential"
	d "media_harness/crawler_proxy/biz/domain/credential"
	handler "media_harness/crawler_proxy/biz/handler/credential"
	"media_harness/crawler_proxy/biz/middleware"
	router "media_harness/crawler_proxy/biz/router"
	svc "media_harness/crawler_proxy/biz/service/credential"
	identityclient "media_harness/crawler_proxy/biz/shared/client"
	"media_harness/crawler_proxy/biz/shared/secret"
)

func TestCredentialLifecycle(t *testing.T) {
	rawDSN := os.Getenv("CRAWLER_TEST_DATABASE_URL")
	if rawDSN == "" {
		t.Skip("CRAWLER_TEST_DATABASE_URL is required")
	}
	base, err := dal.Open(rawDSN)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := base.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	schema := "credential_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if err := base.Exec("CREATE SCHEMA " + schema).Error; err != nil {
		t.Fatal(err)
	}
	defer base.Exec("DROP SCHEMA " + schema + " CASCADE")
	parsed, err := url.Parse(rawDSN)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	dsn := parsed.String()
	db, err := dal.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	testConn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer testConn.Close()
	// Start at the previous schema, seed a legacy encrypted record, then upgrade.
	source, err := iofs.New(os.DirFS("../migrations"), ".")
	if err != nil {
		t.Fatal(err)
	}
	migrationConn, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	driver, err := migratepg.WithInstance(migrationConn, &migratepg.Config{})
	if err != nil {
		t.Fatal(err)
	}
	migration, err := migrate.NewWithInstance("iofs", source, "postgres", driver)
	if err != nil {
		t.Fatal(err)
	}
	if err := migration.Steps(1); err != nil {
		t.Fatal(err)
	}
	migration.Close()
	cipher, err := secret.LoadCookieCipher(filepath.Join(t.TempDir(), "cookie.key"), true)
	if err != nil {
		t.Fatal(err)
	}
	browserID, oldID := uuid.NewString(), uuid.NewString()
	aad := []byte("local\x00" + browserID + "\x00dy")
	legacyCipher := cipher.Seal(nil, nil, []byte("sid=legacy-cookie"), aad)
	if err := db.Exec("INSERT INTO devices(id,owner_id,token_hash,status) VALUES (?, 'local', 'old-token-digest', 'active')", browserID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO credentials(id,owner_id,device_id,platform,encrypted_cookie,status,updated_at) VALUES (?,'local',?,'dy',?,'active',?)", oldID, browserID, legacyCipher, time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := dal.Migrate("../migrations", dsn); err != nil {
			t.Fatal(err)
		}
	}
	var legacyRows int64
	if err := db.Table("devices").Where("id = ?", browserID).Count(&legacyRows).Error; err != nil || legacyRows != 1 {
		t.Fatal("migration removed historical device data")
	}
	if !db.Migrator().HasTable("pairing_codes") {
		t.Fatal("migration removed historical pairing table")
	}
	var stored model.Credential
	if err := db.First(&stored, "id = ?", oldID).Error; err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stored.EncryptedCookie, legacyCipher) {
		t.Fatal("migration changed existing ciphertext")
	}
	plain, err := cipher.Open(nil, nil, stored.EncryptedCookie, aad)
	if err != nil || string(plain) != "sid=legacy-cookie" {
		t.Fatal("legacy cookie no longer decryptable")
	}
	repo := credentialrepo.New(db)
	tx := dal.TxRunner{DB: db}
	service := svc.New(repo, tx, cipher)
	handler.Service = service
	h := server.New()
	h.Use(middleware.LocalAccess(service, "127.0.0.1:8020"))
	router.GeneratedRegister(h)
	request := func(method, path string, body any, status int, headers ...ut.Header) []byte {
		t.Helper()
		var data []byte
		if body != nil {
			data, err = json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
		}
		headers = append(headers, ut.Header{Key: "Content-Type", Value: "application/json"})
		response := ut.PerformRequest(h.Engine, method, path, &ut.Body{Body: bytes.NewReader(data), Len: len(data)}, headers...).Result()
		if response.StatusCode() != status {
			t.Fatalf("%s %s: expected %d got %d: %s", method, path, status, response.StatusCode(), response.Body())
		}
		return append([]byte(nil), response.Body()...)
	}
	extension := ut.Header{Key: "Origin", Value: "chrome-extension://synthetic-extension"}
	crossSite := ut.Header{Key: "Sec-Fetch-Site", Value: "cross-site"}
	cookie := "=browser-value; sessionid=local-private-cookie; browser-fragment; quoted=\"a;b\";"
	var credential struct {
		ID string `json:"id"`
	}
	output := request("PUT", "/v1/credentials/dy", map[string]string{"cookie": cookie, "browser_id": browserID, "owner_id": "owner-b"}, 200, extension, crossSite)
	if bytes.Contains(output, []byte(cookie)) {
		t.Fatal("Cookie leaked in response")
	}
	if err := json.Unmarshal(output, &credential); err != nil {
		t.Fatal(err)
	}
	if credential.ID != oldID {
		t.Fatal("existing source credential not reused")
	}
	if err := db.First(&stored, "id = ?", credential.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.OwnerID != "local" || stored.BrowserID != browserID || bytes.Contains(stored.EncryptedCookie, []byte(cookie)) {
		t.Fatal("fixed ownership/encryption broken")
	}
	plain, err = cipher.Open(nil, nil, stored.EncryptedCookie, aad)
	if err != nil || string(plain) != cookie {
		t.Fatal("Cookie not decryptable")
	}
	if _, err := cipher.Open(nil, nil, stored.EncryptedCookie, []byte("owner-b")); err == nil {
		t.Fatal("wrong AAD accepted")
	}
	request("PUT", "/v1/credentials/xhs", map[string]string{"cookie": "web_session=cli"}, 200)
	rows, err := service.List(context.Background(), "local")
	if err != nil || len(rows) != 2 {
		t.Fatalf("local list: %v %v", rows, err)
	}
	rows, err = service.List(context.Background(), "owner-b")
	if err != nil || len(rows) != 0 {
		t.Fatal("owner filter broken")
	}
	if err := service.Revoke(context.Background(), "owner-b", credential.ID); !errors.Is(err, d.ErrNotFound) {
		t.Fatalf("wrong owner revoke: %v", err)
	}
	request("PUT", "/v1/credentials/dy", map[string]string{"cookie": cookie}, 403, ut.Header{Key: "Origin", Value: "https://attacker.invalid"})
	request("GET", "/v1/credentials", nil, 403, extension)
	request("PUT", "/v1/credentials/unknown", map[string]string{"cookie": "a=b"}, 422)
	request("PUT", "/v1/credentials/dy", map[string]string{"cookie": "bad\r\nheader"}, 422)
	request("PUT", "/v1/credentials/dy", map[string]string{"cookie": "a=b", "browser_id": "local"}, 422)
	request("POST", "/v1/pairing-codes", nil, 404)
	request("POST", "/v1/devices/pair", map[string]string{"code": "unused"}, 404)
	output = request("GET", "/v1/credentials", nil, 200)
	if bytes.Contains(output, []byte("cookie")) || bytes.Contains(output, []byte("token")) {
		t.Fatal("secret in metadata")
	}
	request("DELETE", "/v1/credentials/"+credential.ID, nil, 204)
	request("DELETE", "/v1/credentials/"+credential.ID, nil, 204)
	var updated struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(request("PUT", "/v1/credentials/dy", map[string]string{"cookie": cookie, "browser_id": browserID}, 200, extension), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.ID == credential.ID {
		t.Fatal("revoked reference reused")
	}
	// The server uses the same browser source for two verified users.
	h = server.New()
	h.Use(middleware.ServerAccess(testIdentity{}, "http://127.0.0.1:8021", true))
	router.GeneratedRegister(h)
	userA := ut.Header{Key: "Authorization", Value: "Bearer user-a"}
	userB := ut.Header{Key: "Authorization", Value: "Bearer user-b"}
	request("GET", "/v1/me", nil, 401)
	request("GET", "/v1/me", nil, 401, ut.Header{Key: "X-User-ID", Value: "user-a"})
	request("GET", "/v1/me", nil, 503, ut.Header{Key: "Authorization", Value: "Bearer offline"})
	request("OPTIONS", "/v1/me", nil, 204, extension, ut.Header{Key: "Access-Control-Request-Method", Value: "GET"})
	request("GET", "/v1/me", nil, 200, userA, extension, crossSite)
	var a, b struct {
		ID string `json:"id"`
	}
	json.Unmarshal(request("PUT", "/v1/credentials/dy", map[string]string{"cookie": "sid=a", "browser_id": browserID, "owner_id": "user-b"}, 200, userA, extension), &a)
	json.Unmarshal(request("PUT", "/v1/credentials/dy", map[string]string{"cookie": "sid=b", "browser_id": browserID}, 200, userB, extension), &b)
	if a.ID == b.ID || a.ID == "" || b.ID == "" {
		t.Fatal("users sharing a browser collided")
	}
	listA := request("GET", "/v1/credentials", nil, 200, userA)
	listB := request("GET", "/v1/credentials", nil, 200, userB)
	if !bytes.Contains(listA, []byte(a.ID)) || bytes.Contains(listA, []byte(b.ID)) || !bytes.Contains(listB, []byte(b.ID)) || bytes.Contains(listB, []byte(a.ID)) {
		t.Fatal("cross-user list leak")
	}
	request("DELETE", "/v1/credentials/"+a.ID, nil, 404, userB)
	request("DELETE", "/v1/credentials/"+a.ID, nil, 204, userA)
	request("GET", "/v1/credentials", nil, 403, userB, extension)

}

type testIdentity struct{}

func (testIdentity) Authenticate(_ context.Context, authorization, _ string) (string, error) {
	switch authorization {
	case "Bearer user-a":
		return "user-a", nil
	case "Bearer user-b":
		return "user-b", nil
	case "Bearer offline":
		return "", identityclient.ErrIdentityUnavailable
	default:
		return "", identityclient.ErrIdentityRequired
	}
}
