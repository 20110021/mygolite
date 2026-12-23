package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// App extensions of macOS (macos.extensions) are bundles the app builds
// apart, as a share extension built with Xcode, signed with their own
// entitlements: macOS loads an app extension only in the App Sandbox,
// which the app itself need not be in. writeBundle copies each into the
// app's Contents/PlugIns, and codesign signs it before the app, with the
// app's identity and the entitlements it was signed with (appCodesigning).

// embedMacOSExtensions copies the extensions of c's macos.extensions into
// the PlugIns of contents, the bundle's Contents. The identifier in each
// one's Info.plist must start with the app's and a dot, as Apple asks of
// an app extension.
func embedMacOSExtensions(c *Config, contents string) error {
	for i, e := range c.MacOS.Extensions {
		src := c.path(e.Path)
		raw, err := os.ReadFile(filepath.Join(src, "Contents", "Info.plist"))
		if err != nil {
			return fmt.Errorf("macos.extensions[%d]: %s is not a built app extension: %v", i, e.Path, err)
		}
		info, err := readPlist(raw)
		if err != nil {
			return fmt.Errorf("macos.extensions[%d]: %s's Info.plist: %v", i, e.Path, err)
		}
		id, _ := info["CFBundleIdentifier"].(string)
		if _, err := extensionIdentifier(c.Identifier, c.Identifier, id); err != nil {
			return fmt.Errorf("macos.extensions[%d]: %s: %v", i, e.Path, err)
		}
		if err := copyResource(src, filepath.Join(contents, "PlugIns", filepath.Base(src))); err != nil {
			return err
		}
	}
	return nil
}

// parsePlist reads an XML property list whose root is a dictionary, as
// JSON would decode it: maps, slices, strings, float64 and bools.
func parsePlist(data []byte) (map[string]any, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	var value func(start xml.StartElement) (any, error)
	text := func() (string, error) {
		var s strings.Builder
		for {
			tok, err := d.Token()
			if err != nil {
				return "", err
			}
			switch t := tok.(type) {
			case xml.CharData:
				s.Write(t)
			case xml.EndElement:
				return s.String(), nil
			case xml.StartElement:
				return "", fmt.Errorf("unexpected <%s>", t.Name.Local)
			}
		}
	}
	next := func() (xml.Token, error) {
		for {
			tok, err := d.Token()
			if err != nil {
				return nil, err
			}
			switch tok.(type) {
			case xml.StartElement, xml.EndElement:
				return tok, nil
			}
		}
	}
	value = func(start xml.StartElement) (any, error) {
		switch start.Name.Local {
		case "dict":
			m := map[string]any{}
			for {
				tok, err := next()
				if err != nil {
					return nil, err
				}
				if _, ok := tok.(xml.EndElement); ok {
					return m, nil
				}
				k := tok.(xml.StartElement)
				if k.Name.Local != "key" {
					return nil, fmt.Errorf("a dict holds <key>, not <%s>", k.Name.Local)
				}
				key, err := text()
				if err != nil {
					return nil, err
				}
				tok, err = next()
				if err != nil {
					return nil, err
				}
				v, ok := tok.(xml.StartElement)
				if !ok {
					return nil, fmt.Errorf("key %s has no value", key)
				}
				if m[key], err = value(v); err != nil {
					return nil, err
				}
			}
		case "array":
			a := []any{}
			for {
				tok, err := next()
				if err != nil {
					return nil, err
				}
				if _, ok := tok.(xml.EndElement); ok {
					return a, nil
				}
				v, err := value(tok.(xml.StartElement))
				if err != nil {
					return nil, err
				}
				a = append(a, v)
			}
		case "true", "false":
			if _, err := text(); err != nil {
				return nil, err
			}
			return start.Name.Local == "true", nil
		case "integer", "real":
			s, err := text()
			if err != nil {
				return nil, err
			}
			f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
			if err != nil {
				return nil, fmt.Errorf("<%s>%s</%s>: %v", start.Name.Local, s, start.Name.Local, err)
			}
			return f, nil
		case "string", "date", "data":
			return text()
		}
		return nil, fmt.Errorf("unknown property list element <%s>", start.Name.Local)
	}
	for {
		tok, err := next()
		if err != nil {
			return nil, fmt.Errorf("not a property list: %v", err)
		}
		if s, ok := tok.(xml.StartElement); ok && s.Name.Local != "plist" {
			if s.Name.Local != "dict" {
				return nil, fmt.Errorf("the property list holds a <%s>, not a <dict>", s.Name.Local)
			}
			v, err := value(s)
			if err != nil {
				return nil, err
			}
			return v.(map[string]any), nil
		}
	}
}

// readPlist reads a property list whose root is a dictionary: XML in Go,
// which builds off macOS need, and a binary one with plutil, which only
// macOS has.
func readPlist(raw []byte) (map[string]any, error) {
	if !bytes.HasPrefix(raw, []byte("bplist")) {
		return parsePlist(raw)
	}
	js, err := plistToJSON(raw)
	if errors.Is(err, exec.ErrNotFound) {
		return nil, errors.New("reading a binary property list needs macOS: convert it to XML with plutil -convert xml1")
	}
	if err != nil {
		return nil, err
	}
	var d map[string]any
	return d, json.Unmarshal(js, &d)
}

// appCodesigning returns the arguments of each codesign that signs the
// bundle app, in order, the app with the property list entitlements, if
// any. signNestedCode has already signed the code in Contents/Resources and
// Contents/Frameworks from the inside out, so the app is signed without
// --deep: --deep would apply the app's entitlements to that code again.
//
// App extensions are the exception. --deep would sign the extensions in
// Contents/PlugIns with the app's entitlements, or none, in place of their
// own, and macOS does not load an extension without the App Sandbox. So each
// extension is signed with what it holds (--deep), keeping the entitlements
// it was signed with, before the app alone, whose signature seals them.
func appCodesigning(app, identity, entitlements string, production bool) ([][]string, error) {
	plugins, err := bundleItems(app, "PlugIns")
	if err != nil {
		return nil, err
	}
	var calls [][]string
	for _, path := range plugins {
		calls = append(calls, append(nestedCodesignArgs(identity, "", production), "--deep", path))
	}
	return append(calls, codesignArgs(app, identity, entitlements, production, false)), nil
}

// bundleItems returns the paths of what the directory dir of the bundle
// app's Contents holds, sorted, or none without it.
func bundleItems(app, dir string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(app, "Contents", dir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, e := range entries {
		paths = append(paths, filepath.Join(app, "Contents", dir, e.Name()))
	}
	return paths, nil
}

func plistToJSON(raw []byte) ([]byte, error) {
	cmd := exec.Command("plutil", "-convert", "json", "-r", "-o", "-", "-")
	cmd.Stdin = bytes.NewReader(raw)
	out, err := cmd.Output()
	if err == nil {
		return out, nil
	}
	// plutil's JSON takes no dates or data: turn them into strings first.
	s := regexp.MustCompile(`<date>([^<]*)</date>`).ReplaceAll(raw, []byte("<string>$1</string>"))
	s = regexp.MustCompile(`(?s)<data>(.*?)</data>`).ReplaceAllFunc(s, func(m []byte) []byte {
		inner := regexp.MustCompile(`\s+`).ReplaceAll(m[6:len(m)-7], nil)
		return append(append([]byte("<string>"), inner...), "</string>"...)
	})
	cmd = exec.Command("plutil", "-convert", "json", "-o", "-", "-")
	cmd.Stdin = bytes.NewReader(s)
	return cmd.Output()
}

func extensionIdentifier(identifier, appID, id string) (string, error) {
	suffix, ok := strings.CutPrefix(id, identifier+".")
	if !ok || suffix == "" {
		return "", fmt.Errorf("its identifier %q does not start with %s, the app's and a dot", id, identifier+".")
	}
	return appID + "." + suffix, nil
}
