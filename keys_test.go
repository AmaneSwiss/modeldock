package main

import (
	"bytes"
	"encoding/hex"
	"io"
	"log"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStartupKeys(t *testing.T) {
	for _, tc := range []struct{ name, admin, api string }{
		{"both missing", "", ""},
		{"admin missing", " ", "configured-client"},
		{"api missing", "configured-admin", ""},
		{"both provided", "configured-admin", "configured-client"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			s := testServer(t)
			s.admin, s.key = tc.admin, tc.api
			if err := s.initKeys(log.New(&buf, "", 0)); err != nil {
				t.Fatal(err)
			}
			if s.admin == s.key {
				t.Fatal("identical keys")
			}
			check := func(name, configured, actual string) {
				t.Helper()
				if strings.TrimSpace(configured) != "" {
					if actual != configured || strings.Contains(buf.String(), actual) || strings.Contains(buf.String(), name) {
						t.Fatal("configured key changed or was logged")
					}
					return
				}
				b, err := hex.DecodeString(actual)
				if err != nil || len(b) != 32 || strings.Count(buf.String(), name+"="+actual+"\n") != 1 {
					t.Fatal("expected one generated 256-bit key in log")
				}
			}
			check("MODELDOCK_ADMIN_KEY", tc.admin, s.admin)
			check("MODELDOCK_API_KEY", tc.api, s.key)
			if buf.Len() == 0 && tc.name != "both provided" {
				t.Fatal("missing startup log")
			}
			if buf.Len() != 0 && tc.name == "both provided" {
				t.Fatal("unexpected key log")
			}
			if call(s, "/v1/models", "", s.key).Code != 200 || call(s, "/manage/state", "", s.key).Code != 401 {
				t.Fatal("incorrect API permissions")
			}
			r := httptest.NewRequest("GET", "http://localhost/manage/state", nil)
			w := httptest.NewRecorder()
			s.handler().ServeHTTP(w, r)
			if w.Code != 401 {
				t.Fatal("local access did not require a key")
			}
			if call(s, "/manage/state", "", s.admin).Code != 200 {
				t.Fatal("admin key invalid")
			}
		})
	}
}

func TestStartupKeyRotation(t *testing.T) {
	logger := log.New(io.Discard, "", 0)
	first, second := new(server), new(server)
	if first.initKeys(logger) != nil || second.initKeys(logger) != nil || first.admin == second.admin || first.key == second.key {
		t.Fatal("generated keys should change on restart")
	}
	duplicate := &server{admin: "same", key: "same"}
	if duplicate.initKeys(logger) == nil {
		t.Fatal("identical configured keys accepted")
	}
}
