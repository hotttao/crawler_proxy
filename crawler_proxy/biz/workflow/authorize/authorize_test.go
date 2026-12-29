package authorize

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	d "media_harness/crawler_proxy/biz/domain/credential"
	"media_harness/crawler_proxy/biz/shared/secret"
)

type proofFixture struct {
	proof d.Proof
	err   error
}

func (f proofFixture) Prepare(context.Context, string, d.Request, d.Intent) error {
	panic("unexpected prepare")
}

func (f proofFixture) Verify(context.Context, string, string, string) (d.Proof, error) {
	return f.proof, f.err
}

func (f proofFixture) StopForCredential(context.Context, string, string) (int64, error) {
	panic("unexpected mutation")
}

// A verifier outage, rejection or wrong owner must fail before any data access.
func TestUnverifiedProof(t *testing.T) {
	ctx := t.Context()
	id := uuid.NewString()
	req := d.Request{BrowserID: uuid.NewString(), Platform: "dy", Purposes: []string{"detail"}, ExpiresAt: time.Now().Add(time.Hour)}
	key, err := secret.LoadCookieCipher(filepath.Join(t.TempDir(), "key"), true)
	if err != nil {
		t.Fatal(err)
	}
	disabled := New(nil, nil, key, nil, proofFixture{})
	if _, err := disabled.Begin(ctx, "owner", req); !errors.Is(err, d.ErrVerifierUnavailable) {
		t.Fatal("unverified begin")
	}
	if _, err := disabled.Confirm(ctx, "owner", id, "ref"); !errors.Is(err, d.ErrVerifierUnavailable) {
		t.Fatal("unverified confirm")
	}
	for _, tc := range []struct{ err, want error }{
		{nil, d.ErrUnavailable},
		{d.ErrUnavailable, d.ErrUnavailable},
		{errors.New("upstream detail must stay private"), d.ErrVerifierUnavailable},
	} {
		material := []byte("synthetic")
		f := proofFixture{d.Proof{OwnerID: "other", IntentID: id, Request: req, AccountRef: "opaque", Material: material}, tc.err}
		w := New(nil, nil, key, f, f)
		if _, err := w.Confirm(ctx, "owner", id, "ref"); err != tc.want {
			t.Fatal("incorrect proof rejection", err)
		}
		if !bytes.Equal(material, make([]byte, len(material))) {
			t.Fatal("material retained after rejection")
		}
	}
}
