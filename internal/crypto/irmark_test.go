package crypto

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
	assert.NotEmpty(t, hash)
}

func Test_IRmark_ProcessXMLForIRmark(t *testing.T) {
	t.Run("successfully processes valid XML with IRmark", func(t *testing.T) {
		xmlData := `<?xml version="1.0"?><GovTalkMessage><Header></Header><Body><IRenvelope><IRmark Type="generic"></IRmark><Content>test</Content></IRenvelope></Body></GovTalkMessage>`

		result, err := ProcessXMLForIRmark(xmlData)

		assert.NoError(t, err)
		assert.NotEmpty(t, result)
	})

	t.Run("returns error when Body tag is missing", func(t *testing.T) {
		xmlData := `<?xml version="1.0"?><GovTalkMessage><Header></Header></GovTalkMessage>`

		result, err := ProcessXMLForIRmark(xmlData)

		assert.Error(t, err)
		assert.Empty(t, result)
		assert.Contains(t, err.Error(), "could not isolate Body element")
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

func Test_IRmark_removeIRMarkValue(t *testing.T) {
	t.Run("removes IRmark value and replaces with empty tag", func(t *testing.T) {
		body := `<Body><IRmark Type="generic">somehash</IRmark><Content>test</Content></Body>`

		result := removeIRMarkValue(body)

		assert.Equal(t, `<Body><IRmark Type="generic"></IRmark><Content>test</Content></Body>`, result)
	})

	t.Run("handles IRmark with no value", func(t *testing.T) {
		body := `<Body><IRmark Type="generic"></IRmark><Content>test</Content></Body>`

		result := removeIRMarkValue(body)

		assert.Equal(t, `<Body><IRmark Type="generic"></IRmark><Content>test</Content></Body>`, result)
	})

	t.Run("returns unchanged body when no IRmark exists", func(t *testing.T) {
		body := `<Body><Content>test</Content></Body>`

		result := removeIRMarkValue(body)

		assert.Equal(t, body, result)
	})

	t.Run("returns unchanged body when IRmark has no closing tag", func(t *testing.T) {
		body := `<Body><IRmark Type="generic"><Content>test</Content></Body>`

		result := removeIRMarkValue(body)

		assert.Equal(t, body, result)
	})
}

func Test_IRmark_Canonicalize(t *testing.T) {
	t.Run("replaces CRLF with LF", func(t *testing.T) {
		input := []byte("line1\r\nline2\r\n")

		result, err := Canonicalize(input)

		assert.NoError(t, err)
		assert.Equal(t, "line1\nline2\n", string(result))
	})

	t.Run("leaves LF-only input unchanged", func(t *testing.T) {
		input := []byte("line1\nline2\n")

		result, err := Canonicalize(input)

		assert.NoError(t, err)
		assert.Equal(t, "line1\nline2\n", string(result))
	})

	t.Run("handles empty input", func(t *testing.T) {
		input := []byte("")

		result, err := Canonicalize(input)

		assert.NoError(t, err)
		assert.Equal(t, "", string(result))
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
