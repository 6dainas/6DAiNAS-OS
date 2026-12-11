package file

// Archive writers for "download as archive" (#13). These replace
// github.com/mholt/archiver/v3, which is unmaintained and has advisories with
// no fixed release (GO-2024-2698, GO-2025-3605, and GO-2025-4020 through its
// rardecode dependency). Downloads only ever write archives, so this needs
// the writing half only: the standard library's archive/zip and archive/tar,
// plus the same compressors archiver used for the other tar formats.

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/dsnet/compress/bzip2"
	"github.com/golang/snappy"
	"github.com/pierrec/lz4/v4"
	"github.com/ulikunitz/xz"
)

// ArchiveWriter streams files into one archive written to an io.Writer.
type ArchiveWriter interface {
	// Create starts the archive on out.
	Create(out io.Writer) error
	// Write adds one entry. name is relative and uses the OS separator;
	// for a directory r is ignored.
	Write(name string, info fs.FileInfo, r io.Reader) error
	// Close finishes the archive. It does not close out.
	Close() error
}

var errArchiveNotCreated = errors.New("archive: Create was not called")

// entryName turns a relative path into an archive entry name: forward
// slashes, no leading slash or dot segments, and a trailing slash for a
// directory.
func entryName(name string, isDir bool) (string, error) {
	name = filepath.ToSlash(filepath.Clean(name))
	name = strings.TrimLeft(name, "/")
	if name == "" || name == "." || name == ".." || strings.HasPrefix(name, "../") {
		return "", errors.New("archive: invalid entry name")
	}
	if isDir {
		name += "/"
	}
	return name, nil
}

type zipArchive struct{ w *zip.Writer }

func (a *zipArchive) Create(out io.Writer) error {
	a.w = zip.NewWriter(out)
	return nil
}

func (a *zipArchive) Write(name string, info fs.FileInfo, r io.Reader) error {
	if a.w == nil {
		return errArchiveNotCreated
	}
	name, err := entryName(name, info.IsDir())
	if err != nil {
		return err
	}
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name = name
	if info.IsDir() {
		header.Method = zip.Store
	} else {
		header.Method = zip.Deflate
	}
	w, err := a.w.CreateHeader(header)
	if err != nil || info.IsDir() {
		return err
	}
	_, err = io.Copy(w, r)
	return err
}

func (a *zipArchive) Close() error {
	if a.w == nil {
		return nil
	}
	return a.w.Close()
}

// tarArchive writes a tar stream, optionally through a compressor.
type tarArchive struct {
	compress   func(io.Writer) (io.WriteCloser, error)
	compressor io.WriteCloser
	w          *tar.Writer
}

func (a *tarArchive) Create(out io.Writer) error {
	if a.compress != nil {
		c, err := a.compress(out)
		if err != nil {
			return err
		}
		a.compressor = c
		out = c
	}
	a.w = tar.NewWriter(out)
	return nil
}

func (a *tarArchive) Write(name string, info fs.FileInfo, r io.Reader) error {
	if a.w == nil {
		return errArchiveNotCreated
	}
	name, err := entryName(name, info.IsDir())
	if err != nil {
		return err
	}
	header, err := tar.FileInfoHeader(info, "")
	if err != nil {
		return err
	}
	header.Name = name
	// Leave out the host's user and group names.
	header.Uname, header.Gname = "", ""
	if err := a.w.WriteHeader(header); err != nil || info.IsDir() {
		return err
	}
	_, err = io.Copy(a.w, r)
	return err
}

func (a *tarArchive) Close() error {
	if a.w == nil {
		return nil
	}
	err := a.w.Close()
	if a.compressor != nil {
		if cerr := a.compressor.Close(); err == nil {
			err = cerr
		}
	}
	return err
}

func newArchiveWriter(format string) (string, ArchiveWriter, error) {
	switch format {
	case "zip", "":
		return ".zip", &zipArchive{}, nil
	case "tar":
		return ".tar", &tarArchive{}, nil
	case "targz":
		return ".tar.gz", &tarArchive{compress: func(w io.Writer) (io.WriteCloser, error) {
			return gzip.NewWriter(w), nil
		}}, nil
	case "tarbz2":
		return ".tar.bz2", &tarArchive{compress: func(w io.Writer) (io.WriteCloser, error) {
			return bzip2.NewWriter(w, nil)
		}}, nil
	case "tarxz":
		return ".tar.xz", &tarArchive{compress: func(w io.Writer) (io.WriteCloser, error) {
			return xz.NewWriter(w)
		}}, nil
	case "tarlz4":
		return ".tar.lz4", &tarArchive{compress: func(w io.Writer) (io.WriteCloser, error) {
			return lz4.NewWriter(w), nil
		}}, nil
	case "tarsz":
		return ".tar.sz", &tarArchive{compress: func(w io.Writer) (io.WriteCloser, error) {
			return snappy.NewBufferedWriter(w), nil
		}}, nil
	default:
		return "", nil, errors.New("format not implemented")
	}
}
