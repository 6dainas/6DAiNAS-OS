/*
 * @Author: LinkLeong link@icewhale.com
 * @Date: 2022-06-14 14:33:25
 * @LastEditors: LinkLeong
 * @LastEditTime: 2022-06-14 14:33:49
 * @Description:
 * @Website: https://www.casaos.io
 * Copyright (c) 2022 by icewhale, All Rights Reserved.
 */
package encryption

import (
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

const (
	// MinPasswordLength applies to passwords accepted by the user API.
	MinPasswordLength = 8
	bcryptCost        = 12
)

// HashPassword creates the password representation stored for new or changed
// credentials. bcrypt includes a unique salt in every generated hash.
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	return string(hash), err
}

// VerifyPassword validates a stored password. Existing MD5 values are accepted
// only long enough to transparently replace them with bcrypt after a successful
// login; new passwords are never written as MD5.
func VerifyPassword(stored, password string) (valid, needsUpgrade bool) {
	if strings.HasPrefix(stored, "$2") {
		if bcrypt.CompareHashAndPassword([]byte(stored), []byte(password)) != nil {
			return false, false
		}
		cost, err := bcrypt.Cost([]byte(stored))
		return true, err != nil || cost < bcryptCost
	}

	legacy := legacyMD5(password)
	return subtle.ConstantTimeCompare([]byte(stored), []byte(legacy)) == 1, true
}

func legacyMD5(str string) string {
	h := md5.New()
	h.Write([]byte(str))
	return hex.EncodeToString(h.Sum(nil))
}
