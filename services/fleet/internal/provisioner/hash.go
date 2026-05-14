package provisioner

import "crypto/sha256"

func sha256OfBytes(b []byte) []byte {
	s := sha256.Sum256(b)
	return s[:]
}
