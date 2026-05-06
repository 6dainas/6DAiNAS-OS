package encryption

import "golang.org/x/crypto/bcrypt"

const bcryptCost = 12

// HashPassword creates a bcrypt hash. Returns the hash string or an error.
func HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

// CheckPassword returns true if password matches the bcrypt hash.
func CheckPassword(password, hash string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// IsBcryptHash returns true if the string is a bcrypt hash (starts with $2).
func IsBcryptHash(s string) bool {
	return len(s) >= 4 && s[0] == '$' && s[1] == '2'
}
