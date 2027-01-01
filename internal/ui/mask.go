package ui

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

const maskedAPIKey = "dcs_…"

var apiKeyPattern = regexp.MustCompile(`dcs_[A-Za-z0-9_-]+`)

func MaskAPIKeys(text string) string {
	return apiKeyPattern.ReplaceAllString(text, maskedAPIKey)
}

func EscapeUnprintable(text string) string {
	var escaped strings.Builder
	for _, r := range text {
		if IsUnprintable(r) {
			escaped.WriteString(strings.Trim(strconv.QuoteRune(r), "'"))
			continue
		}
		escaped.WriteRune(r)
	}
	return escaped.String()
}

func IsUnprintable(r rune) bool {
	return r != '\n' && r != '\t' && !unicode.IsGraphic(r)
}

const maskSecretPrefixLen = 12

func MaskSecret(secret string) string {
	if len(secret) <= maskSecretPrefixLen {
		return ""
	}
	return secret[:maskSecretPrefixLen] + "…"
}
