package hmrc

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func Test_Submit_GatewaySuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`<GovTalkMessage><CorrelationID>123</CorrelationID><PollInterval>10</PollInterval></GovTalkMessage>`))
	}))
	defer server.Close()

	client := NewClient(server.URL)
	_, err := client.Submit([]byte("<xml></xml>"))

	assert.NoError(t, err)
}

func Test_Submit_GatewayError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`<GovTalkMessage><GovTalkDetails><GovTalkErrors><Error><Number>1046</Number></Error></GovTalkErrors></GovTalkDetails></GovTalkMessage>`))
	}))
	defer server.Close()

	client := NewClient(server.URL)
	_, err := client.Submit([]byte("<xml></xml>"))

	assert.ErrorContains(t, err, "HMRC Error 1046")
}

func Test_Submit_WithFullResponse(t *testing.T) {
	t.Run("parses correlation ID and poll interval", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "application/xml", r.Header.Get("Content-Type"))
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`<?xml version="1.0"?><GovTalkMessage><Header><MessageDetails><CorrelationID>abc-123</CorrelationID><PollInterval>15</PollInterval></MessageDetails></Header></GovTalkMessage>`))
		}))
		defer server.Close()

		client := NewClient(server.URL)
		resp, err := client.Submit([]byte("<test></test>"))

		assert.NoError(t, err)
		assert.Equal(t, "abc-123", resp.Header.MessageDetails.CorrelationID)
		assert.Equal(t, 15, resp.Header.MessageDetails.PollInterval)
	})

	t.Run("returns error on malformed XML response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`not valid xml`))
		}))
		defer server.Close()

		client := NewClient(server.URL)
		_, err := client.Submit([]byte("<xml></xml>"))

		assert.Error(t, err)
		assert.Contains(t, err.Error(), "failed to parse HMRC response")
	})

	t.Run("returns error with error number and message", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`<GovTalkMessage><GovTalkDetails><GovTalkErrors><Error><Number>3304</Number><Type>fatal</Type><Text>Duplicate submission</Text></Error></GovTalkErrors></GovTalkDetails></GovTalkMessage>`))
		}))
		defer server.Close()

		client := NewClient(server.URL)
		_, err := client.Submit([]byte("<xml></xml>"))

		assert.Error(t, err)
		assert.Contains(t, err.Error(), "HMRC Error 3304")
		assert.Contains(t, err.Error(), "Duplicate submission")
	})

	t.Run("returns error on network failure", func(t *testing.T) {
		client := NewClient("http://localhost:1")
		_, err := client.Submit([]byte("<xml></xml>"))

		assert.Error(t, err)
	})
}

func Test_NewClient(t *testing.T) {
	client := NewClient("https://test.hmrc.gov.uk")

	assert.Equal(t, "https://test.hmrc.gov.uk", client.BaseURL)
	assert.NotNil(t, client.HTTPClient)
}
