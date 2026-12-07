package readiness

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/0cv/herdr-mobile-relay/internal/protocol"
)

type Expected struct{ Instance, Version, Revision, WebHash string }

func Verify(reader io.Reader, expected Expected) error {
	response, err := decodeResponse(reader, expected)
	if err != nil {
		return err
	}
	inventory, _ := response["inventory"].(map[string]any)
	if response["status"] != "ready" || inventory["state"] != "ready" || response["protocol"] != float64(protocol.Version) {
		return errors.New("relay inventory is not ready")
	}
	return matchIdentity(response, expected)
}

// VerifyIdentity checks a /healthz response, which answers while Herdr, herdr-core
// or Rex is stopped. It skips the protocol because a rollback checks an older relay.
func VerifyIdentity(reader io.Reader, expected Expected) error {
	response, err := decodeResponse(reader, expected)
	if err != nil {
		return err
	}
	if response["status"] != "ok" {
		return errors.New("relay is not healthy")
	}
	return matchIdentity(response, expected)
}

func decodeResponse(reader io.Reader, expected Expected) (map[string]any, error) {
	if expected.Instance == "" {
		return nil, errors.New("expected relay instance is required")
	}
	decoder := json.NewDecoder(io.LimitReader(reader, 64*1024+1))
	value, err := uniqueValue(decoder, 0)
	if err != nil {
		return nil, errors.New("invalid readiness response")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, errors.New("invalid readiness response suffix")
	}
	response, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("readiness response is not an object")
	}
	return response, nil
}

func matchIdentity(response map[string]any, expected Expected) error {
	for key, want := range map[string]string{"instance": expected.Instance, "release_version": expected.Version, "revision": expected.Revision, "bundle_hash": expected.WebHash} {
		actual, ok := response[key].(string)
		if !ok || actual == "" || (want != "" && actual != want) {
			return fmt.Errorf("readiness %s does not match", key)
		}
	}
	return nil
}

func uniqueValue(decoder *json.Decoder, depth int) (any, error) {
	if depth > 16 {
		return nil, errors.New("excessive nesting")
	}
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	delim, compound := token.(json.Delim)
	if !compound {
		return token, nil
	}
	switch delim {
	case '{':
		object := make(map[string]any)
		for decoder.More() {
			key, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			name, ok := key.(string)
			if !ok {
				return nil, errors.New("invalid object key")
			}
			if _, exists := object[name]; exists {
				return nil, errors.New("duplicate object key")
			}
			value, err := uniqueValue(decoder, depth+1)
			if err != nil {
				return nil, err
			}
			object[name] = value
		}
		end, err := decoder.Token()
		if err != nil || end != json.Delim('}') {
			return nil, errors.New("invalid object ending")
		}
		return object, nil
	case '[':
		for decoder.More() {
			if _, err := uniqueValue(decoder, depth+1); err != nil {
				return nil, err
			}
		}
		end, err := decoder.Token()
		if err != nil || end != json.Delim(']') {
			return nil, errors.New("invalid array ending")
		}
		return []any{}, nil
	default:
		return nil, errors.New("unexpected delimiter")
	}
}
