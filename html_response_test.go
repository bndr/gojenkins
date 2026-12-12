package gojenkins

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Jenkins answers many mutating requests with a redirect to an HTML page. Such calls must not
// try to decode the page as JSON (regression: "invalid character '<' looking for beginning of value").
func newHTMLResponseJenkins(t *testing.T, postStatus int) *Jenkins {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(postStatus)
			if postStatus != http.StatusNoContent {
				_, _ = w.Write([]byte("<html><body>Jenkins page</body></html>"))
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(server.Close)
	return CreateJenkins(server.Client(), server.URL)
}

func TestMutatingRequestsIgnoreHTMLResponse(t *testing.T) {
	ctx := context.Background()
	cred := UsernameCredentials{ID: "id", Scope: "GLOBAL", Username: "u", Password: "p"}

	tests := map[string]func(j *Jenkins) error{
		"Folder.Create": func(j *Jenkins) error {
			_, err := (&Folder{Jenkins: j, Raw: new(FolderResponse)}).Create(ctx, "folder")
			return err
		},
		"CreateView": func(j *Jenkins) error {
			_, err := j.CreateView(ctx, "view", LIST_VIEW)
			return err
		},
		"SafeRestart":     func(j *Jenkins) error { return j.SafeRestart(ctx) },
		"InstallPlugin":   func(j *Jenkins) error { return j.InstallPlugin(ctx, "git", "1.0") },
		"UninstallPlugin": func(j *Jenkins) error { return j.UninstallPlugin(ctx, "git") },
		"Credentials.Add": func(j *Jenkins) error {
			return CredentialsManager{J: j}.Add(ctx, "_", cred)
		},
		"Credentials.Update": func(j *Jenkins) error {
			return CredentialsManager{J: j}.Update(ctx, "_", "id", cred)
		},
		"Credentials.Delete": func(j *Jenkins) error {
			return CredentialsManager{J: j}.Delete(ctx, "_", "id")
		},
		"Credentials.CreateDomain": func(j *Jenkins) error {
			return CredentialsManager{J: j}.CreateDomain(ctx, CredentialsDomain{Name: "d"})
		},
	}

	for name, call := range tests {
		t.Run(name, func(t *testing.T) {
			assert.NoError(t, call(newHTMLResponseJenkins(t, http.StatusOK)))
		})
	}
}

func TestTaskCancelAcceptsNoContent(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusNoContent} {
		jenkins := newHTMLResponseJenkins(t, status)
		task := &Task{Jenkins: jenkins, Raw: &taskResponse{ID: 7}}

		cancelled, err := task.Cancel(context.Background())

		require.NoError(t, err)
		assert.True(t, cancelled, "status %d", status)
	}

	jenkins := newHTMLResponseJenkins(t, http.StatusNotFound)
	cancelled, err := (&Task{Jenkins: jenkins, Raw: &taskResponse{ID: 7}}).Cancel(context.Background())
	require.NoError(t, err)
	assert.False(t, cancelled)
}
