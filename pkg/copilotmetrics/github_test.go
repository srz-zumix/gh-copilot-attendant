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
