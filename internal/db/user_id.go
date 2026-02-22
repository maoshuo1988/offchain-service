package db

import (
	"strings"

	"github.com/ethereum/go-ethereum/crypto"
)

// UserIDFromAddress returns a stable ID derived from wallet address.
// It is keccak256(lowercase(address)) hex-encoded with 0x prefix.
func UserIDFromAddress(address string) string {
	addr := strings.ToLower(address)
	h := crypto.Keccak256([]byte(addr))
	return "0x" + hexEncode(h)
}

func hexEncode(b []byte) string {
	const hexdigits = "0123456789abcdef"
	out := make([]byte, len(b)*2)
	for i, v := range b {
		out[i*2] = hexdigits[v>>4]
		out[i*2+1] = hexdigits[v&0x0f]
	}
	return string(out)
}
