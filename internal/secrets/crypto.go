package secrets

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"
	"filippo.io/age/armor"
)

// EnvIdentity names the environment variable holding an age identity as key
// text. It takes precedence over the identity file, which is what makes CI
// possible without writing a key to disk.
const EnvIdentity = "CASA_IDENTITY"

// ErrNoRecipients is returned when a secret would be encrypted to nobody.
var ErrNoRecipients = errors.New("no recipients")

// Set encrypts plaintext to every recipient and stores it under name.
//
// This never needs an identity: encryption only requires public keys, so
// adding or rotating a secret works on a machine that cannot read the store.
func (s *Store) Set(name string, plaintext []byte) error {
	recipients, err := s.recipients()
	if err != nil {
		return err
	}
	ciphertext, err := encrypt(plaintext, recipients)
	if err != nil {
		return fmt.Errorf("secret %q: %w", name, err)
	}
	s.Secrets[name] = ciphertext
	return nil
}

// AddRecipient adds a public key and re-encrypts every existing secret so the
// new recipient can read them.
//
// Re-keying is decrypt-then-re-encrypt, so this needs an identity that can
// already read the store. A machine that only ever writes secrets cannot add a
// recipient, which is worth saying plainly rather than surfacing as an age
// error about no matching identity.
func (s *Store) AddRecipient(label, key string, id age.Identity) error {
	if label == "" {
		return errors.New("recipient label cannot be empty")
	}
	if _, err := age.ParseX25519Recipient(key); err != nil {
		return fmt.Errorf("recipient %q: %w", label, err)
	}
	if existing, ok := s.Recipients[label]; ok && existing != key {
		return fmt.Errorf("recipient %q already exists with a different key; remove it first", label)
	}

	plaintexts, err := s.decryptAll(id)
	if err != nil {
		return err
	}
	s.Recipients[label] = key
	return s.reencrypt(plaintexts)
}

// RemoveRecipient drops a public key and re-encrypts every secret so the
// removed recipient can no longer read them.
//
// Note what this does and does not do: the old ciphertext is gone from the
// store, but anyone who already had it keeps it. Removing a recipient is not a
// substitute for rotating the secrets themselves.
func (s *Store) RemoveRecipient(label string, id age.Identity) error {
	if _, ok := s.Recipients[label]; !ok {
		return fmt.Errorf("no recipient named %q%s", label, known(s.RecipientLabels()))
	}
	if len(s.Recipients) == 1 && len(s.Secrets) > 0 {
		return fmt.Errorf("recipient %q is the only one left; removing it would make every secret unreadable", label)
	}

	plaintexts, err := s.decryptAll(id)
	if err != nil {
		return err
	}
	delete(s.Recipients, label)
	return s.reencrypt(plaintexts)
}

// decryptAll reads every secret in the store, so they can be written back under
// a changed recipient set.
func (s *Store) decryptAll(id age.Identity) (map[string][]byte, error) {
	out := make(map[string][]byte, len(s.Secrets))
	for _, name := range s.Names() {
		plaintext, err := decrypt(s.Secrets[name], id)
		if err != nil {
			return nil, fmt.Errorf("secret %q: %w", name, err)
		}
		out[name] = plaintext
	}
	return out, nil
}

// reencrypt replaces every secret with a fresh encryption to the current
// recipient set. It is all-or-nothing: a failure leaves the store untouched, so
// a half-rekeyed store is never written.
func (s *Store) reencrypt(plaintexts map[string][]byte) error {
	if len(plaintexts) == 0 {
		return nil
	}
	recipients, err := s.recipients()
	if err != nil {
		return err
	}

	next := make(map[string]string, len(plaintexts))
	for name, plaintext := range plaintexts {
		ciphertext, err := encrypt(plaintext, recipients)
		if err != nil {
			return fmt.Errorf("secret %q: %w", name, err)
		}
		next[name] = ciphertext
	}
	s.Secrets = next
	return nil
}

// recipients parses the store's public keys, in sorted label order.
func (s *Store) recipients() ([]age.Recipient, error) {
	labels := s.RecipientLabels()
	if len(labels) == 0 {
		return nil, fmt.Errorf("%w: add one with `casa secrets add-recipient <label> <age1...>`", ErrNoRecipients)
	}
	out := make([]age.Recipient, 0, len(labels))
	for _, label := range labels {
		r, err := age.ParseX25519Recipient(s.Recipients[label])
		if err != nil {
			return nil, fmt.Errorf("recipient %q: %w", label, err)
		}
		out = append(out, r)
	}
	return out, nil
}

// encrypt produces armored ciphertext.
//
// age uses a fresh random file key every time, so encrypting the same plaintext
// twice gives different bytes. That is expected, and it is why the golden-file
// test renders fixed ciphertext rather than encrypting during the test.
func encrypt(plaintext []byte, recipients []age.Recipient) (string, error) {
	var buf bytes.Buffer
	armored := armor.NewWriter(&buf)
	w, err := age.Encrypt(armored, recipients...)
	if err != nil {
		return "", err
	}
	if _, err := w.Write(plaintext); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	if err := armored.Close(); err != nil {
		return "", err
	}
	return normalizeCiphertext(buf.String()), nil
}

// decrypt reads armored ciphertext.
func decrypt(ciphertext string, id age.Identity) ([]byte, error) {
	if id == nil {
		return nil, errors.New("no identity")
	}
	r, err := age.Decrypt(armor.NewReader(strings.NewReader(ciphertext)), id)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}

// normalizeCiphertext pins the trailing whitespace of a stored value.
//
// This is the one thing standing between the store and a spurious whole-file
// diff. The YAML emitter picks the block scalar's chomping indicator purely
// from the value's last byte: ending in a newline gives `|`, not ending in one
// gives `|-`. Normalizing here, at the single point where ciphertext enters the
// store, means the indicator cannot drift no matter what a caller hands us.
func normalizeCiphertext(s string) string {
	return strings.TrimRight(s, "\n") + "\n"
}

// Identity resolves the age identity used to read the store: CASA_IDENTITY as
// key text if set, otherwise the identity file.
//
// Generating identities is deliberately out of scope - `age-keygen` already
// does it, and reimplementing it would be an option to maintain for no gain.
func Identity() (age.Identity, error) {
	if text := os.Getenv(EnvIdentity); strings.TrimSpace(text) != "" {
		ids, err := age.ParseIdentities(strings.NewReader(text))
		if err != nil {
			return nil, fmt.Errorf("$%s: %w", EnvIdentity, err)
		}
		return single(ids, "$"+EnvIdentity)
	}

	path, err := IdentityPath()
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("no age identity: set %s to the key text, or write one to %s (generate with `age-keygen`)", EnvIdentity, path)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	ids, err := age.ParseIdentities(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return single(ids, path)
}

// IdentityPath is where casa looks for an identity file.
func IdentityPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "casa", "identity.txt"), nil
}

func single(ids []age.Identity, source string) (age.Identity, error) {
	if len(ids) == 0 {
		return nil, fmt.Errorf("%s: no age identity found", source)
	}
	return ids[0], nil
}

// IdentityIfNeeded resolves an identity only when the store holds something to
// decrypt. Requiring one to add the first recipient to an empty store would be
// a chicken-and-egg problem: you cannot read what is not there yet.
func (s *Store) IdentityIfNeeded() (age.Identity, error) {
	if len(s.Secrets) == 0 {
		return nil, nil
	}
	return Identity()
}
