package credential

import (
	"context"
	"errors"
	"time"
)

const LocalOwner = "local"

// DefaultBrowserID labels uploads made without a browser identifier (e.g. CLI).
const DefaultBrowserID = "00000000-0000-0000-0000-000000000001"

var ErrUnavailable = errors.New("credential is unavailable for this platform")

var ErrNotFound = errors.New("credential resource not found")

type Credential struct {
	ID, OwnerID, BrowserID, Platform, Status string
	EncryptedCookie                          []byte
	UpdatedAt                                time.Time
}

type Repository interface {
	GetCredential(context.Context, string, string) (Credential, error)
	SaveCredential(context.Context, Credential) (Credential, error)
	ListCredentials(context.Context, string) ([]Credential, error)
	RevokeCredential(context.Context, string, string) error
}
type TxRunner interface {
	RunInTx(context.Context, func(context.Context) error) error
}
