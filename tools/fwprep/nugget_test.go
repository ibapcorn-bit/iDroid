// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blacktop/go-plist"
)

func tendies(t *testing.T, files map[string][]byte) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "a.tendies")
	f, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for n, b := range files {
		w, err := z.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(b)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return name
}

func posterRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "private/var/mobile/Library"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestAddWallpapers(t *testing.T) {
	root := posterRoot(t)
	info, err := plist.Marshal(map[string]any{"wallpaperRepresentingIdentifier": 7, "other": "x"}, plist.BinaryFormat)
	if err != nil {
		t.Fatal(err)
	}
	a := tendies(t, map[string][]byte{
		"Pack/descriptors/ONE/" + posterDescIDFile:                                       []byte("7"),
		"Pack/descriptors/ONE/versions/1/com.apple.posterkit.provider.contents.userInfo": info,
		"Pack/descriptors/ONE/versions/1/contents/a.wallpaper/bg.ca/main.caml":           []byte("caml"),
		"Pack/video-descriptors/TWO/versions/0/x":                                        []byte("v"),
		"__MACOSX/Pack/descriptors/ONE/x":                                                []byte("no"),
		"Pack/descriptors/.DS_Store":                                                     []byte("no"),
	})
	n, err := addWallpapers(root, a)
	if err != nil || n != 2 {
		t.Fatalf("%d wallpapers, %v", n, err)
	}
	base := filepath.Join(root, posterExtensions)
	ids, _ := filepath.Glob(filepath.Join(base, "com.apple.WallpaperKit.CollectionsPoster/descriptors/*", posterDescIDFile))
	if len(ids) != 1 || strings.Contains(ids[0], "/ONE/") {
		t.Fatalf("descriptors %v", ids)
	}
	id, _ := os.ReadFile(ids[0])
	b, err := os.ReadFile(filepath.Join(filepath.Dir(ids[0]), "versions/1/com.apple.posterkit.provider.contents.userInfo"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if _, err := plist.Unmarshal(b, &doc); err != nil || doc["other"] != "x" ||
		fmt.Sprint(doc["wallpaperRepresentingIdentifier"]) != string(id) || string(id) == "7" {
		t.Fatalf("identifier %q, %v, %v", id, doc, err)
	}
	if m, _ := filepath.Glob(filepath.Join(base, "com.apple.PhotosUIPrivate.PhotosPosterProvider/descriptors/*/versions/0/x")); len(m) != 1 {
		t.Errorf("video wallpaper %v", m)
	}
	if left, _ := filepath.Glob(filepath.Join(root, "private/var/mobile/Library/.idroid-wallpaper-*")); len(left) != 0 {
		t.Errorf("left over: %v", left)
	}
}

func TestAddWallpapersKeepsToDescriptors(t *testing.T) {
	root := posterRoot(t)
	store := "container/" + posterContainer
	n, err := addWallpapers(root, tendies(t, map[string][]byte{
		store + "61/Extensions/com.apple.MercuryPoster/descriptors/U/a":    []byte("a"),
		store + "61/Extensions/com.apple.MercuryPoster/configurations/U/a": []byte("b"),
		store + "61/PBFPosterExtensionDataStoreSQLiteDatabase.sqlite3":     []byte("db"),
		"container/Library/Preferences/com.apple.PosterBoard.plist":        []byte("p"),
	}))
	if err != nil || n != 1 {
		t.Fatalf("%d, %v", n, err)
	}
	for _, p := range []string{posterExtensions + "/com.apple.MercuryPoster/configurations",
		"private/var/mobile/Library/Preferences"} {
		if _, err := os.Stat(filepath.Join(root, p)); err == nil {
			t.Errorf("%s was written", p)
		}
	}
	for _, name := range []string{"descriptors/../../../x", "descriptors/U/../../../../../x", store + "61/Extensions/../descriptors/U/x"} {
		if n, err := addWallpapers(root, tendies(t, map[string][]byte{name: []byte("x")})); err == nil {
			t.Errorf("%s: %d wallpapers", name, n)
		}
	}
	// A provider's directory that is a link out of the root is not followed.
	out := t.TempDir()
	link := filepath.Join(root, posterExtensions, "com.apple.WallpaperKit.CollectionsPoster")
	if err := os.Symlink(out, link); err != nil {
		t.Fatal(err)
	}
	if _, err := addWallpapers(root, tendies(t, map[string][]byte{"descriptors/U/x": []byte("x")})); err == nil {
		t.Error("followed a link out of the root")
	}
}

func TestGestaltFeaturesComeAndGo(t *testing.T) {
	root := t.TempDir()
	if ready, err := setGestaltFeatures(root, []string{"action-button"}); ready || err != nil {
		t.Fatalf("no cache: %v, %v", ready, err)
	}
	dir := filepath.Join(root, "private/var/containers/Shared/SystemGroup/systemgroup.com.apple.mobilegestaltcache/Library/Caches")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "com.apple.MobileGestalt.plist")
	data, _ := plist.Marshal(map[string]any{"CacheVersion": "24B156", "CacheData": []byte{1, 2},
		"CacheExtra": map[string]any{"cT44WE1EohiwRzhsZ8xEsw": 0, "name": "phone"}}, plist.BinaryFormat)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	extra := func() map[string]any {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if _, err := plist.Unmarshal(b, &doc); err != nil || doc["CacheVersion"] != "24B156" {
			t.Fatal(doc, err)
		}
		return doc["CacheExtra"].(map[string]any)
	}
	for _, set := range [][]string{{"action-button", "charge-limit"}, {"action-button", "charge-limit"}, {"action-button"}} {
		if ready, err := setGestaltFeatures(root, set); !ready || err != nil {
			t.Fatal(ready, err)
		}
		e := extra()
		_, charge := e["37NVydb//GP/GrhuTN+exg"]
		if e["cT44WE1EohiwRzhsZ8xEsw"] != uint64(1) || charge != (len(set) == 2) {
			t.Fatalf("%v: %v", set, e)
		}
	}
	if _, err := setGestaltFeatures(root, nil); err != nil {
		t.Fatal(err)
	}
	if e := extra(); e["cT44WE1EohiwRzhsZ8xEsw"] != uint64(0) || len(e) != 2 {
		t.Fatalf("not put back: %v", e)
	}
	if _, err := os.Stat(filepath.Join(root, gestaltOriginals)); !os.IsNotExist(err) {
		t.Error("the record stays")
	}
	if _, err := setGestaltFeatures(root, []string{"model"}); err == nil {
		t.Error("an unknown feature was taken")
	}
}
