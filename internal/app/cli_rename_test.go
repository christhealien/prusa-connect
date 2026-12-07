package app

import (
	"bytes"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/prusa3d/prusa-connect/internal/platform/auth"
	"github.com/prusa3d/prusa-connect/internal/platform/auth/local"
)

// An operator recovers an administrator who no longer knows their username
// from a shell on the machine. The person logs in under the new name with the
// password they had, and the old name is refused.
func TestRenameChangesAUsernameFromTheShell(t *testing.T) {
	t.Parallel()

	path, core := cliConfig(t)

	var out bytes.Buffer

	require.NoError(t, Admin(t.Context(), &out,
		[]string{"create", "--config", path, "--name", "ada@example.com", "--password", testPassword}))
	require.NoError(t, Admin(t.Context(), &out,
		[]string{"create", "--config", path, "--name", "grace@example.com", "--password", testPassword}))

	out.Reset()
	// The old name is folded like every lookup here, and the flags take one
	// dash as the brief spells them.
	require.NoError(t, Admin(t.Context(), &out, []string{
		"rename", "-config", path, "-name", "ADA@example.com",
		"-new-name", "Lovelace@Example.com", "-display-name", "Ada Lovelace",
	}))
	require.Contains(t, out.String(), "ada@example.com (operator) is now lovelace@example.com")
	require.Contains(t, out.String(), `"Ada Lovelace"`)
	require.NotContains(t, out.String(), testPassword)

	local, _ := wiredAccountsOn(t, core, testHostAt(t, core.Authz.Database))

	_, err := local.Login(t.Context(), "lovelace@example.com", testPassword)
	require.NoError(t, err, "the new username does not log in")

	_, err = local.Login(t.Context(), "ada@example.com", testPassword)
	require.True(t, auth.Refused(err), "the old username still logs in")

	got, err := local.Get(t.Context(), "operator")
	require.NoError(t, err)
	require.Equal(t, "Ada Lovelace", got.DisplayName)
}

// A display name given empty on purpose takes the username, and one left off
// the line stays. A name another account holds is a failure and not a usage
// error, and changes nothing.
func TestRenameKeepsWhatTheLineLeavesOutAndRefusesAHeldName(t *testing.T) {
	t.Parallel()

	path, core := cliConfig(t)

	var out bytes.Buffer

	require.NoError(t, Admin(t.Context(), &out,
		[]string{"create", "--config", path, "--name", "ada@example.com", "--password", testPassword}))
	require.NoError(t, Admin(t.Context(), &out,
		[]string{"create", "--config", path, "--name", "grace@example.com", "--password", testPassword}))
	require.NoError(t, Admin(t.Context(), &out,
		[]string{"rename", "--config", path, "--name", "ada@example.com", "--display-name", "Ada"}))

	err := Admin(t.Context(), &out,
		[]string{"rename", "--config", path, "--name", "ada@example.com", "--new-name", "GRACE@example.com"})
	require.ErrorIs(t, err, local.ErrUsernameTaken)
	require.NotErrorIs(t, err, ErrUsage)

	require.NoError(t, Admin(t.Context(), &out,
		[]string{"rename", "--config", path, "--name", "ada@example.com", "--new-name", "ada.l@example.com"}))

	accounts, _ := wiredAccountsOn(t, core, testHostAt(t, core.Authz.Database))

	got, err := accounts.Get(t.Context(), "operator")
	require.NoError(t, err)
	require.Equal(t, "ada.l@example.com", got.Username)
	require.Equal(t, "Ada", got.DisplayName, "a display name left off the line changed")

	require.NoError(t, Admin(t.Context(), &out,
		[]string{"rename", "--config", path, "--name", "ada.l@example.com", "--display-name", ""}))

	got, err = accounts.Get(t.Context(), "operator")
	require.NoError(t, err)
	require.Equal(t, "ada.l@example.com", got.DisplayName, "an empty display name did not take the username")
}

// A line that names nothing to change, or nobody to change it on, is a usage
// error and opens no database.
func TestRenameRefusesALineItCannotActOn(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	missing := filepath.Join(dir, "config.yaml")

	var out bytes.Buffer

	for _, args := range [][]string{
		{"rename", "--config", missing, "--name", "ada@example.com"},
		{"rename", "--config", missing, "--new-name", "x@example.com"},
		{"rename", "--config", missing},
	} {
		out.Reset()
		require.ErrorIs(t, Admin(t.Context(), &out, args), ErrUsage, "args %v", args)
	}

	path, _ := cliConfig(t)

	require.NoError(t, Admin(t.Context(), &out,
		[]string{"create", "--config", path, "--name", "ada@example.com", "--password", testPassword}))

	err := Admin(t.Context(), &out,
		[]string{"rename", "--config", path, "--name", "nobody", "--new-name", "x@example.com"})
	require.ErrorContains(t, err, "no account is held under the username \"nobody\"")
	require.NotErrorIs(t, err, ErrUsage)
}

// A rename from the shell beside a running server leaves the person's session
// working, and the server reads the new name on its next request with no
// restart.
func TestARenameFromTheShellKeepsTheSessionOfTheRunningServer(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	running := start(t, dir, bearerStreamConfig(dir))

	owner := signUpTheOwner(t, running)

	var out bytes.Buffer

	require.NoError(t, Admin(t.Context(), &out, []string{
		"rename", "--config", filepath.Join(dir, "config.yaml"),
		"--name", testOwner, "--new-name", "boss@example.com", "--display-name", "The Boss",
	}))

	who := send(t, running, http.MethodGet, "/api/v1/principal", "", owner)
	require.Equal(t, http.StatusOK, who.status, "the session ended with the rename: %s", who.body)
	require.Contains(t, who.body, `"username":"boss@example.com"`)
	require.Contains(t, who.body, `"display_name":"The Boss"`)

	logInOver(t, running, "boss@example.com", testPassword)
}
