package hmrc

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func Test_Submit_GatewaySuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Mock SUBMISSION_ACKNOWLEDGEMENT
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
		// Mock HMRC Error 1046
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`<GovTalkMessage><GovTalkDetails><GovTalkErrors><Error><Number>1046</Number></Error></GovTalkErrors></GovTalkDetails></GovTalkMessage>`))
	}))
	defer server.Close()

	client := NewClient(server.URL)
	_, err := client.Submit([]byte("<xml></xml>"))

	assert.ErrorContains(t, err, "HMRC Error 1046")
}
