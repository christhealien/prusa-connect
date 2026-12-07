package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/prusa3d/prusa-connect/internal/authz"
	"github.com/prusa3d/prusa-connect/internal/transport/http/httpfault"
	"github.com/prusa3d/prusa-connect/sdk/fault"
)

const renamedID = "u0123456789abcdefghij"

// renameAccounts holds the administrator and one colleague, which is the least
// a rename needs: somebody to rename and a name to collide with.
func renameAccounts() *fakeAccounts {
	return &fakeAccounts{
		info: AuthInfo{Provider: "local", Credentials: true},
		rows: []Account{
			{ID: "operator", Username: "owner@example.com", DisplayName: "Owner"},
			{ID: renamedID, Username: "colleague@example.com", DisplayName: "A Colleague"},
		},
	}
}

// TestAnAdministratorRenamesAPerson is the 200. The answer is the account
// under its new names, with the subject a grant names and the role the graph
// still holds for it, because a rename keeps the id both are keyed by.
func TestAnAdministratorRenamesAPerson(t *testing.T) {
	t.Parallel()

	accounts := renameAccounts()
	grants := &exampleGrants{
		fakeGrantStore: &fakeGrantStore{},
		org: orgTuplesOf(t, []Account{
			{ID: renamedID, Grants: []string{"operator"}},
		}),
	}

	rec := call(t, accountServer(t, accounts, grants, fixedPrincipal("user:operator")).Handler(),
		http.MethodPatch, accountsPath+"/"+renamedID,
		`{"username":"colleague@workshop.example","display_name":"Colleague"}`)
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())

	var body Account
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, renamedID, body.ID)
	require.Equal(t, "colleague@workshop.example", body.Username)
	require.Equal(t, "Colleague", body.DisplayName)
	require.Equal(t, "user:"+renamedID, body.Subject)
	require.Equal(t, "operator", body.Role)

	require.Len(t, accounts.renamed, 1)
	require.Equal(t, "colleague@workshop.example", *accounts.renamed[0].Username)
	require.Equal(t, "Colleague", *accounts.renamed[0].DisplayName)
}

// TestARenameTellsAFieldLeftOutFromOneSentEmpty is why the body fields are
// pointers. An empty display name takes the username; a missing one keeps
// the label the person has.
func TestARenameTellsAFieldLeftOutFromOneSentEmpty(t *testing.T) {
	t.Parallel()

	accounts := renameAccounts()
	handler := serverWithAccounts(t, accounts, adminGrants()).Handler()

	rec := call(t, handler, http.MethodPatch, accountsPath+"/"+renamedID, `{"username":"c@example.com"}`)
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())

	rec = call(t, handler, http.MethodPatch, accountsPath+"/"+renamedID, `{"display_name":""}`)
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())

	require.Len(t, accounts.renamed, 2)
	require.Nil(t, accounts.renamed[0].DisplayName, "a display name left out reached the store as a value")
	require.Nil(t, accounts.renamed[1].Username, "a username left out reached the store as a value")
	require.NotNil(t, accounts.renamed[1].DisplayName)
	require.Empty(t, *accounts.renamed[1].DisplayName)
}

// TestARenameIsRefusedBeforeTheStore covers every answer that is not a 200, so
// each status the operation declares is one a caller can be given.
func TestARenameIsRefusedBeforeTheStore(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		path     string
		body     string
		grants   GrantStore
		storeErr error
		status   int
		code     fault.Code
	}{
		// This server answers a body it cannot read as it answers one that
		// breaks the schema, so a rename has no 400 of its own.
		"a body that is not JSON": {
			body: `{"username":`, status: http.StatusUnprocessableEntity, code: httpfault.CodeRequestInvalid(),
		},
		"a body that names nothing to change": {
			body: `{}`, status: http.StatusUnprocessableEntity, code: httpfault.CodeRequestInvalid(),
		},
		"an empty username": {
			body: `{"username":""}`, status: http.StatusUnprocessableEntity, code: httpfault.CodeRequestInvalid(),
		},
		"a username over the limit": {
			body:   `{"username":"` + strings.Repeat("a", 255) + `"}`,
			status: http.StatusUnprocessableEntity, code: httpfault.CodeRequestInvalid(),
		},
		"a display name over the limit": {
			body:   `{"display_name":"` + strings.Repeat("d", 129) + `"}`,
			status: http.StatusUnprocessableEntity, code: httpfault.CodeRequestInvalid(),
		},
		"a caller with no grant": {
			body: `{"username":"x@example.com"}`, grants: &grantingStore{allow: false},
			status: http.StatusForbidden, code: authz.CodeAccessDenied(),
		},
		"an id nobody holds": {
			path: accountsPath + "/u-nobody", body: `{"username":"x@example.com"}`,
			status: http.StatusNotFound, code: httpfault.CodeResourceNotFound(),
		},
		"a username another account holds": {
			body:     `{"username":"owner@example.com"}`,
			storeErr: fault.AuthAccountExists.New("an account already holds that username"),
			status:   http.StatusConflict, code: fault.AuthAccountExists.Code(),
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			accounts := renameAccounts()
			accounts.renameErr = tc.storeErr

			grants := tc.grants
			if grants == nil {
				grants = adminGrants()
			}

			path := tc.path
			if path == "" {
				path = accountsPath + "/" + renamedID
			}

			rec := call(t, serverWithAccounts(t, accounts, grants).Handler(), http.MethodPatch, path, tc.body)

			problem := requireProblem(t, rec, tc.status)
			if tc.code != (fault.Code{}) {
				require.Equal(t, tc.code, problem.Code, "body: %s", rec.Body.String())
			}

			if tc.storeErr == nil {
				require.Empty(t, accounts.renamed, "a refused rename reached the store")
			}

			require.Equal(t, "colleague@example.com", accounts.rows[1].Username, "a refused rename renamed")
		})
	}
}
