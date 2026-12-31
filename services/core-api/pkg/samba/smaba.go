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
	"net"

	"github.com/cloudsoda/go-smb2"
)

// GetSambaSharesList returns the names of the shares the server offers.
func GetSambaSharesList(host, port, username, password string) ([]string, error) {
	d := &smb2.Dialer{
		Initiator: &smb2.NTLMInitiator{
			User:     username,
			Password: password,
		},
	}

	s, err := d.Dial(context.Background(), net.JoinHostPort(host, port))
	if err != nil {
		return nil, err
	}
	defer s.Logoff()
	return s.ListSharenames()
}
