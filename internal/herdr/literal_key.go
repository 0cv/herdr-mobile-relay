package herdr

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

var ErrUnsupportedLiteralKey = errors.New("unsupported_literal_key")

const FilterTextMaxLength = 32

func ValidateFilterText(text string) error {
	if len(text) == 0 || len(text) > FilterTextMaxLength || strings.HasSuffix(text, " ") {
		return fmt.Errorf("filter text must contain 1–32 supported characters and must not end with a space")
	}
	for _, character := range text {
		if err := ValidateLiteralKey(string(character)); err != nil {
			return err
		}
	}
	return nil
}

func ValidateLiteralKey(character string) error {
	if len(character) != 1 || !strings.Contains("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789.-_/+:()[] ", character) {
		return ErrUnsupportedLiteralKey
	}
	return nil
}

func literalKeyName(character string) (string, error) {
	if err := ValidateLiteralKey(character); err != nil {
		return "", err
	}
	if character == " " {
		return "Space", nil
	}
	return character, nil
}

// SendLiteralKey sends one literal character without retrying. An acknowledgement
// confirms transport only; callers must check that the picker consumed the key.
func (c *Client) SendLiteralKey(ctx context.Context, paneID, character string) error {
	key, err := literalKeyName(character)
	if err != nil {
		return err
	}
	if c == nil || c.api == nil || paneID == "" {
		return fmt.Errorf("%w: pane is required", ErrInvalidPaneInput)
	}
	return c.api.requestResult(ctx, "pane.send_keys", map[string]any{
		"pane_id": paneID,
		"keys":    []string{key},
	}, "ok", nil)
}
