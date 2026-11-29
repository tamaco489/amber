package purchase

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"
)

func TestHandle(t *testing.T) {
	tests := map[string]struct {
		body       string
		wantStatus int
		wantSleeps []time.Duration
		wantBody   map[string]any // purchase_id を除いて比べる
	}{
		"空の JSON なら、処理の時間だけ待ってから購入の ID と版を返す": {
			body:       `{}`,
			wantStatus: http.StatusOK,
			wantSleeps: []time.Duration{45 * time.Second},
			wantBody:   map[string]any{"version": "v10"},
		},
		"知らない項目があっても、受け付ける": {
			body:       `{"item":"TSHIRT-BLK-M"}`,
			wantStatus: http.StatusOK,
			wantSleeps: []time.Duration{45 * time.Second},
			wantBody:   map[string]any{"version": "v10"},
		},
		"本文が JSON でなければ、待たずに 400 を返す": {
			body:       `not json`,
			wantStatus: http.StatusBadRequest,
			wantBody:   map[string]any{"error": "body must be a JSON object", "version": "v10"},
		},
		"本文が JSON の配列なら、待たずに 400 を返す": {
			body:       `[]`,
			wantStatus: http.StatusBadRequest,
			wantBody:   map[string]any{"error": "body must be a JSON object", "version": "v10"},
		},
		"本文が空なら、待たずに 400 を返す": {
			body:       ``,
			wantStatus: http.StatusBadRequest,
			wantBody:   map[string]any{"error": "body must be a JSON object", "version": "v10"},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			fake := &fakeSleep{}
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/purchases", strings.NewReader(tt.body))
			Handle("v10", fake.sleep).ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if !slices.Equal(fake.calls, tt.wantSleeps) {
				t.Errorf("sleep calls = %v, want %v", fake.calls, tt.wantSleeps)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", ct)
			}

			var got map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("body is not JSON: %v: %q", err, rec.Body.String())
			}
			for k, v := range tt.wantBody {
				if got[k] != v {
					t.Errorf("%s = %v, want %v", k, got[k], v)
				}
			}
			if tt.wantStatus != http.StatusOK {
				return
			}
			id, _ := got["purchase_id"].(string)
			if _, err := uuid.Parse(id); err != nil {
				t.Errorf("purchase_id = %v, want a UUID: %v", got["purchase_id"], err)
			}
		})
	}
}
