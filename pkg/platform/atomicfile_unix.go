//go:build unix

package platform

import (
	"os"
	"syscall"
)

type fileOwner struct {
	known    bool
	uid, gid int
}

func ownerOf(fi os.FileInfo) fileOwner {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return fileOwner{}
	}
	return fileOwner{known: true, uid: int(st.Uid), gid: int(st.Gid)}
}

// applyTo gives f the recorded owner if it differs from f's current owner.
func (o fileOwner) applyTo(f *os.File) error {
	if !o.known {
		return nil
	}
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if cur := ownerOf(fi); cur.known && cur.uid == o.uid && cur.gid == o.gid {
		return nil
	}
	return f.Chown(o.uid, o.gid)
}
