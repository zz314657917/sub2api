// The wrapper only opens SQLite before BEpusdt starts. A normal restart can
// verify existing state, but cannot mint credentials or initialize a database.
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/usdtgate"
	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

var invalid = errors.New("restore the original USDT database, credentials and site key together")

func secret() string { var raw [32]byte; rand.Read(raw[:]); return hex.EncodeToString(raw[:]) }

func provision(dir, secretPath, site string, initialize bool) error {
	if len(site) != 64 {
		return invalid
	}
	if _, err := hex.DecodeString(site); err != nil {
		return invalid
	}
	dbpath := filepath.Join(dir, "sqlite.db")
	if initialize {
		// Never adopt even an empty SQLite file; the only supported bootstrap is
		// an unused pair of dedicated volumes. Partial initialization fails closed.
		for _, d := range []string{dir, filepath.Dir(secretPath)} {
			entries, err := os.ReadDir(d)
			if err != nil || len(entries) != 0 {
				return invalid
			}
		}
		c := usdtgate.Credentials{Username: secret(), Password: secret(), Secure: "/" + secret(), Token: secret()}
		hash, err := bcrypt.GenerateFromPassword([]byte(c.Password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		raw, _ := json.Marshal(c)
		tmp, err := os.CreateTemp(dir, ".seed-")
		if err != nil {
			return err
		}
		tmp.Close()
		defer os.Remove(tmp.Name())
		if err = seed(tmp.Name(), map[string]string{"admin_username": c.Username, "admin_password": string(hash), "admin_secure": c.Secure, "admin_secret": secret(), "api_auth_token": c.Token, "system_install_lock": "1", "sub2api_managed_v1": site}); err != nil {
			return err
		}
		f, err := os.OpenFile(secretPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		if _, err = f.Write(raw); err == nil {
			err = f.Sync()
		}
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			return invalid
		}
		// Publish an already committed database without replacing any old file.
		if err = os.Link(tmp.Name(), dbpath); err != nil {
			return err
		}
	}
	c, err := usdtgate.ReadCredentials(secretPath)
	if err != nil {
		return invalid
	}
	info, err := os.Lstat(dbpath)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return invalid
	}
	db, err := sql.Open("sqlite", filepath.ToSlash(dbpath)+"?mode=rw")
	if err != nil {
		return err
	}
	defer db.Close()
	var check string
	if db.QueryRow("PRAGMA quick_check").Scan(&check) != nil || check != "ok" {
		return invalid
	}
	for k, want := range map[string]string{"admin_username": c.Username, "admin_secure": c.Secure, "api_auth_token": c.Token, "system_install_lock": "1", "sub2api_managed_v1": site} {
		var got string
		if db.QueryRow("SELECT v FROM bep_conf WHERE k=?", k).Scan(&got) != nil || got != want {
			return invalid
		}
	}
	var password, signer string
	if db.QueryRow("SELECT v FROM bep_conf WHERE k='admin_password'").Scan(&password) != nil || bcrypt.CompareHashAndPassword([]byte(password), []byte(c.Password)) != nil {
		return invalid
	}
	if db.QueryRow("SELECT v FROM bep_conf WHERE k='admin_secret'").Scan(&signer) != nil || len(signer) != 64 {
		return invalid
	}
	return nil
}

func seed(path string, conf map[string]string) error {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`CREATE TABLE bep_conf (k varchar(32) NOT NULL PRIMARY KEY, v varchar(512) NOT NULL)`); err != nil {
		return err
	}
	for k, v := range conf {
		if _, err = tx.Exec(`INSERT INTO bep_conf(k,v) VALUES(?,?)`, k, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "proxy" {
		serveCashier()
		os.Exit(1)
	}
	if len(os.Args) != 2 || (os.Args[1] != "init" && os.Args[1] != "start" && os.Args[1] != "check") {
		os.Exit(2)
	}
	site := strings.TrimSpace(os.Getenv("USDT_SITE_BINDING"))
	if len(site) != sha256.Size*2 || provision("/var/lib/bepusdt", usdtgate.SecretPath, site, os.Args[1] == "init") != nil {
		fmt.Fprintln(os.Stderr, invalid)
		os.Exit(1)
	}
}
