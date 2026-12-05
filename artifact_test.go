package gojenkins

import (
	"context"
	"crypto/md5"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func newArtifactServer(t *testing.T, content string) *Artifact {
	t.Helper()
	hash := fmt.Sprintf("%x", md5.Sum([]byte(content)))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/fingerprint/"):
			fmt.Fprintf(w, `{"hash":%q,"fileName":"app.jar"}`, hash)
		case r.URL.Path == "/artifact/app.jar/":
			fmt.Fprint(w, content)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	jenkins := &Jenkins{Server: server.URL, Requester: &Requester{Base: server.URL, Client: server.Client()}}
	return &Artifact{Jenkins: jenkins, FileName: "app.jar", Path: "/artifact/app.jar"}
}

func TestArtifactSaveStreamsToDisk(t *testing.T) {
	artifact := newArtifactServer(t, "artifact-bytes")
	dir := t.TempDir()

	saved, err := artifact.SaveToDir(context.Background(), dir)

	assert.NoError(t, err)
	assert.True(t, saved)
	data, err := os.ReadFile(filepath.Join(dir, "app.jar"))
	assert.NoError(t, err)
	assert.Equal(t, "artifact-bytes", string(data))
	entries, _ := os.ReadDir(dir)
	assert.Len(t, entries, 1, "temporary download file must not be left behind")
}

func TestArtifactSaveNotFoundLeavesNoFile(t *testing.T) {
	artifact := newArtifactServer(t, "artifact-bytes")
	artifact.Path = "/missing/app.jar"
	dir := t.TempDir()

	saved, err := artifact.SaveToDir(context.Background(), dir)

	assert.False(t, saved)
	assert.EqualError(t, err, "no data received, not saving file")
	entries, _ := os.ReadDir(dir)
	assert.Empty(t, entries)
}

// TestArtifactGetDataSuccess tests successful artifact data retrieval
func TestArtifactGetDataSuccess(t *testing.T) {
	expectedData := "binary file content here"

	mock := &MockRequester{
		response: &http.Response{StatusCode: http.StatusOK},
		GetFunc: func(ctx context.Context, endpoint string, response interface{}, query map[string]string) (*http.Response, error) {
			if strPtr, ok := response.(*string); ok {
				*strPtr = expectedData
			}
			return &http.Response{StatusCode: http.StatusOK}, nil
		},
	}

	jenkins := &Jenkins{
		Server:    "http://jenkins.local",
		Requester: mock,
	}

	artifact := Artifact{
		Jenkins:  jenkins,
		FileName: "app.jar",
		Path:     "/job/TestJob/123/artifact/target/app.jar",
	}

	ctx := context.Background()
	data, err := artifact.GetData(ctx)

	assert.NoError(t, err)
	assert.Equal(t, []byte(expectedData), data)
}

// TestArtifactGetDataNotFound tests artifact not found
func TestArtifactGetDataNotFound(t *testing.T) {
	mock := &MockRequester{
		response: &http.Response{StatusCode: http.StatusNotFound},
	}

	jenkins := &Jenkins{
		Server:    "http://jenkins.local",
		Requester: mock,
	}

	artifact := Artifact{
		Jenkins:  jenkins,
		FileName: "app.jar",
		Path:     "/job/TestJob/123/artifact/target/app.jar",
	}

	ctx := context.Background()
	data, err := artifact.GetData(ctx)

	assert.Error(t, err)
	assert.Nil(t, data)
	assert.Contains(t, err.Error(), "could not get File Contents")
}

// TestArtifactGetDataError tests artifact retrieval with network error
func TestArtifactGetDataError(t *testing.T) {
	mock := &MockRequester{
		err: assert.AnError,
	}

	jenkins := &Jenkins{
		Server:    "http://jenkins.local",
		Requester: mock,
	}

	artifact := Artifact{
		Jenkins:  jenkins,
		FileName: "app.jar",
		Path:     "/job/TestJob/123/artifact/target/app.jar",
	}

	ctx := context.Background()
	data, err := artifact.GetData(ctx)

	assert.Error(t, err)
	assert.Nil(t, data)
}

func TestArtifactSaveToDirPropagatesSaveError(t *testing.T) {
	artifact := Artifact{
		Jenkins:  &Jenkins{Requester: &MockRequester{err: assert.AnError}},
		FileName: "app.jar",
		Path:     "/job/TestJob/123/artifact/target/app.jar",
	}

	saved, err := artifact.SaveToDir(context.Background(), t.TempDir())
	assert.False(t, saved)
	assert.EqualError(t, err, "no data received, not saving file")
}

// TestArtifactGetMD5Local tests MD5 calculation for local files
func TestArtifactGetMD5Local(t *testing.T) {
	artifact := Artifact{
		FileName: "test.txt",
	}

	// Test with non-existent file - should return empty string
	hash := artifact.getMD5local("/nonexistent/path/file.txt")
	assert.Empty(t, hash)
}

// TestArtifactPathConstruction verifies artifact path is correctly used
func TestArtifactPathConstruction(t *testing.T) {
	var capturedEndpoint string

	mock := &MockRequester{
		response: &http.Response{StatusCode: http.StatusOK},
		GetFunc: func(ctx context.Context, endpoint string, response interface{}, query map[string]string) (*http.Response, error) {
			capturedEndpoint = endpoint
			if strPtr, ok := response.(*string); ok {
				*strPtr = "data"
			}
			return &http.Response{StatusCode: http.StatusOK}, nil
		},
	}

	jenkins := &Jenkins{
		Server:    "http://jenkins.local",
		Requester: mock,
	}

	artifact := Artifact{
		Jenkins:  jenkins,
		FileName: "output.zip",
		Path:     "/job/MyJob/42/artifact/dist/output.zip",
	}

	ctx := context.Background()
	_, _ = artifact.GetData(ctx)

	assert.Equal(t, "/job/MyJob/42/artifact/dist/output.zip", capturedEndpoint)
}
