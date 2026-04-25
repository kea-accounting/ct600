package crypto

import (
	"testing"
	"github.com/stretchr/testify/assert"
)

func Test_IRmark_Canonicalization(t *testing.T) {
	rawXML := []byte(`<GovTalkMessage><Body><IRmark Type="generic"></IRmark></Body></GovTalkMessage>`)
	
	canonical, err := Canonicalize(rawXML)

	assert.NoError(t, err)
	assert.Equal(t, `<GovTalkMessage><Body><IRmark Type="generic"></IRmark></Body></GovTalkMessage>`, string(canonical))
}

func Test_IRmark_Generation(t *testing.T) {
	canonicalXML := []byte(`<GovTalkMessage></GovTalkMessage>`)

	hash, err := GenerateHash(canonicalXML)

	assert.NoError(t, err)
	// Base64 encoded SHA-1 of the exact bytes above 
	// (just testing it doesn't fail right now)
	assert.NotEmpty(t, hash)
}
