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
	"errors"
	"net"
	"time"

	"github.com/hirochachacha/go-smb2"
)

const (
	dialTimeout = 10 * time.Second
	listTimeout = 30 * time.Second
)

// IsUnreachable reports whether the host could not be contacted, so it is worth trying again later.
// It is false if the host answered with an error: insisting with a wrong password may lock the account.
func IsUnreachable(err error) bool {
	var netErr *net.OpError // not net.Error, as file system errors satisfy that interface too
	var transportErr *smb2.TransportError
	return errors.As(err, &netErr) || errors.As(err, &transportErr)
}

func ConnectSambaService(host, port, username, password, directory string) error {
	conn, err := net.Dial("tcp", host+":"+port)
	if err != nil {
		return err
	}
	defer conn.Close()
	d := &smb2.Dialer{
		Initiator: &smb2.NTLMInitiator{
			User:     username,
			Password: password,
		},
	}

	s, err := d.Dial(conn)
	if err != nil {
		return err
	}
	defer s.Logoff()
	names, err := s.ListSharenames()
	if err != nil {
		return err
	}

	for _, name := range names {
		if name == directory {
			return nil
		}
	}
	return errors.New("directory not found")
}

//get share name list
func GetSambaSharesList(host, port, username, password string) ([]string, error) {
	conn, err := net.DialTimeout("tcp", host+":"+port, dialTimeout)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	// a host that is still starting may accept the connection and never answer
	if err := conn.SetDeadline(time.Now().Add(listTimeout)); err != nil {
		return nil, err
	}
	d := &smb2.Dialer{
		Initiator: &smb2.NTLMInitiator{
			User:     username,
			Password: password,
		},
	}

	s, err := d.Dial(conn)
	if err != nil {
		return nil, err
	}
	defer s.Logoff()
	names, err := s.ListSharenames()
	if err != nil {
		return nil, err
	}
	return names, err
}
