package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/prusa3d/prusa-connect/internal/authz"
	"github.com/prusa3d/prusa-connect/internal/platform/auth"
	"github.com/prusa3d/prusa-connect/internal/platform/auth/dbstore"
	"github.com/prusa3d/prusa-connect/internal/platform/auth/session"
	"github.com/prusa3d/prusa-connect/internal/transport/http/httpapi"
	"github.com/prusa3d/prusa-connect/sdk/fault"
)

// TestARenamedPersonKeepsTheirRoleTheirPrinterAndTheirSession renames a person
// over the real handlers, the real account store and the real graph, and reads
// back what a rename must not move. The role and the printer grant name the
// account's id, so they stay. The session names it too, so it stays, and the
// principal it resolves to reads the new names. The old username stops
// logging in and the new one starts.
func TestARenamedPersonKeepsTheirRoleTheirPrinterAndTheirSession(t *testing.T) {
	t.Parallel()

	host := testHost(t)

	store, err := dbstore.NewCredentials(host.db, host.engine)
	require.NoError(t, err)

	verifier := auth.NewVerifier(store, nil)
	principals := session.NewPrincipals(verifier, discard(), httpapi.StreamPaths()...)

	local, err := openAccounts(t.Context(), localCore(t), host, store, verifier, discard())
	require.NoError(t, err)

	_, err = local.Setup(t.Context(), httpapi.NewAccount{Username: testOwner, Password: testPassword})
	require.NoError(t, err)

	owner, err := local.Login(t.Context(), testOwner, testPassword)
	require.NoError(t, err)

	bob, err := local.Create(t.Context(), httpapi.NewAccount{
		Username: "bob@example.com", DisplayName: "Bob", Password: "bob's password",
	})
	require.NoError(t, err)

	operator, err := authz.ParseSubject("user:operator")
	require.NoError(t, err)

	bobSubject, err := authz.ParseSubject("user:" + bob.ID)
	require.NoError(t, err)

	// A printer that arrived, so the graph has a device to answer about.
	printerID := arrive(t, planeOn(t, host.graph), "SIM-RENAME")

	require.NoError(t, host.graph.SetOrgRole(t.Context(), operator, bobSubject, authz.RelOperator))
	require.NoError(t, host.graph.Write(t.Context(),
		tuple(t, authz.TypeDevice, printerID, authz.RelViewer, bobSubject.String())))

	bobsSession, err := local.Login(t.Context(), "bob@example.com", "bob's password")
	require.NoError(t, err)

	printer := tuple(t, authz.TypeDevice, printerID, authz.RelViewer, bobSubject.String()).Object()

	heldBefore, err := host.graph.Can(t.Context(), bobSubject, authz.ActionObserve, printer)
	require.NoError(t, err)
	require.True(t, heldBefore, "the printer grant did not work before the rename, so this test proves nothing")

	api, err := httpapi.New(httpapi.Config{
		Version:     "test",
		Logger:      discard(),
		Principals:  credentialPrincipals{inner: principals},
		Sessions:    noIssuer{},
		Accounts:    local,
		Credentials: apiCredentials{store: store, verifier: verifier, now: time.Now, resolve: principals.Resolve},
		Grants:      host.graph,
		Resources:   unusedResources{},
		Presets:     unusedPresets{},
		Endpoints:   unusedEndpoints{},
		Readiness:   unusedReadiness{},
		Events:      unusedEvents{},
		Devices:     unusedDevices{},
		Stores:      unusedStores{},
	})
	require.NoError(t, err)

	served := httptest.NewServer(api.Handler())
	t.Cleanup(served.Close)

	send := func(method, token, path, body string) (int, string) {
		t.Helper()

		request, requestErr := http.NewRequestWithContext(t.Context(), method, served.URL+path,
			strings.NewReader(body))
		require.NoError(t, requestErr)

		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer "+token)

		response, doErr := http.DefaultClient.Do(request)
		require.NoError(t, doErr)

		defer func() { _ = response.Body.Close() }()

		read, readErr := io.ReadAll(response.Body)
		require.NoError(t, readErr)

		return response.StatusCode, string(read)
	}

	// Bob is not an administrator, so he may not pick his own name.
	status, body := send(http.MethodPatch, bobsSession.Token, "/api/v1/auth/accounts/"+bob.ID,
		`{"username":"robert@example.com"}`)
	require.Equal(t, http.StatusForbidden, status, body)

	// A name another account holds is the conflict, and nothing changes.
	status, body = send(http.MethodPatch, owner.Token, "/api/v1/auth/accounts/"+bob.ID,
		`{"username":"OWNER@example.com"}`)
	require.Equal(t, http.StatusConflict, status, body)
	require.Contains(t, body, fault.AuthAccountExists.Code().String())

	status, body = send(http.MethodPatch, owner.Token, "/api/v1/auth/accounts/"+bob.ID,
		`{"username":"Robert@Example.com","display_name":"Robert"}`)
	require.Equal(t, http.StatusOK, status, body)

	var renamed httpapi.Account
	require.NoError(t, json.Unmarshal([]byte(body), &renamed))
	require.Equal(t, bob.ID, renamed.ID)
	require.Equal(t, "robert@example.com", renamed.Username)
	require.Equal(t, "Robert", renamed.DisplayName)
	require.Equal(t, "operator", renamed.Role, "the rename answer lost the role")

	// The grants, read by paths the handler does not take. The printer tuple is
	// read from its table, because the org role alone would already let Bob
	// observe the printer, and a check through the graph could not tell.
	var printerGrants int

	require.NoError(t, host.db.QueryRowContext(t.Context(), host.engine.Q(
		`SELECT COUNT(*) FROM authz_tuple WHERE object_type = 'device' AND object_id = ? AND relation = ?
			AND subject_type = 'user' AND subject_id = ?`), printerID, string(authz.RelViewer), bob.ID).
		Scan(&printerGrants))
	require.Equal(t, 1, printerGrants, "the printer grant did not survive the rename")

	held, err := host.graph.Can(t.Context(), bobSubject, authz.ActionObserve, printer)
	require.NoError(t, err)
	require.True(t, held, "the renamed person may no longer observe the printer")

	org, err := authz.NewObject(authz.TypeOrg, "local")
	require.NoError(t, err)

	tuples, err := host.graph.Grants(t.Context(), operator, org)
	require.NoError(t, err)
	require.Contains(t, orgRelationsOf(tuples, bobSubject), authz.RelOperator, "the role did not survive the rename")

	// The session Bob already held still works, and names him by his new name.
	status, body = send(http.MethodGet, bobsSession.Token, "/api/v1/principal", "")
	require.Equal(t, http.StatusOK, status, body)
	require.Contains(t, body, `"username":"robert@example.com"`)
	require.Contains(t, body, `"display_name":"Robert"`)

	_, err = local.Login(t.Context(), "bob@example.com", "bob's password")
	require.Error(t, err, "the old username still logs in")

	_, err = local.Login(t.Context(), "robert@example.com", "bob's password")
	require.NoError(t, err, "the new username does not log in")
}

// TestARenameLeavesTheLastAdministratorGuardInPlace renames the only
// administrator and then tries to take the role away. The guard counts the
// role on the account's id, which a rename keeps, so it still refuses.
func TestARenameLeavesTheLastAdministratorGuardInPlace(t *testing.T) {
	t.Parallel()

	host := testHost(t)
	local, _ := wiredAccountsOn(t, localCore(t), host)

	_, err := local.Setup(t.Context(), httpapi.NewAccount{Username: testOwner, Password: testPassword})
	require.NoError(t, err)

	_, err = local.Rename(t.Context(), "operator", httpapi.Renaming{Username: new("renamed@example.com")})
	require.NoError(t, err)

	operator, err := authz.ParseSubject("user:operator")
	require.NoError(t, err)

	err = host.graph.SetOrgRole(t.Context(), operator, operator, authz.RelViewer)
	require.Error(t, err, "the renamed last administrator was demoted")
	require.Contains(t, err.Error(), "only account holding the admin role")

	info, err := local.Info(t.Context())
	require.NoError(t, err)
	require.False(t, info.NeedsSetup, "a rename reopened the setup path")

	_, err = local.Setup(t.Context(), httpapi.NewAccount{Username: testOwner, Password: testPassword})
	require.Error(t, err, "the old username took the first-administrator path")
}

// orgRelationsOf is every org relation one subject holds among the tuples.
func orgRelationsOf(tuples []authz.Tuple, subject authz.Subject) []authz.Relation {
	var out []authz.Relation

	for _, held := range tuples {
		if held.Subject().String() == subject.String() {
			out = append(out, held.Relation())
		}
	}

	return out
}
