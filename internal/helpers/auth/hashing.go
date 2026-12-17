package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"runtime"

	"golang.org/x/crypto/argon2"
)

var hashSlots = make(chan struct{}, runtime.NumCPU())

type Argon2idParams struct {
	Time        uint32 `json:"time"`
	Memory      uint32 `json:"memory"`
	Parallelism uint8  `json:"parallelism"`
	KeyLength   uint32 `json:"key_length"`
}
type PasswordHash struct {
	Hash          string
	Salt          []byte
	Argon2idParam Argon2idParams
}

func idKey(password, salt []byte, time, memory uint32, parallelism uint8, keyLen uint32) []byte {
	hashSlots <- struct{}{}
	defer func() { <-hashSlots }()

	return argon2.IDKey(password, salt, time, memory, parallelism, keyLen)
}

func HashPassword(password string) (*PasswordHash, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}

	time := uint32(3)
	memory := uint32(64 * 1024)
	parallelism := uint8(1)
	keyLen := uint32(32)

	hash := idKey(
		[]byte(password),
		salt,
		time,
		memory,
		parallelism,
		keyLen,
	)

	return &PasswordHash{
		Hash: base64.RawStdEncoding.EncodeToString(hash),
		Salt: salt,
		Argon2idParam: Argon2idParams{
			time,
			memory,
			parallelism,
			keyLen,
		},
	}, nil

}

func VerifyPassword(password string, stored *PasswordHash) bool {
	salt := stored.Salt
	expectedHash, _ := base64.RawStdEncoding.DecodeString(stored.Hash)

	hash := idKey(
		[]byte(password),
		salt,
		stored.Argon2idParam.Time,
		stored.Argon2idParam.Memory,
		stored.Argon2idParam.Parallelism,
		uint32(len(expectedHash)),
	)

	return subtle.ConstantTimeCompare(hash, expectedHash) == 1
}
