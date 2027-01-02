// SPDX-License-Identifier: Apache-2.0

// Package cliconfig is the one writer of ~/.sapfever-cli.json.
//
// The file is shared by sapf-cli, sapf-mcp-server and
// older builds. Typed structs lose every key they do not know, so each writer
// used to drop another writer's keys (the store login dropped default_system
// and cli, config commands dropped the session). This package edits the file
// as an ordered JSON object whose values stay raw: a writer changes only the
// keys it names, everything else is kept byte-for-byte in value and in order.
//
// Writes are atomic (temp file in the same directory, then rename), keep the
// file's mode, follow a symlinked config file, and are skipped when nothing
// changed.
package cliconfig

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Doc is an ordered JSON object with raw values.
type Doc struct {
	keys  []string
	vals  map[string]json.RawMessage
	dirty bool
}

// NewDoc returns an empty object.
func NewDoc() *Doc { return &Doc{vals: map[string]json.RawMessage{}} }

// Parse reads a JSON object, keeping key order and raw values. A duplicate key
// keeps its first position and its last value, as encoding/json does.
func Parse(data []byte) (*Doc, error) {
	d := NewDoc()
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return d, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return nil, errors.New("not a JSON object")
	}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := kt.(string)
		if !ok {
			return nil, errors.New("bad object key")
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		if _, seen := d.vals[key]; !seen {
			d.keys = append(d.keys, key)
		}
		d.vals[key] = raw
	}
	if _, err := dec.Token(); err != nil { // closing brace
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("unexpected data after the JSON object")
	}
	return d, nil
}

// Has reports whether key exists.
func (d *Doc) Has(key string) bool { _, ok := d.vals[key]; return ok }

// Get decodes the value of key into v. It returns false if the key is absent.
func (d *Doc) Get(key string, v interface{}) (bool, error) {
	raw, ok := d.vals[key]
	if !ok {
		return false, nil
	}
	return true, json.Unmarshal(raw, v)
}

// SetRaw stores a raw value. A new key is appended; an existing key keeps its place.
func (d *Doc) SetRaw(key string, raw json.RawMessage) {
	if old, ok := d.vals[key]; ok {
		if bytes.Equal(compact(old), compact(raw)) {
			return // no change, stay clean
		}
	} else {
		d.keys = append(d.keys, key)
	}
	d.vals[key] = raw
	d.dirty = true
}

// Set marshals v and stores it.
func (d *Doc) Set(key string, v interface{}) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	d.SetRaw(key, raw)
	return nil
}

// Delete removes key. Removing an absent key is not a change.
func (d *Doc) Delete(key string) {
	if _, ok := d.vals[key]; !ok {
		return
	}
	delete(d.vals, key)
	for i, k := range d.keys {
		if k == key {
			d.keys = append(d.keys[:i], d.keys[i+1:]...)
			break
		}
	}
	d.dirty = true
}

// Sub returns the object stored under key. An absent or null key gives an
// empty object. The result is a copy: store it back with SetDoc.
func (d *Doc) Sub(key string) (*Doc, error) {
	raw, ok := d.vals[key]
	if !ok || string(bytes.TrimSpace(raw)) == "null" {
		return NewDoc(), nil
	}
	sub, err := Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%q is not an object: %w", key, err)
	}
	return sub, nil
}

// SetDoc stores sub under key if sub was changed.
func (d *Doc) SetDoc(key string, sub *Doc) error {
	if !sub.dirty {
		return nil
	}
	raw, err := sub.marshalValue()
	if err != nil {
		return err
	}
	d.SetRaw(key, raw)
	return nil
}

// Merge sets, in the object stored under key, every key of the object v
// marshals to, and leaves the object's other keys alone. It is how an entry is
// changed without losing keys the caller does not know.
func (d *Doc) Merge(key string, v interface{}) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	fresh, err := Parse(b)
	if err != nil {
		return fmt.Errorf("value for %q is not an object: %w", key, err)
	}
	cur, err := d.Sub(key)
	if err != nil {
		return err
	}
	for _, k := range fresh.keys {
		cur.SetRaw(k, fresh.vals[k])
	}
	if !d.Has(key) {
		cur.dirty = true
	}
	return d.SetDoc(key, cur)
}

// Marshal renders the object with two-space indentation.
func (d *Doc) Marshal() ([]byte, error) {
	raw, err := d.marshalValue()
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

func (d *Doc) marshalValue() ([]byte, error) {
	var buf bytes.Buffer
	if len(d.keys) == 0 {
		return []byte("{}"), nil
	}
	buf.WriteString("{\n")
	for i, k := range d.keys {
		kb, err := json.Marshal(k)
		if err != nil {
			return nil, err
		}
		var val bytes.Buffer
		if err := json.Indent(&val, d.vals[k], "  ", "  "); err != nil {
			return nil, fmt.Errorf("value of %q: %w", k, err)
		}
		buf.WriteString("  ")
		buf.Write(kb)
		buf.WriteString(": ")
		buf.Write(val.Bytes())
		if i < len(d.keys)-1 {
			buf.WriteByte(',')
		}
		buf.WriteByte('\n')
	}
	buf.WriteString("}")
	return buf.Bytes(), nil
}

func compact(raw json.RawMessage) []byte {
	var b bytes.Buffer
	if err := json.Compact(&b, raw); err != nil {
		return raw
	}
	return b.Bytes()
}

// Read loads the file. A missing file is an empty document.
func Read(path string) (*Doc, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return NewDoc(), nil
		}
		return nil, err
	}
	d, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("could not parse %s: %w", path, err)
	}
	return d, nil
}

// NewFileMode is the mode of a config file this package creates. The file
// holds SAP passwords.
const NewFileMode os.FileMode = 0o600

// Update is the only way to change the file: it reads the current file, lets
// fn change the document, and writes the result atomically. If fn changes
// nothing, nothing is written. If fn fails, the file is untouched.
func Update(path string, fn func(top *Doc) error) error {
	target := path
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		target = resolved // write through a symlinked config file
	}
	top, err := Read(target)
	if err != nil {
		return err
	}
	if err := fn(top); err != nil {
		return err
	}
	if !top.dirty {
		return nil
	}
	out, err := top.Marshal()
	if err != nil {
		return err
	}
	return writeAtomic(target, out)
}

func writeAtomic(path string, data []byte) error {
	mode := NewFileMode
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("could not write config file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		cleanup()
		return fmt.Errorf("could not write config file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		cleanup()
		return fmt.Errorf("could not write config file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("could not write config file: %w", err)
	}
	if err := os.Chmod(tmpName, mode); err != nil {
		cleanup()
		return fmt.Errorf("could not write config file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return fmt.Errorf("could not write config file: %w", err)
	}
	return nil
}
