package auth

import (
	"crypto/mldsa"
	"errors"
	"log"
	"os"
	"strings"
)

func storePrivateKey(hostname string, sk *mldsa.PrivateKey) bool {
	var pathBuilder strings.Builder
	pathBuilder.WriteString("~/.crtboard/keys/")
	pathBuilder.WriteString(hostname)
	os.MkdirAll(pathBuilder.String(), os.ModePerm)
	// The private key we are using the sign *our* payload
	pathBuilder.WriteString("/crtboardd.key")
	f, err := os.Create(pathBuilder.String())
	if err != nil {
		log.Println(err)
		return false
	}
	defer f.Close()
	_, wErr := f.Write(sk.Bytes())
	if wErr != nil {
		log.Println(err)
		return false
	}
	return true
}

// Generate a key pair for outgoing pair of a hostname
// save the private key to fs and return public key.
func GenerateOutgoingKeyPair(hostname string) ([]byte, error) {
	// The signer generates a new ML-DSA-65 key pair.
	sk, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		log.Println(err)
	}

	// Store the private key
	successful := storePrivateKey(hostname, sk)
	if !successful {
		return []byte{}, errors.New("Unable to save private Key")
	}
	// The signer publishes the public key encoding.
	publicKey := sk.PublicKey().Bytes()
	return publicKey, nil
}
