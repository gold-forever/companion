package install

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// versionKeys are the Info.plist entries Finder and Get Info show the app's version from.
var versionKeys = []string{"CFBundleShortVersionString", "CFBundleVersion"}

// appAround is the macOS app exe is the program of, if it is one.
func appAround(exe string) (string, bool) {
	contents := filepath.Dir(filepath.Dir(exe))
	app := filepath.Dir(contents)
	ok := filepath.Base(filepath.Dir(exe)) == "MacOS" && filepath.Base(contents) == "Contents" && filepath.Ext(app) == ".app"
	return app, ok
}

// VersionedInfo is the Info.plist of the macOS app around exe with its versions set to version, written
// as the Makefile writes them (without the tag's "v"), and the path it belongs at. It changes nothing on
// disk, so an update can have it ready before it replaces the binary. A binary outside an app gives "".
func VersionedInfo(exe, version string) (string, []byte, error) {
	app, ok := appAround(exe)
	if !ok {
		return "", nil, nil
	}
	path := filepath.Join(app, "Contents", "Info.plist")
	plist, err := os.ReadFile(path)
	if err != nil {
		return "", nil, err
	}
	if !bytes.Contains(plist, []byte("</dict>")) {
		return "", nil, fmt.Errorf("%s is not an XML property list", path)
	}
	var short strings.Builder
	if err := xml.EscapeText(&short, []byte(strings.TrimPrefix(version, "v"))); err != nil {
		return "", nil, err
	}
	for _, key := range versionKeys {
		plist = withEntry(plist, key, short.String())
	}
	return path, plist, nil
}

// withEntry sets key's string in plist, adding it at the end of the top dict where it is missing.
func withEntry(plist []byte, key, value string) []byte {
	entry := "<key>" + key + "</key><string>" + value + "</string>"
	existing := regexp.MustCompile(`<key>` + key + `</key>\s*<string>[^<]*</string>`)
	if loc := existing.FindIndex(plist); loc != nil {
		return slices.Concat(plist[:loc[0]], []byte(entry), plist[loc[1]:])
	}
	end := bytes.LastIndex(plist, []byte("</dict>"))
	return slices.Concat(plist[:end], []byte(entry+"\n"), plist[end:])
}
