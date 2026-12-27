package mail

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"

	"tarot/internal/conf"
)

// VerificationCodeTPL builds a verification-code message using DefaultStyle.
func VerificationCodeTPL(name, email, code string) (*Message, error) {
	return verificationCodeMessage(DefaultStyle, name, email, code)
}

// VerificationCodeStyledTPL builds a verification-code message using the given
// style. An unknown style falls back to DefaultStyle.
func VerificationCodeStyledTPL(style Style, name, email, code string) (*Message, error) {
	return verificationCodeMessage(style, name, email, code)
}

// verificationCodeMessage renders the style's template into an HTML message.
func verificationCodeMessage(style Style, name, email, code string) (*Message, error) {
	tpl, ok := verificationCodeTpls[style]
	if !ok {
		tpl = verificationCodeTpls[DefaultStyle]
	}
	if strings.TrimSpace(name) == "" {
		name = "there"
	}
	var body bytes.Buffer
	if err := tpl.Execute(&body, map[string]string{
		"Name":    name,
		"Code":    code,
		"AppName": conf.App.Name,
	}); err != nil {
		return nil, err
	}
	m := NewMessage([]string{email}, "Verification Code")
	m.SetBodyHTML(body.String())
	return m, nil
}

// GenerateVerificationCode returns a cryptographically random 6-digit code.
func GenerateVerificationCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()+100000), nil
}
