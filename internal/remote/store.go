package remote

import (
	"database/sql"
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

func protect(data []byte, seal bool) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("empty key")
	}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out windows.DataBlob
	var err error
	if seal {
		err = windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}

func OpenStore(path string) (*sql.DB, error) {
	d, e := sql.Open("sqlite", path)
	if e != nil {
		return nil, e
	}
	d.SetMaxOpenConns(1)
	_, e = d.Exec(`PRAGMA busy_timeout=3000;
 CREATE TABLE IF NOT EXISTS keys(kid TEXT PRIMARY KEY,secret BLOB,expires INTEGER,kind TEXT);
 CREATE TABLE IF NOT EXISTS seen(nonce TEXT PRIMARY KEY,expires INTEGER);
 CREATE TABLE IF NOT EXISTS audit(at INTEGER,action TEXT,ok INTEGER);`)
	if e != nil {
		d.Close()
		return nil, e
	}
	return d, nil
}
