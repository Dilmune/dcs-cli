package ui

const maskSecretPrefixLen = 12

func MaskSecret(secret string) string {
	if len(secret) <= maskSecretPrefixLen {
		return ""
	}
	return secret[:maskSecretPrefixLen] + "…"
}
