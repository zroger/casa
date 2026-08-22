package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/zroger/casa/internal/secrets"
)

var secretsCmd = &cobra.Command{
	Use:   "secrets",
	Short: "Manage the encrypted secret store",
	Long: "Manage " + secrets.Filename + ", the age-encrypted secret store.\n\n" +
		"Casa owns this file. These commands are the only thing that writes it,\n" +
		"and they rewrite it in full, so edits made by hand are lost.",
}

var secretsSetCmd = &cobra.Command{
	Use:   "set <name>",
	Short: "Add or replace a secret, reading the value from stdin",
	Long: "Add or replace a secret. The value is read from stdin, never from an\n" +
		"argument, so it stays out of shell history.\n\n" +
		"A single trailing newline is stripped, so `echo hunter2 | casa secrets set x`\n" +
		"stores what you meant rather than a value with a newline glued to it.",
	Example: "  printf %s \"$PASSWORD\" | casa secrets set db_password\n" +
		"  pbpaste | casa secrets set api_key",
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		value, err := readValue(cmd.InOrStdin())
		if err != nil {
			return err
		}

		store, err := secrets.Load(secrets.DefaultPath())
		if err != nil {
			return err
		}
		existed := store.Has(args[0])
		if err := store.Set(args[0], value); err != nil {
			return err
		}
		if err := store.Save(); err != nil {
			return err
		}

		verb := "Added"
		if existed {
			verb = "Updated"
		}
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "%s %s in %s\n", verb, args[0], store.Path())
		return nil
	},
}

var secretsRmCmd = &cobra.Command{
	Use:   "rm <name>",
	Short: "Remove a secret",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := secrets.Load(secrets.DefaultPath())
		if err != nil {
			return err
		}
		if err := store.Remove(args[0]); err != nil {
			return err
		}
		if err := store.Save(); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Removed %s from %s\n", args[0], store.Path())
		return nil
	},
}

var secretsLsCmd = &cobra.Command{
	Use:   "ls",
	Short: "List secret names and recipients",
	Long: "List what the store holds. Values are never printed - there is no\n" +
		"command that decrypts a secret to your terminal.",
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		store, err := secrets.Load(secrets.DefaultPath())
		if err != nil {
			return err
		}

		out := cmd.OutOrStdout()
		labels := store.RecipientLabels()
		names := store.Names()

		if len(labels) == 0 && len(names) == 0 {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "No store at %s\n", store.Path())
			return nil
		}

		_, _ = fmt.Fprintln(out, "RECIPIENTS")
		for _, label := range labels {
			_, _ = fmt.Fprintf(out, "  %s\t%s\n", label, store.Recipients[label])
		}
		_, _ = fmt.Fprintln(out, "SECRETS")
		for _, name := range names {
			_, _ = fmt.Fprintf(out, "  %s\n", name)
		}
		return nil
	},
}

var secretsAddRecipientCmd = &cobra.Command{
	Use:   "add-recipient <label> <age-public-key>",
	Short: "Add a recipient and re-encrypt every secret for it",
	Long: "Add an age public key that can read the store, then re-encrypt every\n" +
		"existing secret so the new recipient can read them.\n\n" +
		"Re-keying is decrypt-then-re-encrypt, so this needs an identity that can\n" +
		"already read the store. Generate keys with `age-keygen`.",
	Example: "  casa secrets add-recipient laptop age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p",
	Args:    cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := secrets.Load(secrets.DefaultPath())
		if err != nil {
			return err
		}

		// An empty store has nothing to re-encrypt, so adding the first
		// recipient works on a machine that holds no identity at all.
		id, err := store.IdentityIfNeeded()
		if err != nil {
			return err
		}
		if err := store.AddRecipient(args[0], args[1], id); err != nil {
			return err
		}
		if err := store.Save(); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Added recipient %s and re-encrypted %d secret(s)\n", args[0], len(store.Names()))
		return nil
	},
}

var secretsRmRecipientCmd = &cobra.Command{
	Use:   "rm-recipient <label>",
	Short: "Remove a recipient and re-encrypt every secret without it",
	Long: "Remove an age public key and re-encrypt every secret so it can no longer\n" +
		"be read with that key.\n\n" +
		"This does not undo the past: anyone who already copied the old ciphertext\n" +
		"keeps it. Removing a recipient is not a substitute for rotating secrets.",
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := secrets.Load(secrets.DefaultPath())
		if err != nil {
			return err
		}
		id, err := store.IdentityIfNeeded()
		if err != nil {
			return err
		}
		if err := store.RemoveRecipient(args[0], id); err != nil {
			return err
		}
		if err := store.Save(); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Removed recipient %s and re-encrypted %d secret(s)\n", args[0], len(store.Names()))
		return nil
	},
}

// readValue reads a secret value from stdin.
//
// Reading from a terminal is refused rather than supported: without disabling
// echo, a typed secret lands in the terminal's scrollback, which is a poor
// default for a tool whose job is secret hygiene. Piping covers the real
// workflows, and proper no-echo entry can be added later if it is wanted.
//
// The terminal check is os.ModeCharDevice, which is an approximation: it is
// also true of /dev/null and /dev/zero, so `casa secrets set x < /dev/null`
// gets the "pipe it in" message rather than "no value on stdin". Detecting a
// terminal exactly needs an ioctl (golang.org/x/term), which is not worth a
// dependency for a wrong-but-harmless error message on an empty input.
func readValue(in io.Reader) ([]byte, error) {
	if f, ok := in.(*os.File); ok {
		info, err := f.Stat()
		if err == nil && info.Mode()&os.ModeCharDevice != 0 {
			return nil, errors.New("refusing to read a secret from the terminal, because it would be echoed into your scrollback; pipe the value in instead:\n\n    printf %s \"$VALUE\" | casa secrets set <name>")
		}
	}

	value, err := io.ReadAll(in)
	if err != nil {
		return nil, err
	}
	if len(value) == 0 {
		return nil, errors.New("no value on stdin")
	}
	return trimOneNewline(value), nil
}

// trimOneNewline strips a single trailing line ending.
//
// `echo hunter2 | casa secrets set x` should store "hunter2", not "hunter2\n".
// A secret with a stray newline glued to it fails authentication somewhere far
// from here, and that is a much worse outcome than being unable to store a
// value that deliberately ends in a newline.
func trimOneNewline(b []byte) []byte {
	s := string(b)
	s = strings.TrimSuffix(s, "\n")
	s = strings.TrimSuffix(s, "\r")
	return []byte(s)
}

func init() {
	secretsCmd.AddCommand(
		secretsSetCmd,
		secretsRmCmd,
		secretsLsCmd,
		secretsAddRecipientCmd,
		secretsRmRecipientCmd,
	)
	rootCmd.AddCommand(secretsCmd)
}
