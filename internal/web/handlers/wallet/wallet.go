package wallet

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// BuildLoginMessage returns a message suitable for MetaMask personal_sign.
// Keep it stable so frontend and backend match.
func BuildLoginMessage(address, nonce string) string {
	return fmt.Sprintf(
		"CTFMarket Login\n\nAddress: %s\nNonce: %s\n\nSign this message to authenticate.",
		strings.ToLower(address),
		nonce,
	)
}

func IsHexAddress(addr string) bool {
	return common.IsHexAddress(addr)
}

// RecoverAddressFromPersonalSign recovers the signer address from a MetaMask personal_sign signature.
// Signature is a 65-byte hex string with 0x prefix.
func RecoverAddressFromPersonalSign(message, sigHex string) (string, error) {
	sig, err := decodeHex(sigHex)
	if err != nil {
		return "", err
	}
	if len(sig) != 65 {
		return "", errors.New("signature must be 65 bytes")
	}
	// MetaMask returns v as 27/28 sometimes; go-ethereum expects 0/1.
	if sig[64] >= 27 {
		sig[64] -= 27
	}
	if sig[64] != 0 && sig[64] != 1 {
		return "", errors.New("invalid recovery id")
	}

	hash := accountsTextHash([]byte(message))
	pub, err := crypto.SigToPub(hash, sig)
	if err != nil {
		return "", err
	}
	addr := crypto.PubkeyToAddress(*pub)
	return strings.ToLower(addr.Hex()), nil
}

// EIP-191: keccak256("\x19Ethereum Signed Message:\n" + len(message) + message)
func accountsTextHash(data []byte) []byte {
	prefix := fmt.Sprintf("\x19Ethereum Signed Message:\n%d", len(data))
	return crypto.Keccak256([]byte(prefix), data)
}

func decodeHex(s string) ([]byte, error) {
	s = strings.TrimPrefix(s, "0x")
	if len(s)%2 == 1 {
		s = "0" + s
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil, err
	}
	return b, nil
}
