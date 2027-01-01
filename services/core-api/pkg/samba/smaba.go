/*
 * @Author: LinkLeong link@icewhale.org
 * @Date: 2022-07-27 10:35:29
 * @LastEditors: LinkLeong
 * @LastEditTime: 2022-08-01 13:56:44
 * @FilePath: /CasaOS/pkg/samba/smaba.go
 * @Description:
 * @Website: https://www.casaos.io
 * Copyright (c) 2022 by icewhale, All Rights Reserved.
 */
package samba

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/cloudsoda/go-smb2"
)

// listTimeout limits how long a computer may take to answer.
const listTimeout = 15 * time.Second

var (
	ErrUnreachable = errors.New("the other computer did not answer: check its address, that it is on, and that file sharing is turned on there")
	ErrSignIn      = errors.New("the other computer did not accept this user name and password")
	ErrNoShares    = errors.New("the other computer has no shared folder that this account can open")
)

// signInStatuses are the NTSTATUS codes that mean the account was refused.
var signInStatuses = map[uint32]bool{
	0xC0000022: true, // access denied
	0xC0000064: true, // no such user
	0xC000006A: true, // wrong password
	0xC000006D: true, // logon failure
	0xC000006E: true, // account restriction
	0xC000006F: true, // not at this time of day
	0xC0000070: true, // not from this computer
	0xC0000071: true, // password expired
	0xC0000072: true, // account disabled
	0xC000015B: true, // logon type not granted
	0xC0000193: true, // account expired
	0xC0000224: true, // password must be changed
	0xC0000234: true, // account locked
}

// GetSambaSharesList returns the names of the shares the server offers.
func GetSambaSharesList(host, port, username, password string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
	defer cancel()
	d := &smb2.Dialer{
		Initiator: &smb2.NTLMInitiator{
			User:     username,
			Password: password,
		},
	}

	s, err := d.Dial(ctx, net.JoinHostPort(host, port))
	if err != nil {
		return nil, explain(err)
	}
	defer s.Logoff()
	names, err := s.WithContext(ctx).ListSharenames()
	if err != nil {
		return nil, explain(err)
	}
	return names, nil
}

// explain puts the error that tells the user what to do in front of err.
func explain(err error) error {
	var response *smb2.ResponseError
	if errors.As(err, &response) && signInStatuses[response.Code] {
		return errors.Join(ErrSignIn, err)
	}
	var network net.Error
	if errors.As(err, &network) || errors.Is(err, context.DeadlineExceeded) {
		return errors.Join(ErrUnreachable, err)
	}
	return err
}

// Explanation returns what to tell the user about err, without the technical
// detail, which goes to the log.
func Explanation(err error) string {
	for _, known := range []error{ErrUnreachable, ErrSignIn, ErrNoShares} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return "the connection to the other computer failed"
}
