package server

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"testing"
)

func sampleArray(dtype, shape string, body []byte) []byte {
	data := []byte("\x93NUMPY\x01\x00\x00\x00")
	header := []byte(fmt.Sprintf("{'descr': '%s', 'fortran_order': False, 'shape': (%s), }", dtype, shape))
	header = append(header, bytes.Repeat([]byte{' '}, 63-(10+len(header))%64)...)
	header = append(header, '\n')
	binary.LittleEndian.PutUint16(data[8:], uint16(len(header)))
	return append(append(data, header...), body...)
}
func sampleNPZ(t *testing.T, arr []byte, names ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, name := range names {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write(arr); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func TestNumpyArchive(t *testing.T) {
	valid := sampleArray("<f8", "2, 3", make([]byte, 48))
	test := func(name string, raw []byte, want bool) {
		t.Helper()
		if numpyArchive(bytes.NewReader(raw), int64(len(raw))) != want {
			t.Errorf("wrong handling: %s", name)
		}
	}
	test("arrays", sampleNPZ(t, valid, "factor.npy", "second.npy"), true)
	test("scalar", sampleNPZ(t, sampleArray("<i8", "", make([]byte, 8)), "scalar.npy"), true)
	test("date", sampleNPZ(t, sampleArray("<M8[ns]", "1,", make([]byte, 8)), "date.npy"), true)
	for _, name := range []string{"../foo.npy", "a/b.npy", "folder\\foo.npy", "foo.txt", "x.zip", ".secret.npy"} {
		test(name, sampleNPZ(t, valid, name), false)
	}
	test("duplicate", sampleNPZ(t, valid, "a.npy", "A.npy"), false)
	test("object", sampleNPZ(t, sampleArray("|O8", "1,", make([]byte, 8)), "object.npy"), false)
	test("shape", sampleNPZ(t, sampleArray("<i8", "123456789, 123456789", make([]byte, 8)), "huge.npy"), false)
	test("text", sampleNPZ(t, []byte("hello"), "arr.npy"), false)
	test("empty", sampleNPZ(t, nil), false)
	broken := sampleNPZ(t, valid, "arr.npy")
	broken[42] ^= 255
	test("corrupt", broken, false)
	test("truncated", broken[:len(broken)-5], false)
}

func TestSwarmNPZTransfer(t *testing.T) {
	// Created by NumPy 2.3.5 with savez and savez_compressed on a 2x2 float64 matrix.
	samples := []string{"UEsDBC0AAAAAAAAAIQCmXPF0//////////8LABQAZmFjdG9ycy5ucHkBABAAoAAAAAAAAACgAAAAAAAAAJNOVU1QWQEAdgB7J2Rlc2NyJzogJzxmOCcsICdmb3J0cmFuX29yZGVyJzogRmFsc2UsICdzaGFwZSc6ICgyLCAyKSwgfSAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAKZmZmZmZm1j/hehSuR+HaP5qZmZmZmeE/H4XrUbge5T9QSwECLQMtAAAAAAAAACEAplzxdKAAAACgAAAACwAAAAAAAAAAAAAAgAEAAAAAZmFjdG9ycy5ucHlQSwUGAAAAAAEAAQA5AAAA3QAAAAAA", "UEsDBC0AAAAIAAAAIQCmXPF0//////////8LABQAZmFjdG9ycy5ucHkBABAAoAAAAAAAAABiAAAAAAAAAJvsF+obEMnIUMZQrZ6SWpxcpG6loG6TZqGuo6Cell9UUpSYF59flJIKEndLzClOBYoXZyQWpAL5GkY6CkaaOgq1CmQDrjQwuGb/sEpknfvDW/azZoLAQ3v51teBO+Se2gMAUEsBAi0DLQAAAAgAAAAhAKZc8XRiAAAAoAAAAAsAAAAAAAAAAAAAAIABAAAAAGZhY3RvcnMubnB5UEsFBgAAAAABAAEAOQAAAJ8AAAAAAA=="}
	e := newEnv(t)
	u := e.human("owner")
	g := u.group("research")
	a := e.agent(u, "researcher", g)
	sender := runToken(t, e, a, g, "project")
	upload := func(name string, raw []byte, expected int) obj {
		begin := sender.ok("POST", "/groups/"+g+"/file-uploads", obj{"name": name, "size": len(raw), "sha256": fileHash(raw)})
		return sender.chunk(begin["uploadId"].(string), 0, raw, fileHash(raw), expected)
	}
	for i, encoded := range samples {
		raw, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			t.Fatal(err)
		}
		upload("generic.zip", raw, 400)
		result := upload(fmt.Sprintf("panel-%d.npz", i), raw, 200)
		fid := result["fileId"].(string)
		sender.send(g, obj{"files": []string{fid}, "ignoreNew": true})
		var mt string
		if err = e.s.db.R.QueryRow("SELECT mime FROM files WHERE id=?", fid).Scan(&mt); err != nil || mt != npzMime || inlineMime[mt] {
			t.Fatal("file not stored as attachment", mt, err)
		}
	}
	upload("fake.npz", sampleNPZ(t, []byte("hello"), "foo.npy"), 400)
	upload("fake-text.npz", []byte("not an archive"), 400)
}
