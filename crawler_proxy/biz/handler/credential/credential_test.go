package credential

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"testing"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	d "media_harness/crawler_proxy/biz/domain/credential"
	"media_harness/crawler_proxy/biz/middleware"
	svc "media_harness/crawler_proxy/biz/service/credential"
)

type captureRepository struct{ saved d.Credential }

func (r *captureRepository) SaveCredential(_ context.Context, v d.Credential) (d.Credential, error) {
	r.saved = v
	return v, nil
}
func (r *captureRepository) ListCredentials(context.Context, string) ([]d.Credential, error) {
	return nil, nil
}
func (r *captureRepository) RevokeCredential(context.Context, string, string) error { return nil }

type directTx struct{}

func (directTx) RunInTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

func TestBrowserCookiePreservedWithoutPairParsing(t *testing.T) {
	block, err := aes.NewCipher(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	crypto, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		t.Fatal(err)
	}
	repo := new(captureRepository)
	previous := Service
	defer func() { Service = previous }()
	Service = svc.New(repo, directTx{}, crypto)
	h := server.New()
	h.Use(middleware.LocalAccess(Service, "127.0.0.1:8020"))
	h.PUT("/v1/credentials/:platform", UploadCredential)
	cookie := `=browser-value; sessionid=synthetic; browser-fragment; quoted="a;b";`
	data, err := json.Marshal(map[string]string{"cookie": cookie})
	if err != nil {
		t.Fatal(err)
	}
	result := ut.PerformRequest(h.Engine, "PUT", "/v1/credentials/dy", &ut.Body{Body: bytes.NewReader(data), Len: len(data)}, ut.Header{Key: "Content-Type", Value: "application/json"}).Result()
	if result.StatusCode() != 200 {
		t.Fatalf("browser cookie rejected: %d %s", result.StatusCode(), result.Body())
	}
	plain, err := crypto.Open(nil, nil, repo.saved.EncryptedCookie, []byte("local\x00"+d.DefaultBrowserID+"\x00dy"))
	if err != nil || string(plain) != cookie {
		t.Fatal("browser cookie was modified")
	}
	if bytes.Contains(result.Body(), []byte(cookie)) {
		t.Fatal("cookie leaked in response")
	}
	for _, value := range []string{"", "  ", "sid=synthetic\r\nInjected:value"} {
		data, _ := json.Marshal(map[string]string{"cookie": value})
		result := ut.PerformRequest(h.Engine, "PUT", "/v1/credentials/dy", &ut.Body{Body: bytes.NewReader(data), Len: len(data)}, ut.Header{Key: "Content-Type", Value: "application/json"}).Result()
		if result.StatusCode() != 422 {
			t.Fatal("unsafe empty/multiline header accepted")
		}
	}
}

func (r *captureRepository) GetCredential(_ context.Context, owner, id string) (d.Credential, error) {
	if r.saved.OwnerID != owner || r.saved.ID != id {
		return d.Credential{}, d.ErrNotFound
	}
	return r.saved, nil
}
