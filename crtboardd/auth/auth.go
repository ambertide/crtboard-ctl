package auth

import (
	"crypto/mldsa"
	"encoding/base64"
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
func GenerateOutgoingKeyPair(hostname string) (*mldsa.PrivateKey, error) {
	// The signer generates a new ML-DSA-44 key pair.
	sk, err := mldsa.GenerateKey(mldsa.MLDSA44())
	if err != nil {
		log.Println(err)
		return nil, err
	}

	// The signer publishes the public key encoding.
	return sk, nil
}

func ImportIncomingKey(base64EncodedPublicKey string) (*mldsa.PublicKey, error) {
	publicKeyBytes, err := base64.URLEncoding.DecodeString(base64EncodedPublicKey)
	if err != nil {
		log.Println("Unable to properly import public key of client")
		return nil, err
	}
	pk, err := mldsa.NewPublicKey(
		mldsa.MLDSA44(),
		publicKeyBytes,
	)

	return pk, err
}
