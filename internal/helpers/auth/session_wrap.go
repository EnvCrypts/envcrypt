package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"

	"github.com/google/uuid"
)

type WrappedSession struct {
	Ciphertext   []byte
	Nonce        []byte
	EphemeralPub []byte
}

func WrapSessionForUser(sessionID uuid.UUID, userPublicKey []byte) (*WrappedSession, error) {
	publicKey, err := ecdh.X25519().NewPublicKey(userPublicKey)
	if err != nil {
		return nil, err
	}

	ephemeral, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}

	sharedSecret, err := ephemeral.ECDH(publicKey)
	if err != nil {
		return nil, err
	}

	wrapKey, err := hkdf.Key(sha256.New, sharedSecret, nil, "envcrypt-recovery-session", 32)
	if err != nil {
		return nil, err
	}

	block, err := aes.NewCipher(wrapKey)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}

	return &WrappedSession{
		Ciphertext:   gcm.Seal(nil, nonce, sessionID[:], nil),
		Nonce:        nonce,
		EphemeralPub: ephemeral.PublicKey().Bytes(),
	}, nil
}
