package gojenkins

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCredentialsDomains(t *testing.T) {
	tests := []struct {
		name   string
		folder string
		prefix string
	}{
		{name: "system", prefix: "/credentials/store/system"},
		{name: "folder", folder: "folder", prefix: "/job/folder/credentials/store/folder"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				path := strings.TrimSuffix(r.URL.Path, "/")
				switch path {
				case "/crumbIssuer/api/json":
					_, _ = io.WriteString(w, `{}`)
				case tt.prefix + "/api/json":
					if r.Method != http.MethodGet {
						t.Errorf("list domains used %s, want GET", r.Method)
					}
					w.Header().Set("Content-Type", "application/json")
					_, _ = io.WriteString(w, `{"domains":{"_":{},"example":{}}}`)
				case tt.prefix + "/createDomain":
					if r.Method != http.MethodPost {
						t.Errorf("create domain used %s, want POST", r.Method)
					}
					body, err := io.ReadAll(r.Body)
					if err != nil {
						t.Errorf("read create domain request: %v", err)
					}
					xmlBody := string(body)
					for _, want := range []string{
						`<com.cloudbees.plugins.credentials.domains.Domain>`,
						`<name>example</name>`,
						`<description>Example domain</description>`,
					} {
						if !strings.Contains(xmlBody, want) {
							t.Errorf("create domain XML %q does not contain %q", xmlBody, want)
						}
					}
					w.WriteHeader(http.StatusOK)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()

			jenkins := CreateJenkins(server.Client(), server.URL)
			manager := CredentialsManager{J: jenkins, Folder: tt.folder}
			ctx := context.Background()

			domains, err := manager.ListDomains(ctx)
			if err != nil {
				t.Fatalf("ListDomains: %v", err)
			}
			if got, want := strings.Join(domains, ","), "_,example"; got != want {
				t.Fatalf("ListDomains = %q, want %q", got, want)
			}

			err = manager.CreateDomain(ctx, CredentialsDomain{
				Name:        "example",
				Description: "Example domain",
			})
			if err != nil {
				t.Fatalf("CreateDomain: %v", err)
			}
		})
	}
}
