package secrets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
)

// A real armored age blob and a real public key. The golden test only renders,
// so this never needs to decrypt - which is the point: age uses a fresh random
// file key per encryption, so ciphertext is not reproducible and a golden test
// has to hold it fixed rather than generate it.
const (
	fixedKey    = "age1rexqqztyrvxxt9yfz50jydz09ey3tl8twnxq4ajjthg3uacpq94q09w9yr"
	fixedKey2   = "age1upv826vgw88tmu00cwzactedukaqr5rvxp6hwtqe7uwmpp6htdgsqg7zwh"
	fixedCipher = `-----BEGIN AGE ENCRYPTED FILE-----
YWdlLWVuY3J5cHRpb24ub3JnL3YxCi0+IFgyNTUxOSBOeVBEWFVZQ2ZYRnNKSTR2
d0hNSXlKK0lOb0lJMkJVWkQ4U0djMnN5YjBRCnRtOGxWMjhEcFBzamFuY0VkemRr
MGo1NzB4K0NCWkFiNjBLMURrS3ptQXcKLS0tIGl6MW14emViVks1SUo3S2VBWlZF
Y21Va1pJVlBoMGJqVmlsY0pqZVlMWkUK5dxtkrTBLFm1xwgJ348E7O9BJQFC1iNZ
fIsd3wbaKfmoYGo19j8w
-----END AGE ENCRYPTED FILE-----
`
)

// golden pins the rendered bytes. A change here rewrites every user's store at
// once, making a formatting change indistinguishable from a content change in
// review - so this test failing is a decision to make, not a nuisance to fix.
const golden = "# Managed by casa. Edit with `casa secrets`, not by hand.\n" +
	"# Values are age-encrypted; names and recipients are plaintext.\n" +
	`recipients:
  ci: age1upv826vgw88tmu00cwzactedukaqr5rvxp6hwtqe7uwmpp6htdgsqg7zwh
  laptop: age1rexqqztyrvxxt9yfz50jydz09ey3tl8twnxq4ajjthg3uacpq94q09w9yr
secrets:
  db_password: |
    -----BEGIN AGE ENCRYPTED FILE-----
    YWdlLWVuY3J5cHRpb24ub3JnL3YxCi0+IFgyNTUxOSBOeVBEWFVZQ2ZYRnNKSTR2
    d0hNSXlKK0lOb0lJMkJVWkQ4U0djMnN5YjBRCnRtOGxWMjhEcFBzamFuY0VkemRr
    MGo1NzB4K0NCWkFiNjBLMURrS3ptQXcKLS0tIGl6MW14emViVks1SUo3S2VBWlZF
    Y21Va1pJVlBoMGJqVmlsY0pqZVlMWkUK5dxtkrTBLFm1xwgJ348E7O9BJQFC1iNZ
    fIsd3wbaKfmoYGo19j8w
    -----END AGE ENCRYPTED FILE-----
`

func fixedStore(t *testing.T) *Store {
	t.Helper()
	return &Store{
		Recipients: map[string]string{"laptop": fixedKey, "ci": fixedKey2},
		Secrets:    map[string]string{"db_password": fixedCipher},
		path:       filepath.Join(t.TempDir(), Filename),
	}
}

func TestRenderGolden(t *testing.T) {
	got, err := fixedStore(t).render()
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != golden {
		t.Fatalf("rendered bytes changed.\n--- got ---\n%s\n--- want ---\n%s", got, golden)
	}
}

// TestRenderIsStable covers the failure the golden test cannot: that rendering
// the same store twice in one process agrees with itself. Map iteration order
// is randomized per range, so an unsorted encoder would show up here.
func TestRenderIsStable(t *testing.T) {
	s := fixedStore(t)
	for i := range 20 {
		got, err := s.render()
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != golden {
			t.Fatalf("render %d differed from the first", i)
		}
	}
}

// TestChompingIsNormalized is the regression for the one real determinism
// hazard: the YAML emitter picks a block scalar's chomping indicator from the
// value's last byte, so ciphertext arriving with or without a trailing newline
// would otherwise render as `|` or `|-`.
func TestChompingIsNormalized(t *testing.T) {
	variants := map[string]string{
		"as-is":             fixedCipher,
		"no trailing \\n":   strings.TrimRight(fixedCipher, "\n"),
		"many trailing \\n": fixedCipher + "\n\n\n",
	}
	for name, cipher := range variants {
		t.Run(name, func(t *testing.T) {
			s := fixedStore(t)
			s.Secrets["db_password"] = normalizeCiphertext(cipher)
			got, err := s.render()
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != golden {
				t.Fatalf("normalization did not converge:\n%s", got)
			}
			if !strings.Contains(string(got), "db_password: |\n") {
				t.Error("expected a clip-chomped block scalar (`|`)")
			}
		})
	}
}

func TestRoundTrip(t *testing.T) {
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), Filename)

	s, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Names()) != 0 {
		t.Fatal("a missing file should load as an empty store")
	}

	if err := s.AddRecipient("laptop", id.Recipient().String(), nil); err != nil {
		t.Fatalf("adding the first recipient to an empty store should not need an identity: %v", err)
	}
	if err := s.Set("db_password", []byte("hunter2")); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	reread, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decrypt(reread.Secrets["db_password"], id)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hunter2" {
		t.Fatalf("got %q, want %q", got, "hunter2")
	}
}

// TestWriteReadRenderIsStable checks that a saved store re-renders to the same
// bytes it was saved as, so `casa secrets` on an untouched store is a no-op.
func TestWriteReadRenderIsStable(t *testing.T) {
	path := filepath.Join(t.TempDir(), Filename)
	s := fixedStore(t)
	s.path = path
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	reread, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	second, err := reread.render()
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatalf("re-rendering a loaded store changed it:\n--- was ---\n%s\n--- now ---\n%s", first, second)
	}
}

func TestRekey(t *testing.T) {
	a, _ := age.GenerateX25519Identity()
	b, _ := age.GenerateX25519Identity()
	c, _ := age.GenerateX25519Identity()

	s := fixedStore(t)
	s.Recipients = map[string]string{}
	s.Secrets = map[string]string{}
	for label, id := range map[string]*age.X25519Identity{"a": a, "b": b} {
		if err := s.AddRecipient(label, id.Recipient().String(), a); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Set("db_password", []byte("hunter2")); err != nil {
		t.Fatal(err)
	}

	// c cannot read it yet.
	if _, err := decrypt(s.Secrets["db_password"], c); err == nil {
		t.Fatal("a non-recipient should not be able to decrypt")
	}

	if err := s.AddRecipient("c", c.Recipient().String(), a); err != nil {
		t.Fatal(err)
	}
	for label, id := range map[string]age.Identity{"a": a, "b": b, "c": c} {
		got, err := decrypt(s.Secrets["db_password"], id)
		if err != nil {
			t.Fatalf("%s cannot decrypt after rekey: %v", label, err)
		}
		if string(got) != "hunter2" {
			t.Fatalf("%s decrypted %q", label, got)
		}
	}

	// Removing a recipient locks them out of the store's current contents.
	if err := s.RemoveRecipient("c", a); err != nil {
		t.Fatal(err)
	}
	if _, err := decrypt(s.Secrets["db_password"], c); err == nil {
		t.Fatal("a removed recipient should not decrypt the re-encrypted value")
	}
}

// TestRekeyNeedsAnIdentity pins the error a write-only machine gets, so it says
// what is wrong instead of surfacing an age "no identity matched" failure.
func TestRekeyNeedsAnIdentity(t *testing.T) {
	a, _ := age.GenerateX25519Identity()
	s := fixedStore(t)
	s.Recipients = map[string]string{"a": a.Recipient().String()}
	s.Secrets = map[string]string{}
	if err := s.Set("x", []byte("v")); err != nil {
		t.Fatal(err)
	}
	if err := s.AddRecipient("b", fixedKey, nil); err == nil {
		t.Fatal("expected re-keying without an identity to fail")
	}
}

// TestRekeyIsAllOrNothing checks that a failed re-key leaves the store as it
// was, so a half-rekeyed file is never produced.
func TestRekeyIsAllOrNothing(t *testing.T) {
	a, _ := age.GenerateX25519Identity()
	wrong, _ := age.GenerateX25519Identity()

	s := fixedStore(t)
	s.Recipients = map[string]string{"a": a.Recipient().String()}
	s.Secrets = map[string]string{}
	if err := s.Set("one", []byte("1")); err != nil {
		t.Fatal(err)
	}
	if err := s.Set("two", []byte("2")); err != nil {
		t.Fatal(err)
	}
	before := map[string]string{"one": s.Secrets["one"], "two": s.Secrets["two"]}

	if err := s.AddRecipient("b", fixedKey, wrong); err == nil {
		t.Fatal("expected re-key with an unusable identity to fail")
	}
	for name, want := range before {
		if s.Secrets[name] != want {
			t.Errorf("secret %q changed despite a failed re-key", name)
		}
	}
	if _, ok := s.Recipients["b"]; ok {
		t.Error("recipient was added despite a failed re-key")
	}
}

func TestRefusals(t *testing.T) {
	t.Run("set with no recipients", func(t *testing.T) {
		s := fixedStore(t)
		s.Recipients = map[string]string{}
		if err := s.Set("x", []byte("v")); err == nil {
			t.Fatal("expected an error")
		}
	})

	t.Run("removing the last recipient", func(t *testing.T) {
		a, _ := age.GenerateX25519Identity()
		s := fixedStore(t)
		s.Recipients = map[string]string{"a": a.Recipient().String()}
		s.Secrets = map[string]string{}
		if err := s.Set("x", []byte("v")); err != nil {
			t.Fatal(err)
		}
		if err := s.RemoveRecipient("a", a); err == nil {
			t.Fatal("expected removing the only recipient to be refused")
		}
	})

	t.Run("malformed recipient key", func(t *testing.T) {
		s := fixedStore(t)
		if err := s.AddRecipient("bad", "not-an-age-key", nil); err == nil {
			t.Fatal("expected an error")
		}
	})

	t.Run("unknown secret", func(t *testing.T) {
		s := fixedStore(t)
		err := s.Remove("nope")
		if err == nil {
			t.Fatal("expected an error")
		}
		if !strings.Contains(err.Error(), "known: db_password") {
			t.Errorf("error should list known names, got: %v", err)
		}
	})
}

func TestLoadRejectsBadStores(t *testing.T) {
	cases := map[string]string{
		"unknown top-level key": "surprise: 1\n",
		"bad recipient":         "recipients:\n  a: nope\n",
		"non-ciphertext secret": "recipients: {}\nsecrets:\n  a: just-a-string\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), Filename)
			if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(path); err == nil {
				t.Fatal("expected Load to reject this store")
			}
		})
	}
}

// TestSaveFailureLeavesStoreIntact covers the atomic write: a failed save must
// not truncate the file, and must not leave a temp file behind.
func TestSaveFailureLeavesStoreIntact(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, Filename)

	s := fixedStore(t)
	s.path = path
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	// Make the directory unwritable so the temp file cannot be created.
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Skipf("cannot chmod the temp dir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	s.Secrets["another"] = fixedCipher
	if err := s.Save(); err == nil {
		t.Skip("directory is still writable (running as root?)")
	}

	_ = os.Chmod(dir, 0o700)
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(original) {
		t.Fatal("a failed save modified the store")
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("a temp file was left behind: %s", e.Name())
		}
	}
}
