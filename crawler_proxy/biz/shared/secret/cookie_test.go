package secret

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCookieKeyPersistsAndMissingStoredKeyIsRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "key")
	first, err := LoadCookieCipher(path, true)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatal("key permissions")
	}
	data := first.Seal(nil, nil, []byte("private"), []byte("owner"))
	second, err := LoadCookieCipher(path, false)
	if err != nil {
		t.Fatal(err)
	}
	result, err := second.Open(nil, nil, data, []byte("owner"))
	if err != nil || string(result) != "private" {
		t.Fatal("key changed on restart")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCookieCipher(path, false); err == nil {
		t.Fatal("silently replaced missing encryption key")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("replacement file created")
	}
}
