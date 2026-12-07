package local_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/prusa3d/prusa-connect/internal/platform/auth/local"
	"github.com/prusa3d/prusa-connect/sdk/authapi"
)

// addColleague creates a second account, so a rename has a name to collide
// with.
func addColleague(t *testing.T, accounts *local.Accounts) local.Account {
	t.Helper()

	added, err := accounts.Create(t.Context(), local.NewAccount{
		Username:    "colleague@example.com",
		DisplayName: "A Colleague",
		Password:    []byte(goodPassword),
	})
	require.NoError(t, err)

	return added
}

// TestARenamedPersonLogsInUnderTheNewNameOnly is the rename itself. The id
// stays, so the session a login mints names the same subject as before, and
// the old username is refused like any name nobody holds.
func TestARenamedPersonLogsInUnderTheNewNameOnly(t *testing.T) {
	t.Parallel()

	accounts, _ := newAccounts(t)
	owner := setUp(t, accounts)

	renamed, err := accounts.Rename(t.Context(), owner.ID, local.Renaming{
		Username:    new("  New.Owner@Example.com "),
		DisplayName: new("The Owner"),
	})
	require.NoError(t, err)
	require.Equal(t, owner.ID, renamed.ID, "a rename moved the account to another id")
	require.Equal(t, "new.owner@example.com", renamed.Username, "the new username was not folded")
	require.Equal(t, "The Owner", renamed.DisplayName)
	require.Empty(t, renamed.Hash, "a rename answered the password hash")

	identity, err := accounts.VerifyCredentials(t.Context(), "NEW.owner@example.com", goodPassword)
	require.NoError(t, err)
	require.Equal(t, owner.ID, identity.Subject)

	_, err = accounts.VerifyCredentials(t.Context(), "owner@example.com", goodPassword)
	require.ErrorIs(t, err, authapi.ErrInvalidCredentials, "the old username still logs in")
}

// TestARenameFollowsTheRulesOfCreation holds the bounds, the duplicate and the
// two cases that look like duplicates and are not: the person's own name in
// another case, and their own name unchanged.
func TestARenameFollowsTheRulesOfCreation(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		change      local.Renaming
		wantErr     error
		wantName    string
		wantDisplay string
	}{
		"another account's name": {
			change:  local.Renaming{Username: new("Colleague@Example.com")},
			wantErr: local.ErrUsernameTaken,
		},
		"a change of case alone": {
			change:      local.Renaming{Username: new("OWNER@example.com")},
			wantName:    "owner@example.com",
			wantDisplay: "owner@example.com",
		},
		"an empty username": {
			change:  local.Renaming{Username: new("   ")},
			wantErr: local.ErrInvalidAccount,
		},
		"a username with whitespace inside": {
			change:  local.Renaming{Username: new("two words")},
			wantErr: local.ErrInvalidAccount,
		},
		"a username one byte over the limit": {
			change:  local.Renaming{Username: new(strings.Repeat("a", local.MaxUsernameBytes+1))},
			wantErr: local.ErrInvalidAccount,
		},
		"a username at the limit": {
			change:      local.Renaming{Username: new(strings.Repeat("a", local.MaxUsernameBytes))},
			wantName:    strings.Repeat("a", local.MaxUsernameBytes),
			wantDisplay: strings.Repeat("a", local.MaxUsernameBytes),
		},
		"a display name one byte over the limit": {
			change:  local.Renaming{DisplayName: new(strings.Repeat("d", local.MaxDisplayNameBytes+1))},
			wantErr: local.ErrInvalidAccount,
		},
		"an empty display name takes the username": {
			change:      local.Renaming{DisplayName: new("")},
			wantName:    "owner@example.com",
			wantDisplay: "owner@example.com",
		},
		"a display name alone keeps the username": {
			change:      local.Renaming{DisplayName: new("Owner")},
			wantName:    "owner@example.com",
			wantDisplay: "Owner",
		},
		"a display name that was the username follows it": {
			change:      local.Renaming{Username: new("boss@example.com")},
			wantName:    "boss@example.com",
			wantDisplay: "boss@example.com",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			accounts, store := newAccounts(t)
			owner := setUp(t, accounts)
			addColleague(t, accounts)

			before, err := store.ByID(t.Context(), owner.ID)
			require.NoError(t, err)

			renamed, err := accounts.Rename(t.Context(), owner.ID, tc.change)

			after, readErr := store.ByID(t.Context(), owner.ID)
			require.NoError(t, readErr)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Equal(t, before, after, "a refused rename changed the row")

				return
			}

			require.NoError(t, err)
			require.Equal(t, tc.wantName, renamed.Username)
			require.Equal(t, tc.wantDisplay, renamed.DisplayName)
			require.Equal(t, tc.wantName, after.Username, "the store holds another username than the answer")
			require.Equal(t, tc.wantDisplay, after.DisplayName)
			require.Equal(t, before.Hash, after.Hash, "a rename touched the password")
			require.Equal(t, before.Generation, after.Generation, "a rename ended the credentials")
		})
	}
}

// TestADisplayNameOfItsOwnStaysThroughAUsernameChange is the other half of the
// follow rule: a label somebody chose is not replaced by a username.
func TestADisplayNameOfItsOwnStaysThroughAUsernameChange(t *testing.T) {
	t.Parallel()

	accounts, _ := newAccounts(t)
	setUp(t, accounts)
	colleague := addColleague(t, accounts)

	renamed, err := accounts.Rename(t.Context(), colleague.ID, local.Renaming{Username: new("c@example.com")})
	require.NoError(t, err)
	require.Equal(t, "A Colleague", renamed.DisplayName)
}

// TestRenamingNobodyIsANotFound keeps an id nobody holds from reading as a
// store failure, which would answer 500.
func TestRenamingNobodyIsANotFound(t *testing.T) {
	t.Parallel()

	accounts, _ := newAccounts(t)
	setUp(t, accounts)

	_, err := accounts.Rename(t.Context(), "u-nobody", local.Renaming{Username: new("x@example.com")})
	require.ErrorIs(t, err, local.ErrNoAccount)
}

// TestARenameLeavesTheLastAccountGuardInPlace is the first-run door. A rename
// neither adds nor removes a row, so the only account is still refused a
// delete and the setup path stays shut.
func TestARenameLeavesTheLastAccountGuardInPlace(t *testing.T) {
	t.Parallel()

	accounts, _ := newAccounts(t)
	owner := setUp(t, accounts)

	_, err := accounts.Rename(t.Context(), owner.ID, local.Renaming{Username: new("renamed@example.com")})
	require.NoError(t, err)

	require.ErrorIs(t, accounts.Delete(t.Context(), owner.ID), local.ErrLastAccount)

	needed, err := accounts.NeedsSetup(t.Context())
	require.NoError(t, err)
	require.False(t, needed, "a rename reopened the setup path")

	_, err = accounts.CreateFirst(t.Context(), "operator", local.NewAccount{
		Username: "owner@example.com", Password: []byte(goodPassword),
	})
	require.ErrorIs(t, err, local.ErrSetupClosed, "the old username took the first-administrator path")
}

// TestAStoreThatCannotAnswerFailsTheRename keeps a broken store from reading
// as a missing account.
func TestAStoreThatCannotAnswerFailsTheRename(t *testing.T) {
	t.Parallel()

	accounts, store := newAccounts(t)
	owner := setUp(t, accounts)

	broken := errors.New("disk on fire")
	store.Break(broken)

	_, err := accounts.Rename(t.Context(), owner.ID, local.Renaming{Username: new("x@example.com")})
	require.ErrorIs(t, err, broken)
	require.NotErrorIs(t, err, local.ErrNoAccount)
}
