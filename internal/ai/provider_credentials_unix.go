//go:build darwin || linux

package ai

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"block/internal/files"
	"block/internal/systemintegration"
)

const (
	providerCredentialPrefixKeyring = "BLOCKENC1K:"
	providerCredentialPrefixLocal   = "BLOCKENC1L:"
	providerCredentialService       = "Block AI credentials"
	providerCredentialAccount       = "master-key"
	providerCredentialTimeout       = 30 * time.Second
	providerMasterKeySize           = 32
	providerMasterKeyFile           = ".master.key"
)

func privateCredentialPath(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == uint32(os.Geteuid()) && info.Mode().Perm()&0o077 == 0
}

func lockProviderCredentials(f *os.File) (func(), error) {
	fd := int(f.Fd())
	for {
		err := syscall.Flock(fd, syscall.LOCK_EX)
		if !errors.Is(err, syscall.EINTR) {
			return func() { _ = syscall.Flock(fd, syscall.LOCK_UN) }, err
		}
	}
}

func syncCredentialDirectory(dir *os.Root) error {
	f, err := dir.Open(".")
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

func protectProviderCredentials(data []byte) ([]byte, error) {
	var (
		prefix string
		key    []byte
		err    error
	)
	if useKeyringForMasterKey() {
		key, err = loadKeyringMasterKey(true)
		if err == nil {
			prefix = providerCredentialPrefixKeyring
		} else if !errors.Is(err, errors.ErrUnsupported) {
			return nil, err
		}
	}
	if key == nil {
		key, err = loadLocalMasterKey(true)
		if err != nil {
			return nil, err
		}
		prefix = providerCredentialPrefixLocal
	}
	defer clear(key)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(prefix)+gcm.NonceSize(), len(prefix)+gcm.NonceSize()+len(data)+gcm.Overhead())
	copy(out, prefix)
	nonce := out[len(prefix) : len(prefix)+gcm.NonceSize()]
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(out, nonce, data, []byte(prefix)), nil
}

func unprotectProviderCredentials(data []byte) ([]byte, error) {
	var (
		prefix string
		key    []byte
		err    error
	)
	switch {
	case bytes.HasPrefix(data, []byte(providerCredentialPrefixKeyring)):
		prefix = providerCredentialPrefixKeyring
		key, err = loadKeyringMasterKey(false)
	case bytes.HasPrefix(data, []byte(providerCredentialPrefixLocal)):
		prefix = providerCredentialPrefixLocal
		key, err = loadLocalMasterKey(false)
	default:
		// Keep legacy plaintext JSON readable so existing users upgrade seamlessly.
		return data, nil
	}
	if err != nil {
		return nil, err
	}
	defer clear(key)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	payload := data[len(prefix):]
	if len(payload) < gcm.NonceSize() {
		return nil, errProviderCredentialsRead
	}
	nonce, ciphertext := payload[:gcm.NonceSize()], payload[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, []byte(prefix))
	if err != nil {
		return nil, errProviderCredentialsRead
	}
	return plaintext, nil
}

// useKeyringForMasterKey avoids macOS keychain prompts on unsigned dev/test builds.
func useKeyringForMasterKey() bool {
	if testing.Testing() {
		return false
	}
	if runtime.GOOS != "darwin" {
		return true
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	if !strings.Contains(exe, ".app/Contents/MacOS/") {
		return false
	}
	tmpDir := filepath.Clean(os.TempDir())
	return tmpDir == "" || !strings.HasPrefix(exe, tmpDir+string(filepath.Separator))
}

func loadKeyringMasterKey(createIfMissing bool) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), providerCredentialTimeout)
	defer cancel()
	encoded, err := systemintegration.Secret(ctx, "host.secrets.get", providerCredentialService, providerCredentialAccount, "")
	if err == nil {
		return decodeMasterKey(encoded)
	}
	if !createIfMissing || !errors.Is(err, keyring.ErrNotFound) {
		return nil, err
	}

	key := make([]byte, providerMasterKeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	encoded = base64.StdEncoding.EncodeToString(key)
	setCtx, setCancel := context.WithTimeout(context.Background(), providerCredentialTimeout)
	defer setCancel()
	if _, err := systemintegration.Secret(setCtx, "host.secrets.set", providerCredentialService, providerCredentialAccount, encoded); err != nil {
		clear(key)
		return nil, err
	}
	return key, nil
}

var localMasterKeyMu sync.Mutex

func loadLocalMasterKey(createIfMissing bool) ([]byte, error) {
	localMasterKeyMu.Lock()
	defer localMasterKeyMu.Unlock()
	dir := filepath.Join(files.AppDataDir(), providerCredentialsDir)
	if createIfMissing {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	dirInfo, err := root.Stat(".")
	if err != nil || !privateCredentialPath(dirInfo) {
		return nil, errProviderCredentialsRead
	}

	info, err := root.Lstat(providerMasterKeyFile)
	if err == nil {
		if !info.Mode().IsRegular() || !privateCredentialPath(info) {
			return nil, errProviderCredentialsRead
		}
		raw, err := root.ReadFile(providerMasterKeyFile)
		if err != nil {
			return nil, err
		}
		return decodeMasterKey(string(raw))
	}
	if !errors.Is(err, os.ErrNotExist) || !createIfMissing {
		return nil, err
	}

	key := make([]byte, providerMasterKeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	encoded := []byte(base64.StdEncoding.EncodeToString(key) + "\n")
	defer clear(encoded)

	tmp := ".master.key-" + newCredentialRef() + ".tmp"
	if err := writeProviderData(root, tmp, encoded); err != nil {
		clear(key)
		return nil, err
	}
	if err := root.Rename(tmp, providerMasterKeyFile); err != nil {
		_ = root.Remove(tmp)
		clear(key)
		return nil, err
	}
	_ = syncCredentialDirectory(root)
	return key, nil
}

func decodeMasterKey(encoded string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil || len(key) != providerMasterKeySize {
		clear(key)
		return nil, errProviderCredentialsRead
	}
	return key, nil
}
