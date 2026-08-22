// Package secrets manages casa.secrets.yml, the age-encrypted secret store.
//
// Casa owns this file completely. Only `casa secrets` subcommands write it, and
// they rewrite it in full every time, so anything a human adds to it - comments
// included - is expected to be lost. That total ownership is what keeps the
// store simple: there is no need to preserve a human's formatting, because
// there is no human formatting to preserve.
package secrets

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"filippo.io/age"
	"go.yaml.in/yaml/v3"
)

// Filename is the name the store is expected to have in the project directory.
const Filename = "casa.secrets.yml"

// header is written above the document on every save. It is part of the
// rendered bytes, so changing it rewrites every store - see render.
const header = "# Managed by casa. Edit with `casa secrets`, not by hand.\n" +
	"# Values are age-encrypted; names and recipients are plaintext.\n"

// indent is the encoder indentation, set in exactly one place. The yaml default
// is 4; two matches how the rest of casa's YAML reads.
const indent = 2

// Store is the contents of casa.secrets.yml.
//
// Recipients maps a label to an age public key. The label exists so a key has a
// name in the file without needing a comment, which a full rewrite would
// discard. Secrets maps a name to armored age ciphertext.
type Store struct {
	Recipients map[string]string `yaml:"recipients"`
	Secrets    map[string]string `yaml:"secrets"`

	// path is where the store was loaded from, and where Save writes.
	path string
}

// Path is the file this store reads and writes.
func (s *Store) Path() string { return s.path }

// DefaultPath is the store's location: alongside casa.yml in the working
// directory. Config integration will later resolve this against the project
// directory instead, which is why callers go through here rather than using
// Filename directly.
func DefaultPath() string { return Filename }

// Load reads the store at path. A missing file is not an error - it is an empty
// store, so the first `casa secrets set` in a project works without ceremony.
func Load(path string) (*Store, error) {
	s := &Store{path: path}

	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		s.init()
		return s, nil
	}
	if err != nil {
		return nil, err
	}

	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(s); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	s.path = path
	s.init()

	if err := s.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

// init replaces nil maps with empty ones, so the rendered shape does not depend
// on which keys happened to be present in the file.
func (s *Store) init() {
	if s.Recipients == nil {
		s.Recipients = map[string]string{}
	}
	if s.Secrets == nil {
		s.Secrets = map[string]string{}
	}
}

// validate checks what can be checked without an identity: that every recipient
// is a usable age key, and that every secret is at least shaped like armored
// ciphertext. Whether a secret actually decrypts is not knowable here, and is
// reported when something tries.
func (s *Store) validate() error {
	for _, label := range sortedKeys(s.Recipients) {
		if label == "" {
			return errors.New("recipients: empty label")
		}
		if _, err := age.ParseX25519Recipient(s.Recipients[label]); err != nil {
			return fmt.Errorf("recipient %q: %w", label, err)
		}
	}
	for _, name := range sortedKeys(s.Secrets) {
		if name == "" {
			return errors.New("secrets: empty name")
		}
		if !looksArmored(s.Secrets[name]) {
			return fmt.Errorf("secret %q: not age-encrypted (expected an armored AGE ENCRYPTED FILE block)", name)
		}
	}
	return nil
}

func looksArmored(s string) bool {
	return strings.Contains(s, "-----BEGIN AGE ENCRYPTED FILE-----") &&
		strings.Contains(s, "-----END AGE ENCRYPTED FILE-----")
}

// Names returns the secret names in sorted order.
func (s *Store) Names() []string { return sortedKeys(s.Secrets) }

// RecipientLabels returns the recipient labels in sorted order.
func (s *Store) RecipientLabels() []string { return sortedKeys(s.Recipients) }

// Has reports whether a secret of that name is in the store.
func (s *Store) Has(name string) bool {
	_, ok := s.Secrets[name]
	return ok
}

// Remove deletes a secret.
func (s *Store) Remove(name string) error {
	if !s.Has(name) {
		return fmt.Errorf("no secret named %q%s", name, known(s.Names()))
	}
	delete(s.Secrets, name)
	return nil
}

// render produces the bytes of the store.
//
// These bytes are a pure function of the store's contents plus the encoder, so
// a change here rewrites every store at once - which would make a formatting
// change indistinguishable from a content change in review. The golden-file
// test exists to make that a deliberate decision rather than a surprise in
// someone's diff.
//
// Two properties come from the encoder and are relied on: map keys are sorted,
// so Go's random map iteration order never reaches the output; and multi-line
// strings are emitted as literal block scalars, so armored ciphertext stays
// readable without forcing a style. The chomping indicator is decided purely by
// the value's trailing byte, which is why ciphertext is normalized on the way
// in - see normalizeCiphertext.
func (s *Store) render() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString(header)

	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(indent)
	if err := enc.Encode(s); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Save writes the store, replacing it atomically.
func (s *Store) Save() error {
	data, err := s.render()
	if err != nil {
		return err
	}
	return writeAtomic(s.path, data)
}

// writeAtomic writes via a temp file in the same directory and renames over the
// target, so a crash mid-write cannot leave the store truncated. The temp file
// holds only what the store holds - ciphertext and public keys - so this puts
// no plaintext on disk.
func writeAtomic(path string, data []byte) (err error) {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(tmp)
		}
	}()

	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	// CreateTemp makes 0600; the store is committed ciphertext, not a secret.
	if err = os.Chmod(tmp, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// known renders a "(known: ...)" suffix for not-found errors, so a typo shows
// its alternatives instead of just failing.
func known(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return " (known: " + strings.Join(names, ", ") + ")"
}
