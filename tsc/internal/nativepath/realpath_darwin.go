//go:build darwin

package nativepath

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// On macOS, filepath.EvalSymlinks performs an os.Lstat per path component —
// O(depth) syscalls with Go entersyscall/exitsyscall overhead on every hop.
// getattrlist(2) with FSOPT_NOFOLLOW + ATTR_CMN_OBJTYPE|ATTR_CMN_FULLPATH and
// ATTR_FILE_LINKCOUNT resolves any directory or single-link regular file in a
// single syscall, returning the kernel-canonicalized path (including resolved
// ancestor symlinks and on-disk APFS casing).
//
// Symlinks (VLNK), hardlinked files (linkCount != 1, where XNU's vnode name
// cache can reflect a concurrent hardlink alias — see TestRealpathHardlinkedFile),
// relative/dotdot paths, special files, and filesystems that do not support
// ATTR_CMN_FULLPATH fall back to filepath.EvalSymlinks.

type darwinAttrlist struct {
	bitmapcount uint16
	reserved    uint16
	commonattr  uint32
	volattr     uint32
	dirattr     uint32
	fileattr    uint32
	forkattr    uint32
}

type darwinAttrreference struct {
	dataoffset int32
	length     uint32
}

const (
	darwinAttrBitMapCount   = 5
	darwinAttrCmnObjType    = 0x00000008
	darwinAttrCmnFullpath   = 0x08000000
	darwinAttrFileLinkCount = 0x00000001
	darwinFsoptNofollow     = 0x00000001
	darwinVreg              = 1
	darwinVdir              = 2
	darwinVlnk              = 5
)

func Realpath(path string) (string, error) {
	if !filepath.IsAbs(path) || len(path) >= 1000 || strings.Contains(path, "..") {
		return filepath.EvalSymlinks(path)
	}
	cleaned := filepath.Clean(path)
	if cleaned == "/" || cleaned == "." {
		return filepath.EvalSymlinks(path)
	}

	pbytes, err := syscall.BytePtrFromString(cleaned)
	if err != nil {
		return "", err
	}

	var al darwinAttrlist
	al.bitmapcount = darwinAttrBitMapCount
	al.commonattr = darwinAttrCmnObjType | darwinAttrCmnFullpath
	al.fileattr = darwinAttrFileLinkCount

	// Kernel response layout:
	//   [0..4):   uint32 totalLength
	//   [4..8):   uint32 objType         (ATTR_CMN_OBJTYPE)
	//   [8..16):  attrreference fullpath (ATTR_CMN_FULLPATH)
	//   [16..20): uint32 linkCount       (ATTR_FILE_LINKCOUNT, present for VREG)
	var buf [4 + 4 + 8 + 4 + 1024]byte
	var errno syscall.Errno
	for {
		_, _, errno = syscall.Syscall6(
			syscall.SYS_GETATTRLIST,
			uintptr(unsafe.Pointer(pbytes)),
			uintptr(unsafe.Pointer(&al)),
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(len(buf)),
			uintptr(darwinFsoptNofollow),
			0,
		)
		if errno != syscall.EINTR {
			break
		}
	}
	if errno != 0 {
		switch errno {
		case syscall.ENOENT, syscall.ENOTDIR, syscall.EACCES, syscall.EPERM, syscall.ELOOP:
			return "", &os.PathError{Op: "lstat", Path: path, Err: errno}
		default:
			return filepath.EvalSymlinks(path)
		}
	}

	objType := *(*uint32)(unsafe.Pointer(&buf[4]))
	if objType == darwinVlnk {
		return filepath.EvalSymlinks(path)
	}
	if objType == darwinVreg {
		linkCount := *(*uint32)(unsafe.Pointer(&buf[16]))
		if linkCount != 1 {
			return filepath.EvalSymlinks(path)
		}
	} else if objType != darwinVdir {
		return filepath.EvalSymlinks(path)
	}

	fpRef := *(*darwinAttrreference)(unsafe.Pointer(&buf[8]))
	start := 8 + int(fpRef.dataoffset)
	length := int(fpRef.length)
	if start < 16 || length <= 0 || start+length > len(buf) {
		return filepath.EvalSymlinks(path)
	}
	raw := buf[start : start+length]
	if nul := bytes.IndexByte(raw, 0); nul >= 0 {
		raw = raw[:nul]
	}
	if len(raw) == 0 {
		return filepath.EvalSymlinks(path)
	}
	return string(raw), nil
}
