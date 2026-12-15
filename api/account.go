package api

import (
	"encoding/json"
	"io/ioutil"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/viper"
)

const (
	accountsURLBase = "accounts.spotify.com/"
)

// The Tokens struct describes a combination of the items returned from Spotify's API Authorization process as well as Baton-created fields to store in your config directory 
type Tokens struct {
	AccessToken    string        `json:"access_token"`
	TokenType      string        `json:"token_type"`
	ExpiresIn      time.Duration `json:"expires_in"`
	ExpirationDate time.Time     `json:"expiration_date"`
	ClientID       string        `json:"client_id"`
	ClientSecret   string        `json:"client_secret"`
	RefreshToken   string        `json:"refresh_token"`
	Scope          string        `json:"scope"`
}

// GetAuthorizationURL builds an Authorization URL for the user to navigate to from their ClientID
func GetAuthorizationURL(id string) string {
	v := url.Values{}
	v.Set("client_id", id)
	v.Set("response_type", "code")
	v.Set("redirect_uri", "http://127.0.0.1:15298/callback")
	v.Set("scope", "playlist-read-private user-top-read user-library-read user-library-modify user-read-currently-playing user-read-recently-played user-modify-playback-state user-read-playback-state user-follow-read playlist-read-collaborative")

	r := buildRequest("GET", accountsURLBase+"authorize", v, nil)
	return r.URL.String()
}

// AuthorizeWithCode completes the Authorization process and stores your refresh and current access tokens in the config directory for Baton
func AuthorizeWithCode(id, secret, code string) {
	var t Tokens
	v := url.Values{}
	v.Set("grant_type", "authorization_code")
	v.Set("code", code)
	v.Set("redirect_uri", "http://127.0.0.1:15298/callback")

	r := buildRequest("POST", accountsURLBase+"api/token", v, nil)
	r.Header.Add("Content-Type", "application/x-www-form-urlencoded")
	r.SetBasicAuth(id, secret)

	err := makeRequest(r, &t)

	if err != nil {
		log.Fatal(err)
	}

	t.ExpirationDate = time.Now().Add((t.ExpiresIn - 30) * time.Second)
	t.ClientID = id
	t.ClientSecret = secret

	writeTokensToConfig(t)
}

func getAccessToken() string {
	var t Tokens

	rt := viper.GetString("refresh_token")
	id := viper.GetString("client_id")
	secret := viper.GetString("client_secret")
	expiration := viper.GetTime("expiration_date")

	if rt == "" {
		log.Fatal("No valid token found, please run `baton auth` to authenticate")
	}

	if expiration.Before(time.Now()) {
		v := url.Values{}
		v.Set("grant_type", "refresh_token")
		v.Set("refresh_token", rt)

		r := buildRequest("POST", accountsURLBase+"api/token", v, nil)
		r.Header.Add("Content-Type", "application/x-www-form-urlencoded")
		r.SetBasicAuth(id, secret)

		err := makeRequest(r, &t)

		if err != nil {
			log.Fatal(err)
		}

		t.ExpirationDate = time.Now().Add((t.ExpiresIn - 30) * time.Second)
		t.ClientID = id
		t.ClientSecret = secret
		t.RefreshToken = rt

		writeTokensToConfig(t)

		return t.AccessToken
	}

	return viper.GetString("access_token")
}

func writeTokensToConfig(t Tokens) {
	ts, err := json.Marshal(t)
	if err != nil {
		log.Fatal(err)
	}

	err = writeFileAtomic(viper.ConfigFileUsed(), ts)

	if err != nil {
		log.Fatal(err)
	}
}

// Writes the config via a temp file + rename so concurrent baton processes
// can't corrupt it. ioutil.WriteFile is an open(O_TRUNC) followed by one
// write at offset 0; when two processes refresh a token at the same time
// (e.g. a status bar polling `baton status` while a token is expired) and
// the shorter JSON lands last, the longer write's tail bytes survive past
// the end of the file, and every later run dies parsing the config with
// "invalid character '}' after top-level value". rename(2) is atomic, so
// the file on disk is always a complete parseable document.
func writeFileAtomic(path string, data []byte) error {
	tmp, err := ioutil.TempFile(filepath.Dir(path), filepath.Base(path)+".tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op once rename has consumed the file

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// TempFile creates 0600; ioutil.WriteFile(0666) leaves 0644 under umask 022
	if err := os.Chmod(tmpName, 0644); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
