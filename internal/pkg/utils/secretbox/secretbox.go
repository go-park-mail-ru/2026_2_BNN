package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"errors"
	"fmt"
)

const keySize = 32

var ErrDecrypt = errors.New("cannot decrypt")

type Box struct {
	aead cipher.AEAD
}

func New(hexKey string) (*Box, error) {
	key, err := hex.DecodeString(hexKey)
	if err != nil {
		return nil, fmt.Errorf("decode key: %w", err)
	}
	if len(key) != keySize {
		return nil, fmt.Errorf("key must be %d bytes, got %d", keySize, len(key))
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create cipher: %w", err)
	}

	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, fmt.Errorf("create gcm: %w", err)
	}

	return &Box{aead: aead}, nil
}

func (b *Box) Seal(plaintext, additionalData []byte) []byte {
	return b.aead.Seal(nil, nil, plaintext, additionalData)
}

func (b *Box) Open(sealed, additionalData []byte) ([]byte, error) {
	plaintext, err := b.aead.Open(nil, nil, sealed, additionalData)
	if err != nil {
		return nil, ErrDecrypt
	}

	return plaintext, nil
}
