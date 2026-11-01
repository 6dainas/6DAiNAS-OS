//go:build !unix

package platform

import "os"

type fileOwner struct{}

func ownerOf(os.FileInfo) fileOwner { return fileOwner{} }

func (fileOwner) applyTo(*os.File) error { return nil }
