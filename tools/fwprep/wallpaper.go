// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"archive/zip"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/big"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/blacktop/go-plist"
)

// Wallpapers in the .tendies format of Nugget and Pocket Poster (documentation.md in
// github.com/leminlimez/Nugget describes it): a zip archive of poster descriptors, the
// directories PosterBoard offers its wallpapers from. A folder of the archive says where they go:
//
//	descriptor(s)   each directory in it is a descriptor, given a UUID and an identifier of its own
//	                here; "video" or "photos" and "mercury" in the folder's name choose the provider
//	container       the paths of PosterBoard's own container; only descriptors are taken from it, as
//	                the rest (the store's database, configurations) would replace what is set up
//
// The archive comes from anyone: nothing is written but regular files under the providers' own
// descriptors directories, and its sizes are bounded.
const (
	posterExtensions  = "private/var/mobile/Library/Application Support/PRBPosterExtensionDataStore/61/Extensions"
	posterContainer   = "Library/Application Support/PRBPosterExtensionDataStore/"
	maxWallpaperFiles = 20000
	maxWallpaperBytes = 1 << 30
	maxWallpapers     = 50
)

func wallpaperProvider(folder string) string {
	switch {
	case strings.Contains(folder, "video"), strings.Contains(folder, "photos"):
		return "com.apple.PhotosUIPrivate.PhotosPosterProvider"
	case strings.Contains(folder, "mercury"):
		return "com.apple.MercuryPoster"
	}
	return "com.apple.WallpaperKit.CollectionsPoster"
}

// wallpaperTarget says where an archive's file goes: the provider, the descriptor's directory
// and the path in it. own: the descriptor gets a UUID and identifier of its own.
func wallpaperTarget(name string) (provider, descriptor, rest string, own, ok bool) {
	parts := strings.Split(strings.ReplaceAll(name, `\`, "/"), "/")
	for _, p := range parts {
		if p == "" || p == "__MACOSX" || strings.HasPrefix(p, ".") {
			return
		}
	}
	for i, p := range parts[:len(parts)-1] {
		folder := strings.ToLower(p)
		if folder == "container" {
			inside, found := strings.CutPrefix(strings.Join(parts[i+1:], "/"), posterContainer)
			f := strings.Split(inside, "/") // 61/Extensions/PROVIDER/descriptors/UUID/...
			if !found || len(f) < 6 || f[1] != "Extensions" || f[3] != "descriptors" {
				return
			}
			return f[2], f[4], path.Join(f[5:]...), false, true
		}
		if strings.Contains(folder, "descriptor") {
			if len(parts) < i+3 {
				return
			}
			return wallpaperProvider(folder), strings.Join(parts[:i+2], "/"), path.Join(parts[i+2:]...), true, true
		}
	}
	return
}

type wallpaper struct {
	provider, dir string
	id            int // 0: the archive's own
}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return strings.ToUpper(fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])), nil
}

// setWallpaperID gives a descriptor's file the identifier: two of the same are one to PosterBoard.
func setWallpaperID(name string, data []byte, id int) ([]byte, error) {
	key, deep := "", false
	switch {
	case name == posterDescIDFile:
		return []byte(strconv.Itoa(id)), nil
	case name == "com.apple.posterkit.provider.contents.userInfo":
		key, deep = "wallpaperRepresentingIdentifier", true
	case strings.HasSuffix(name, "Wallpaper.plist"):
		key = "identifier"
	default:
		return data, nil
	}
	var doc map[string]any
	format, err := plist.Unmarshal(data, &doc)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	var set func(m map[string]any)
	set = func(m map[string]any) {
		for k, v := range m {
			if k == key {
				m[k] = id
			} else if sub, ok := v.(map[string]any); ok && deep {
				set(sub)
			}
		}
	}
	set(doc)
	if format != plist.BinaryFormat && format != plist.XMLFormat {
		format = plist.BinaryFormat
	}
	return plist.Marshal(doc, format)
}

// addWallpapers puts an archive's descriptors into the root and returns how many. Each is made
// beside the providers' directories and renamed into place, whole or not at all.
func addWallpapers(root, archive string) (count int, err error) {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return 0, fmt.Errorf("not a .tendies file: %w", err)
	}
	defer z.Close()
	if len(z.File) > maxWallpaperFiles {
		return 0, errors.New("the archive has too many files")
	}
	mobile := walkRealDirs(root, "private", "var", "mobile", "Library")
	if mobile == "" {
		return 0, errors.New("no iOS here")
	}
	staging, err := os.MkdirTemp(mobile, ".idroid-wallpaper-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(staging)
	// Go through os.Root: neither the archive's names nor a link leads out of it.
	stage, err := os.OpenRoot(staging)
	if err != nil {
		return 0, err
	}
	defer stage.Close()
	found := map[string]*wallpaper{}
	left := int64(maxWallpaperBytes)
	for _, f := range z.File {
		if !f.Mode().IsRegular() {
			continue
		}
		provider, descriptor, rest, own, ok := wallpaperTarget(f.Name)
		if !ok {
			continue
		}
		if !filepath.IsLocal(provider) || !filepath.IsLocal(descriptor) || !filepath.IsLocal(rest) ||
			strings.Contains(provider, "/") {
			return 0, fmt.Errorf("unsafe path in the archive: %q", f.Name)
		}
		key := provider + "\x00" + descriptor
		w := found[key]
		if w == nil {
			if len(found) == maxWallpapers {
				return 0, errors.New("the archive has too many wallpapers")
			}
			w = &wallpaper{provider: provider, dir: descriptor}
			if own {
				n, err := rand.Int(rand.Reader, big.NewInt(900000))
				if err != nil {
					return 0, err
				}
				w.id = 100000 + int(n.Int64())
				if w.dir, err = newUUID(); err != nil {
					return 0, err
				}
			}
			found[key] = w
		}
		in, err := f.Open()
		if err != nil {
			return 0, err
		}
		data, err := io.ReadAll(io.LimitReader(in, left+1))
		in.Close()
		if err != nil {
			return 0, fmt.Errorf("%s: %w", f.Name, err)
		}
		if left -= int64(len(data)); left < 0 {
			return 0, errors.New("the archive is too large")
		}
		if w.id != 0 {
			if data, err = setWallpaperID(path.Base(rest), data, w.id); err != nil {
				return 0, err
			}
		}
		to := path.Join(w.provider, w.dir, rest)
		if err := stage.MkdirAll(path.Dir(to), 0o755); err != nil {
			return 0, err
		}
		if err := stage.WriteFile(to, data, 0o644); err != nil {
			return 0, err
		}
	}
	if len(found) == 0 {
		return 0, errors.New("no wallpapers in this file")
	}
	guest, err := os.OpenRoot(root)
	if err != nil {
		return 0, err
	}
	defer guest.Close()
	rel, err := filepath.Rel(root, staging)
	if err != nil {
		return 0, err
	}
	for _, w := range found {
		dir := path.Join(posterExtensions, w.provider, "descriptors")
		if err := guest.MkdirAll(dir, 0o755); err != nil {
			return count, err
		}
		to := path.Join(dir, w.dir)
		if err := guest.RemoveAll(to); err != nil { // the same container archive, added again
			return count, err
		}
		if err := guest.Rename(path.Join(filepath.ToSlash(rel), w.provider, w.dir), to); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func wallpaperCmd(args []string) error {
	fl := flag.NewFlagSet("wallpaper", flag.ExitOnError)
	root := fl.String("root", "", "the root")
	fl.Parse(args)
	if *root == "" || fl.NArg() != 1 {
		usage()
	}
	n, err := addWallpapers(*root, fl.Arg(0))
	if err != nil {
		return err
	}
	fmt.Println("wallpapers", n)
	return nil
}
