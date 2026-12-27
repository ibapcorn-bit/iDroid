// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/blacktop/go-plist"
	"golang.org/x/sys/unix"
)

// Features of other iPhones that iOS shows where MobileGestalt says the device has them. It
// answers from a cache on disk before it asks the hardware, and these are set in it, by the names
// (hashes of the questions) it keeps them under. Nothing that names the device, its chip or its
// region is among them. What was there is kept beside the registry, and put back once a feature
// is turned off.
var gestaltFeatures = map[string]map[string]any{
	"boot-chime":      {"QHxt+hGLaBPbQJbXiUJX3w": 1},
	"charge-limit":    {"37NVydb//GP/GrhuTN+exg": 1},
	"crash-detection": {"HCzWusHQwZDea6nNhaKndw": 1},
	"tap-to-wake":     {"yZf3GTRMGTuwSV/lD7Cagw": 1},
	"camera-control":  {"CwvKxM2cEogD3p+HYgaW0Q": 1, "oOV1jhJbdV3AddkcCg0AEA": 1},
	"action-button":   {"cT44WE1EohiwRzhsZ8xEsw": 1},
	"always-on":       {"2OOJf1VhaM7NxfRok3HbWQ": 1, "j8/Omm6s1lsmTDFsXjsBfA": 1},
	"pencil":          {"yhHcB0iH0d1XzPO/CFd3ow": 1},
	"stage-manager":   {"qeaj75wk3HF4DwQ8qbIi7g": 1},
	"no-parallax":     {"UIParallaxCapability": 0},
}

const gestaltOriginals = "System/Library/Caches/idroid/gestalt.json"

// setGestaltFeatures makes the cache have these features and no others of the list. It returns
// false where there is no cache yet: iOS makes it as it first boots, and the next boot sets them.
func setGestaltFeatures(root string, features []string) (bool, error) {
	want := map[string]any{}
	for _, f := range features {
		keys, ok := gestaltFeatures[f]
		if !ok {
			return false, fmt.Errorf("unknown feature %q", f)
		}
		for k, v := range keys {
			want[k] = v
		}
	}
	kept := filepath.Join(root, gestaltOriginals)
	// The value each key had, null for none.
	before := map[string]any{}
	if b, err := os.ReadFile(kept); err == nil {
		if err := json.Unmarshal(b, &before); err != nil {
			return false, fmt.Errorf("%s: %w", gestaltOriginals, err)
		}
	} else if !os.IsNotExist(err) {
		return false, err
	}
	if len(want) == 0 && len(before) == 0 {
		return true, nil
	}
	dir := walkRealDirs(root, "private", "var", "containers", "Shared", "SystemGroup",
		"systemgroup.com.apple.mobilegestaltcache", "Library", "Caches")
	if dir == "" {
		return false, nil
	}
	path := filepath.Join(dir, "com.apple.MobileGestalt.plist")
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW, 0)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("%s: not a regular file", path)
	}
	raw, err := io.ReadAll(f)
	if err != nil {
		return false, err
	}
	var doc map[string]any
	format, err := plist.Unmarshal(raw, &doc)
	if err != nil {
		return false, err
	}
	extra, ok := doc["CacheExtra"].(map[string]any)
	if !ok {
		return false, fmt.Errorf("%s has no CacheExtra", path)
	}
	for k, v := range before {
		if v == nil {
			delete(extra, k)
		} else if n, ok := v.(float64); ok {
			extra[k] = int64(n)
		} else {
			extra[k] = v
		}
	}
	before = map[string]any{}
	for k, v := range want {
		switch old := extra[k].(type) {
		case nil, bool, string, int64, uint64, float64:
			before[k] = old
		default:
			return false, fmt.Errorf("unexpected value of %s", k)
		}
		extra[k] = v
	}
	// The originals first: a cache with features and no record of them could not be put back.
	b, err := json.Marshal(before)
	if err != nil {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(kept), 0o755); err != nil {
		return false, err
	}
	if len(before) > 0 {
		if err := writeFileAtomic(kept, b); err != nil {
			return false, err
		}
	}
	if format != plist.XMLFormat {
		format = plist.BinaryFormat
	}
	data, err := plist.Marshal(doc, format)
	if err != nil {
		return false, err
	}
	if err := writeFileAtomicWithXattrs(path, data, info.Mode().Perm(), readGuestMetaXattrs(int(f.Fd()))); err != nil {
		return false, err
	}
	if len(before) == 0 {
		if err := os.Remove(kept); err != nil && !os.IsNotExist(err) {
			return false, err
		}
	}
	return true, nil
}

func gestaltCmd(args []string) error {
	fl := flag.NewFlagSet("gestalt", flag.ExitOnError)
	root := fl.String("root", "", "the root")
	set := fl.String("set", "", "the features to have, separated by commas")
	fl.Parse(args)
	if *root == "" || fl.NArg() != 0 {
		usage()
	}
	var features []string
	for _, f := range strings.Split(*set, ",") {
		if f != "" {
			features = append(features, f)
		}
	}
	ready, err := setGestaltFeatures(*root, features)
	if err == nil && !ready {
		fmt.Println("gestalt: no cache yet; set at the next boot")
	}
	return err
}
