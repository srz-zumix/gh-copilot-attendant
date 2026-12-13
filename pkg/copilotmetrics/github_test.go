package copilotmetrics

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/go-github/v93/github"
	"github.com/srz-zumix/go-gh-extension/pkg/gh/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGitHubFetcherAccountTypeByID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/user/125":
			_, _ = fmt.Fprint(w, `{"id":125,"type":"Organization","login":"fixture-renamed-org"}`)
		case "/user/126":
			_, _ = fmt.Fprint(w, `{"id":127,"type":"Organization"}`)
		case "/user/127":
			_, _ = fmt.Fprint(w, `{"id":127}`)
		default:
			t.Errorf("unexpected account lookup %q", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}

	}))
	t.Cleanup(server.Close)
	base := server.URL + "/"
	api, err := github.NewClient(github.WithHTTPClient(server.Client()), github.WithURLs(&base, nil))
	require.NoError(t, err)
	shared, err := client.NewClient(api)
	require.NoError(t, err)
	f := NewGitHubFetcher(shared, fixtureBillingMetricsSource())

	got, err := f.AccountTypeByID(t.Context(), 125)
	require.NoError(t, err)
	assert.Equal(t, "Organization", got)
	for _, id := range []int64{126, 127} {
		got, err := f.AccountTypeByID(t.Context(), id)
		require.Error(t, err)
		assert.Empty(t, got)
	}
}

func TestGitHubFetcherCurrentBillingMembershipPagination(t *testing.T) {
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		paths = append(paths, r.URL.Path)
		switch r.URL.Path {
		case "/orgs/fixture-org/teams":
			if r.URL.Query().Get("page") == "2" {
				_, _ = fmt.Fprint(w, `[{"id":92,"slug":"fixture-beta"}]`)
			} else {
				w.Header().Set("Link", `<http://`+r.Host+r.URL.Path+`?page=2>; rel="next"`)
				_, _ = fmt.Fprint(w, `[{"id":91,"slug":"fixture-alpha"}]`)
			}
		case "/orgs/fixture-org/teams/fixture-alpha/members":
			assert.Equal(t, "all", r.URL.Query().Get("role"))
			if r.URL.Query().Get("page") == "2" {
				_, _ = fmt.Fprint(w, `[{"login":"fixture-b"}]`)
			} else {
				w.Header().Set("Link", `<http://`+r.Host+r.URL.Path+`?page=2&role=all>; rel="next"`)
				_, _ = fmt.Fprint(w, `[{"login":"fixture-a"}]`)
			}
		case "/orgs/fixture-org/teams/fixture-beta/members":
			w.WriteHeader(http.StatusForbidden)
			_, _ = fmt.Fprint(w, `{"message":"fixture cannot read members"}`)
		default:
			t.Errorf("unexpected lookup %q; per-member membership checks must be disabled", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	base := server.URL + "/"
	api, err := github.NewClient(github.WithHTTPClient(server.Client()), github.WithURLs(&base, nil))
	require.NoError(t, err)
	shared, err := client.NewClient(api)
	require.NoError(t, err)
	f := NewGitHubFetcher(shared, fixtureBillingMetricsSource())
	teams, err := f.CurrentBillingTeams(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []BillingTeam{{ID: 91, Slug: "fixture-alpha"}, {ID: 92, Slug: "fixture-beta"}}, teams)
	logins, err := f.CurrentBillingTeamMembers(t.Context(), "fixture-alpha")
	require.NoError(t, err)
	assert.Equal(t, []string{"fixture-a", "fixture-b"}, logins)
	_, err = f.CurrentBillingTeamMembers(t.Context(), "fixture-beta")
	require.ErrorContains(t, err, "fixture cannot read members")
	assert.Len(t, paths, 5)
}
