package metriccrypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"errors"
)

const ContentEncoding = "gzip, metrics-encrypted"

// Encrypt упаковывает ключ AES в RSA-OAEP перед телом, зашифрованным AES-GCM.
func Encrypt(public *rsa.PublicKey, body []byte) ([]byte, error) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	prefix, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, public, key, nil)
	if err != nil {
		return nil, err
	}
	gcm, err := makeGCM(key)
	if err != nil {
		return nil, err
	}
	return gcm.Seal(prefix, nil, body, nil), nil
}

func Decrypt(private *rsa.PrivateKey, body []byte) ([]byte, error) {
	size := private.Size()
	if len(body) < size {
		return nil, errors.New("missing RSA key envelope")
	}
	key, err := rsa.DecryptOAEP(sha256.New(), nil, private, body[:size], nil)
	if err != nil {
		return nil, err
	}
	gcm, err := makeGCM(key)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, nil, body[size:], nil)
}

func makeGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}
