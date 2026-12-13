// Copyright 2015 Vadim Kravcenko
//
// Licensed under the Apache License, Version 2.0 (the "License"): you may
// not use this file except in compliance with the License. You may obtain
// a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS, WITHOUT
// WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the
// License for the specific language governing permissions and limitations
// under the License.

package gojenkins

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

type trackedResponseBody struct {
	io.Reader
	closed bool
}

func (body *trackedResponseBody) Close() error {
	body.closed = true
	return nil
}

func TestRequester_GetClosesXErrorResponseBody(t *testing.T) {
	body := &trackedResponseBody{Reader: strings.NewReader(`{"message":"unavailable"}`)}
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusServiceUnavailable,
			Header:     http.Header{"X-Error": []string{"Jenkins is restarting"}},
			Body:       body,
		}, nil
	})}
	requester := &Requester{Base: "http://jenkins.test", Client: client}

	_, err := requester.Get(context.Background(), "/status", nil, nil)

	assert.EqualError(t, err, "Jenkins is restarting")
	assert.True(t, body.closed)
}

func TestRequester_PostJSONUsesJSONContentType(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/crumbIssuer/api/json":
			_, _ = w.Write([]byte(`{}`))
		case "/endpoint/api/json":
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
			body, err := io.ReadAll(r.Body)
			assert.NoError(t, err)
			assert.JSONEq(t, `{"enabled":true}`, string(body))
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	requester := &Requester{Base: server.URL, Client: server.Client()}
	_, err := requester.PostJSON(context.Background(), "/endpoint/", bytes.NewBufferString(`{"enabled":true}`), nil, nil)
	assert.NoError(t, err)
}

func TestNewAPIRequest_Basic(t *testing.T) {
	ar := NewAPIRequest("GET", "/api/json", nil)

	assert.Equal(t, "GET", ar.Method)
	assert.Equal(t, "/api/json", ar.Endpoint)
	assert.Nil(t, ar.Payload)
	assert.NotNil(t, ar.Headers)
	assert.Equal(t, "", ar.Suffix)
}

func TestNewAPIRequest_WithPayload(t *testing.T) {
	payload := strings.NewReader("test payload")
	ar := NewAPIRequest("POST", "/job/test/build", payload)

	assert.Equal(t, "POST", ar.Method)
	assert.Equal(t, "/job/test/build", ar.Endpoint)
	assert.NotNil(t, ar.Payload)

	// Verify payload content
	content, err := io.ReadAll(ar.Payload)
	assert.NoError(t, err)
	assert.Equal(t, "test payload", string(content))
}

func TestNewAPIRequest_DifferentMethods(t *testing.T) {
	methods := []string{"GET", "POST", "PUT", "DELETE", "PATCH"}

	for _, method := range methods {
		t.Run(method, func(t *testing.T) {
			ar := NewAPIRequest(method, "/test", nil)
			assert.Equal(t, method, ar.Method)
		})
	}
}

func TestAPIRequest_SetHeader(t *testing.T) {
	ar := NewAPIRequest("GET", "/test", nil)

	// SetHeader should return the APIRequest for chaining
	result := ar.SetHeader("Content-Type", "application/json")
	assert.Same(t, ar, result)
	assert.Equal(t, "application/json", ar.Headers.Get("Content-Type"))
}

func TestAPIRequest_SetHeader_Multiple(t *testing.T) {
	ar := NewAPIRequest("GET", "/test", nil)

	ar.SetHeader("Content-Type", "application/json").
		SetHeader("Authorization", "Bearer token").
		SetHeader("X-Custom-Header", "custom-value")

	assert.Equal(t, "application/json", ar.Headers.Get("Content-Type"))
	assert.Equal(t, "Bearer token", ar.Headers.Get("Authorization"))
	assert.Equal(t, "custom-value", ar.Headers.Get("X-Custom-Header"))
}

func TestAPIRequest_SetHeader_Overwrite(t *testing.T) {
	ar := NewAPIRequest("GET", "/test", nil)

	ar.SetHeader("Content-Type", "application/xml")
	ar.SetHeader("Content-Type", "application/json")

	assert.Equal(t, "application/json", ar.Headers.Get("Content-Type"))
}

func TestReadRawResponse_Success(t *testing.T) {
	requester := &Requester{}

	response := &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(bytes.NewBufferString("raw response content")),
	}

	var result string
	resp, err := requester.ReadRawResponse(response, &result)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "raw response content", result)
}

func TestReadRawResponse_EmptyBody(t *testing.T) {
	requester := &Requester{}

	response := &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(bytes.NewBufferString("")),
	}

	var result string
	resp, err := requester.ReadRawResponse(response, &result)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "", result)
}

func TestReadRawResponse_InvalidType(t *testing.T) {
	requester := &Requester{}

	response := &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(bytes.NewBufferString("content")),
	}

	var result int // Wrong type
	_, err := requester.ReadRawResponse(response, &result)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "could not cast responseStruct to *string")
}

func TestReadJSONResponse_Success(t *testing.T) {
	requester := &Requester{}

	jsonBody := `{"name": "test-job", "color": "blue"}`
	response := &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(bytes.NewBufferString(jsonBody)),
	}

	var result struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	}
	resp, err := requester.ReadJSONResponse(response, &result)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "test-job", result.Name)
	assert.Equal(t, "blue", result.Color)
}

func TestReadJSONResponse_EmptyBody(t *testing.T) {
	requester := &Requester{}

	response := &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(bytes.NewBufferString("")),
	}

	var result struct {
		Name string `json:"name"`
	}
	resp, err := requester.ReadJSONResponse(response, &result)

	// Empty body doesn't cause an error, just doesn't populate the struct
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "", result.Name)
}

func TestPost_NilResponseSkipsJSONDecode(t *testing.T) {
	var sawStop bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/job/test-job/1/stop":
			sawStop = true
			http.Redirect(w, r, "/job/test-job/1/", http.StatusFound)
		case "/job/test-job/1/":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html><body>stopping</body></html>"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	requester := &Requester{
		Base:   server.URL,
		Client: server.Client(),
	}

	resp, err := requester.Post(context.Background(), "/job/test-job/1/stop", nil, nil, nil)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.True(t, sawStop)
}

func TestReadJSONResponse_ComplexStructure(t *testing.T) {
	requester := &Requester{}

	jsonBody := `{
		"name": "test-job",
		"builds": [
			{"number": 1, "url": "http://jenkins/job/test/1/"},
			{"number": 2, "url": "http://jenkins/job/test/2/"}
		],
		"lastBuild": {"number": 2, "url": "http://jenkins/job/test/2/"}
	}`
	response := &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(bytes.NewBufferString(jsonBody)),
	}

	var result struct {
		Name   string `json:"name"`
		Builds []struct {
			Number int64  `json:"number"`
			URL    string `json:"url"`
		} `json:"builds"`
		LastBuild struct {
			Number int64  `json:"number"`
			URL    string `json:"url"`
		} `json:"lastBuild"`
	}
	resp, err := requester.ReadJSONResponse(response, &result)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "test-job", result.Name)
	assert.Len(t, result.Builds, 2)
	assert.Equal(t, int64(1), result.Builds[0].Number)
	assert.Equal(t, int64(2), result.LastBuild.Number)
}

func TestRequester_GetXMLUsesUTF8ContentType(t *testing.T) {
	var contentType string
	requester := &Requester{
		Base: "http://jenkins.example",
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				contentType = req.Header.Get("Content-Type")
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader("<project/>")),
				}, nil
			}),
		},
	}
	var result string

	response, err := requester.GetXML(context.Background(), "/job/test/config.xml", &result, nil)

	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, response.StatusCode)
	assert.Equal(t, "application/xml;charset=utf-8", contentType)
	assert.Equal(t, "<project/>", result)
}

func TestRequester_PostXMLUsesUTF8ContentType(t *testing.T) {
	var contentType string
	var body string
	requester := &Requester{
		Base: "http://jenkins.example",
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if strings.Contains(req.URL.Path, "/crumbIssuer/") {
					return &http.Response{
						StatusCode: http.StatusNotFound,
						Body:       io.NopCloser(strings.NewReader("")),
					}, nil
				}
				contentType = req.Header.Get("Content-Type")
				requestBody, err := io.ReadAll(req.Body)
				assert.NoError(t, err)
				body = string(requestBody)
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader("")),
				}, nil
			}),
		},
	}
	xml := "<project><description>Olá</description></project>"

	response, err := requester.PostXML(context.Background(), "/job/test/config.xml", xml, nil, nil)

	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, response.StatusCode)
	assert.Equal(t, "application/xml;charset=utf-8", contentType)
	assert.Equal(t, xml, body)
}

func TestRequesterPostReadsRawStringResponse(t *testing.T) {
	var form url.Values

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/crumbIssuer") {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("{}"))
			return
		}

		assert.Equal(t, "/scriptText", r.URL.Path)
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "application/x-www-form-urlencoded", r.Header.Get("Content-Type"))

		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)

		form, err = url.ParseQuery(string(body))
		assert.NoError(t, err)

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("plain output\n"))
	}))
	defer server.Close()

	requester := &Requester{
		Base:   server.URL,
		Client: server.Client(),
	}

	values := url.Values{}
	values.Set("script", `println("Hello World!")`)

	var output string
	_, err := requester.Post(context.Background(), "/scriptText", strings.NewReader(values.Encode()), &output, nil)

	assert.NoError(t, err)
	assert.Equal(t, "plain output\n", output)
	assert.Equal(t, `println("Hello World!")`, form.Get("script"))
}

func TestRequester_SetClient(t *testing.T) {
	requester := &Requester{}
	customClient := &http.Client{}

	result := requester.SetClient(customClient)

	assert.Same(t, requester, result)
	assert.Same(t, customClient, requester.Client)
}

func TestRequester_Fields(t *testing.T) {
	requester := &Requester{
		Base: "http://localhost:8080",
		BasicAuth: &BasicAuth{
			Username: "admin",
			Password: "password",
		},
		SslVerify: true,
	}

	assert.Equal(t, "http://localhost:8080", requester.Base)
	assert.Equal(t, "admin", requester.BasicAuth.Username)
	assert.Equal(t, "password", requester.BasicAuth.Password)
	assert.True(t, requester.SslVerify)
}

func TestRequester_SetCrumbReturnsGetJSONError(t *testing.T) {
	expected := errors.New("crumb request failed")
	requester := &Requester{
		Base: "http://jenkins.example",
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return nil, expected
			}),
		},
	}
	request := NewAPIRequest("POST", "/job/test/build", nil)

	err := requester.SetCrumb(context.Background(), request)

	assert.ErrorIs(t, err, expected)
}

func TestRequester_SetCrumbIgnoresNonOKResponse(t *testing.T) {
	requester := &Requester{
		Base: "http://jenkins.example",
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Header:     http.Header{"Set-Cookie": []string{"crumb-cookie"}},
					Body:       io.NopCloser(strings.NewReader("<html>not found</html>")),
				}, nil
			}),
		},
	}
	request := NewAPIRequest("POST", "/job/test/build", nil)

	err := requester.SetCrumb(context.Background(), request)

	assert.NoError(t, err)
	assert.Empty(t, request.Headers.Get("Jenkins-Crumb"))
	assert.Empty(t, request.Headers.Get("Cookie"))
}

func TestRequester_SetCrumbReturnsOKDecodeError(t *testing.T) {
	requester := &Requester{
		Base: "http://jenkins.example",
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader("<html>invalid crumb</html>")),
				}, nil
			}),
		},
	}
	request := NewAPIRequest("POST", "/job/test/build", nil)

	err := requester.SetCrumb(context.Background(), request)

	assert.Error(t, err)
	assert.Empty(t, request.Headers.Get("Jenkins-Crumb"))
}

func TestRequester_SetCrumbSetsHeadersOnOKResponse(t *testing.T) {
	requester := &Requester{
		Base: "http://jenkins.example",
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				assert.Equal(t, "/crumbIssuer/api/json", req.URL.Path)
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Set-Cookie": []string{"crumb-cookie"}},
					Body: io.NopCloser(strings.NewReader(
						`{"crumbRequestField":"Jenkins-Crumb","crumb":"abc123"}`,
					)),
				}, nil
			}),
		},
	}
	request := NewAPIRequest("POST", "/job/test/build", nil)

	err := requester.SetCrumb(context.Background(), request)

	assert.NoError(t, err)
	assert.Equal(t, "abc123", request.Headers.Get("Jenkins-Crumb"))
	assert.Equal(t, "crumb-cookie", request.Headers.Get("Cookie"))
}
