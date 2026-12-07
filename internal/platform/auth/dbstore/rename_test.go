package dbstore_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/prusa3d/prusa-connect/internal/platform/auth/local"
)

// A rename writes both names and nothing else, refuses a name another row
// holds through the unique index, takes the row's own name back, and tells a
// missing id from a collision. Each case reads the row back by a query of its
// own, the username lookup, so the write is checked by a second path.
func TestARenameWritesBothNamesAndRefusesAHeldOne(t *testing.T) {
	t.Parallel()

	forEachEngine(t, func(t *testing.T, e engine) {
		store := newAccounts(t, e)

		require.NoError(t, store.Create(t.Context(), anAccount("u1", "ada@example.com")))
		require.NoError(t, store.Create(t.Context(), anAccount("u2", "grace@example.com")))

		before, err := store.ByID(t.Context(), "u1")
		require.NoError(t, err)

		require.NoError(t, store.Rename(t.Context(), "u1", "lovelace@example.com", "Ada Lovelace"))

		got, err := store.ByUsername(t.Context(), "lovelace@example.com")
		require.NoError(t, err)
		require.Equal(t, "u1", got.ID)
		require.Equal(t, "Ada Lovelace", got.DisplayName)
		require.Equal(t, before.Hash, got.Hash, "a rename touched the password")
		require.Equal(t, before.CreatedAt, got.CreatedAt)
		require.Equal(t, before.PasswordAt, got.PasswordAt)
		require.Equal(t, before.Generation, got.Generation, "a rename ended the credentials")

		_, err = store.ByUsername(t.Context(), "ada@example.com")
		require.ErrorIs(t, err, local.ErrNoAccount, "the old username still answers")

		require.ErrorIs(t, store.Rename(t.Context(), "u1", "grace@example.com", "Grace"),
			local.ErrUsernameTaken)

		kept, err := store.ByID(t.Context(), "u1")
		require.NoError(t, err)
		require.Equal(t, "lovelace@example.com", kept.Username, "a refused rename changed the row")
		require.Equal(t, "Ada Lovelace", kept.DisplayName)

		// The row's own name, which the index holds for this row alone.
		require.NoError(t, store.Rename(t.Context(), "u1", "lovelace@example.com", "Ada"))

		require.ErrorIs(t, store.Rename(t.Context(), "nobody", "x@example.com", "X"), local.ErrNoAccount)

		count, err := store.Count(t.Context())
		require.NoError(t, err)
		require.Equal(t, 2, count, "a rename added or removed a row")
	})
}
