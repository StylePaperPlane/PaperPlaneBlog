package filestore

import (
	"bytes"
	"encoding/xml"
	"net/http"
)

// The standard HTTP sniffer treats SVG as text. Recognize its XML root from a
// bounded prefix instead of trusting the file extension or host MIME database.
func contentType(prefix []byte) string {
	fallback := http.DetectContentType(prefix)
	if fallback != "text/plain; charset=utf-8" && fallback != "text/xml; charset=utf-8" {
		return fallback
	}
	decoder := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(prefix, []byte{0xef, 0xbb, 0xbf})))
	for {
		token, err := decoder.Token()
		if err != nil {
			return fallback
		}
		switch token := token.(type) {
		case xml.CharData:
			if len(bytes.TrimSpace(token)) != 0 {
				return fallback
			}
		case xml.StartElement:
			if token.Name.Local == "svg" && token.Name.Space == "http://www.w3.org/2000/svg" {
				return "image/svg+xml"
			}
			return fallback
		}
	}
}
