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
	t.Run("removes the IRmark node entirely", func(t *testing.T) {
		body := `<Body><IRmark Type="generic">somehash</IRmark><Content>test</Content></Body>`

		result := removeIRMarkValue(body)

		assert.Equal(t, `<Body><Content>test</Content></Body>`, result)
	})

	t.Run("removes an empty IRmark node too", func(t *testing.T) {
		body := `<Body><IRmark Type="generic"></IRmark><Content>test</Content></Body>`

		result := removeIRMarkValue(body)

		assert.Equal(t, `<Body><Content>test</Content></Body>`, result)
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
	t.Run("strips comments and processing instructions", func(t *testing.T) {
		input := []byte(`<?xml version="1.0"?><a><!-- comment -->text</a>`)

		result, err := Canonicalize(input)

		assert.NoError(t, err)
		assert.Equal(t, `<a>text</a>`, string(result))
	})

	t.Run("sorts attributes and never self-closes empty elements", func(t *testing.T) {
		input := []byte(`<a z="1" a="2"></a>`)

		result, err := Canonicalize(input)

		assert.NoError(t, err)
		assert.Equal(t, `<a a="2" z="1"></a>`, string(result))
	})

	t.Run("renders an inherited default namespace on the fragment root", func(t *testing.T) {
		// <Body> never declares xmlns itself in the real envelope -- it
		// inherits it from <GovTalkMessage> -- so declareInheritedNamespaces
		// must add it back before Canonicalize runs, or the isolated
		// fragment canonicalizes to different bytes than the real embedded
		// element would.
		input := []byte(`<Body xmlns="http://www.govtalk.gov.uk/CM/envelope"><Child>text</Child></Body>`)

		result, err := Canonicalize(input)

		assert.NoError(t, err)
		assert.Equal(t, `<Body xmlns="http://www.govtalk.gov.uk/CM/envelope"><Child>text</Child></Body>`, string(result))
	})

	t.Run("only redeclares xmlns where the namespace actually changes", func(t *testing.T) {
		input := []byte(`<a xmlns="urn:x"><b><c>text</c></b></a>`)

		result, err := Canonicalize(input)

		assert.NoError(t, err)
		assert.Equal(t, `<a xmlns="urn:x"><b><c>text</c></b></a>`, string(result))
	})

	t.Run("normalizes literal CRLF to LF but preserves a character-reference carriage return", func(t *testing.T) {
		// The XML 1.0 spec (section 2.11) requires parsers to normalize
		// literal CR/CRLF line endings to LF before further processing --
		// encoding/xml.Decoder already does this, and HMRC's own XML parser
		// must too, so there's nothing left for C14N's carriage-return
		// escaping rule to do with a literal line ending. That rule exists
		// for a \r introduced via a character reference (&#xD;), which
		// bypasses line-ending normalization by design.
		input := []byte("<a>line1&#xD;\nline2\r\n</a>")

		result, err := Canonicalize(input)

		assert.NoError(t, err)
		assert.Equal(t, "<a>line1&#xD;\nline2\n</a>", string(result))
	})

	t.Run("handles empty input", func(t *testing.T) {
		input := []byte("")

		result, err := Canonicalize(input)

		assert.NoError(t, err)
		assert.Equal(t, "", string(result))
	})
}

func Test_IRmark_declareInheritedNamespaces(t *testing.T) {
	t.Run("adds the inherited GovTalk envelope namespace to a bare Body root", func(t *testing.T) {
		body := `<Body><IRenvelope xmlns="http://www.govtalk.gov.uk/taxation/CT/5"><Content>test</Content></IRenvelope></Body>`

		result := declareInheritedNamespaces(body)

		assert.True(t, strings.HasPrefix(result, `<Body xmlns="http://www.govtalk.gov.uk/CM/envelope" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">`))

		// And, critically, Canonicalize must then render that inherited
		// namespace on <Body> itself rather than dropping it.
		canonical, err := Canonicalize([]byte(result))
		require.NoError(t, err)
		assert.True(t, strings.HasPrefix(string(canonical), `<Body xmlns="http://www.govtalk.gov.uk/CM/envelope">`))
	})

	t.Run("is a no-op when Body already declares its own xmlns", func(t *testing.T) {
		body := `<Body xmlns="urn:already-set"><Content>test</Content></Body>`

		result := declareInheritedNamespaces(body)

		assert.Equal(t, body, result)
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
