package secretbox

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testKey = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

func TestSealOpen(t *testing.T) {
	box, err := New(testKey)
	require.NoError(t, err)

	sealed := box.Seal([]byte("sk-secret"), []byte("user/openai"))
	assert.NotContains(t, string(sealed), "sk-secret")
	assert.NotEqual(t, sealed, box.Seal([]byte("sk-secret"), []byte("user/openai")))

	plain, err := box.Open(sealed, []byte("user/openai"))
	require.NoError(t, err)
	assert.Equal(t, "sk-secret", string(plain))

	_, err = box.Open(sealed, []byte("other/openai"))
	assert.ErrorIs(t, err, ErrDecrypt)

	sealed[len(sealed)-1] ^= 1
	_, err = box.Open(sealed, []byte("user/openai"))
	assert.ErrorIs(t, err, ErrDecrypt)
}

func TestOpenWithAnotherKey(t *testing.T) {
	first, err := New(testKey)
	require.NoError(t, err)
	second, err := New(strings.Repeat("ab", keySize))
	require.NoError(t, err)

	_, err = second.Open(first.Seal([]byte("sk-secret"), nil), nil)
	assert.ErrorIs(t, err, ErrDecrypt)
}

func TestNewBadKey(t *testing.T) {
	_, err := New("not hex")
	assert.Error(t, err)

	_, err = New("0011")
	assert.Error(t, err)
}
