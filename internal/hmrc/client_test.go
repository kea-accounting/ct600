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

func Test_Submit_BusinessErrorIncludesLocation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`<GovTalkMessage><GovTalkDetails><GovTalkErrors><Error><RaisedBy>Department</RaisedBy><Number>3001</Number><Type>business</Type><Text>The submission of this document has failed due to departmental specific business logic in the Body tag.</Text></Error><Error><Number>9999</Number><Type>business</Type><Text>Box 145 is invalid</Text><Location>/GovTalkMessage/Body/IRenvelope/IRheader</Location></Error></GovTalkErrors></GovTalkDetails></GovTalkMessage>`))
	}))
	defer server.Close()

	client := NewClient(server.URL)
	_, err := client.Submit([]byte("<xml></xml>"))

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "HMRC Error 3001 (business)")
	assert.Contains(t, err.Error(), "HMRC Error 9999 (business): Box 145 is invalid [Location: /GovTalkMessage/Body/IRenvelope/IRheader]")
}

func Test_GovTalkResponse_ResponseEndPoint(t *testing.T) {
	t.Run("prefers ResponseEndPoint's PollInterval attribute over a bare PollInterval element", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`<GovTalkMessage><Header><MessageDetails><CorrelationID>abc-123</CorrelationID><ResponseEndPoint PollInterval="5">https://test-transaction-engine.tax.service.gov.uk/poll</ResponseEndPoint></MessageDetails></Header></GovTalkMessage>`))
		}))
		defer server.Close()

		client := NewClient(server.URL)
		resp, err := client.Submit([]byte("<test></test>"))

		assert.NoError(t, err)
		assert.Equal(t, 5, resp.EffectivePollInterval())
		assert.Equal(t, "https://test-transaction-engine.tax.service.gov.uk/poll", resp.PollURL())
	})

	t.Run("falls back to the bare PollInterval element when ResponseEndPoint is absent", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`<GovTalkMessage><Header><MessageDetails><CorrelationID>abc-123</CorrelationID><PollInterval>15</PollInterval></MessageDetails></Header></GovTalkMessage>`))
		}))
		defer server.Close()

		client := NewClient(server.URL)
		resp, err := client.Submit([]byte("<test></test>"))

		assert.NoError(t, err)
		assert.Equal(t, 15, resp.EffectivePollInterval())
		assert.Equal(t, "", resp.PollURL())
	})
}

func Test_SubmitTo_PostsToExplicitURL(t *testing.T) {
	var hitPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hitPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`<GovTalkMessage><Header><MessageDetails><CorrelationID>abc-123</CorrelationID></MessageDetails></Header></GovTalkMessage>`))
	}))
	defer server.Close()

	client := NewClient(server.URL + "/submission")
	_, err := client.SubmitTo(server.URL+"/poll", []byte("<poll></poll>"))

	assert.NoError(t, err)
	assert.Equal(t, "/poll", hitPath)
}

func Test_NewClient(t *testing.T) {
	client := NewClient("https://test.hmrc.gov.uk")

	assert.Equal(t, "https://test.hmrc.gov.uk", client.BaseURL)
	assert.NotNil(t, client.HTTPClient)
}
