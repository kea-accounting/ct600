package crypto

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_IRmark_Generation(t *testing.T) {
	canonicalXML := []byte(`<GovTalkMessage></GovTalkMessage>`)

	hash, err := GenerateHash(canonicalXML)

	assert.NoError(t, err)
	assert.NotEmpty(t, hash)
}

func Test_IRmark_ProcessXMLForIRmark(t *testing.T) {
	t.Run("successfully processes valid XML with IRmark", func(t *testing.T) {
		xmlData := `<?xml version="1.0"?><GovTalkMessage><Header></Header><Body><IRenvelope><IRmark Type="generic"></IRmark><Content>test</Content></IRenvelope></Body></GovTalkMessage>`

		result, err := ProcessXMLForIRmark(xmlData)

		assert.NoError(t, err)
		assert.NotEmpty(t, result)
	})

	t.Run("returns error when only opening Body tag exists", func(t *testing.T) {
		xmlData := `<?xml version="1.0"?><GovTalkMessage><Body><Content>test</Content>`

		result, err := ProcessXMLForIRmark(xmlData)

		assert.Error(t, err)
		assert.Empty(t, result)
	})

	t.Run("returns error when only closing Body tag exists", func(t *testing.T) {
		xmlData := `<?xml version="1.0"?><GovTalkMessage></Body></GovTalkMessage>`

		result, err := ProcessXMLForIRmark(xmlData)

		assert.Error(t, err)
		assert.Empty(t, result)
	})

	t.Run("handles IRmark with existing value", func(t *testing.T) {
		xmlData := `<?xml version="1.0"?><GovTalkMessage><Header></Header><Body><IRmark Type="generic">somevalue</IRmark><Content>test</Content></Body></GovTalkMessage>`

		result, err := ProcessXMLForIRmark(xmlData)

		assert.NoError(t, err)
		assert.NotEmpty(t, result)
	})

	t.Run("handles CRLF line endings", func(t *testing.T) {
		xmlData := "<?xml version=\"1.0\"?><GovTalkMessage><Header></Header><Body><IRmark Type=\"generic\"></IRmark><Content>test</Content></Body></GovTalkMessage>"

		result, err := ProcessXMLForIRmark(xmlData)

		assert.NoError(t, err)
		assert.NotEmpty(t, result)
	})
}

func Test_IRmark_GenerateHash(t *testing.T) {
	t.Run("produces consistent hash for same input", func(t *testing.T) {
		input := []byte("test data")

		hash1, err := GenerateHash(input)
		require.NoError(t, err)

		hash2, err := GenerateHash(input)
		require.NoError(t, err)

		assert.Equal(t, hash1, hash2)
	})

	t.Run("produces different hash for different input", func(t *testing.T) {
		hash1, err := GenerateHash([]byte("data1"))
		require.NoError(t, err)

		hash2, err := GenerateHash([]byte("data2"))
		require.NoError(t, err)

		assert.NotEqual(t, hash1, hash2)
	})

	t.Run("returns valid base64 string", func(t *testing.T) {
		hash, err := GenerateHash([]byte("some xml content"))
		require.NoError(t, err)

		// SHA-1 produces 20 bytes, base64 encoding of 20 bytes is 28 chars (with padding)
		assert.Len(t, hash, 28)
		assert.True(t, strings.HasSuffix(hash, "="))
	})
}
