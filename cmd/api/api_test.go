package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/addis-eats/addis-eats-capstone/internal/config"
)

func newTestApp(t *testing.T) (*application, http.Handler) {
	t.Helper()
	cfg := config.Config{
		Port:            8080,
		Env:             "development",
		Version:         "1.0.0",
		JWTSecret:       "test-secret-key-at-least-32-chars-long",
		AllowedOrigins:  []string{"http://localhost:3000"},
		RateLimitRPS:    1000,
		RateLimitBurst:  1000,
		LoginRatePerMin: 1000,
		SeedPassword:    "test-pass-123",
		UploadDir:       t.TempDir(),
		MaxUploadBytes:  5 << 20,
		Workers:         4,
		QueueSize:       50,
	}
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	app, err := newApplication(cfg, logger)
	if err != nil {
		t.Fatalf("newApplication: %v", err)
	}
	t.Cleanup(func() {
		_ = app.pool.Shutdown(t.Context())
	})
	return app, app.routes()
}

func doJSON(t *testing.T, h http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func loginAs(t *testing.T, h http.Handler, phone string) (access, refresh string) {
	t.Helper()
	rr := doJSON(t, h, http.MethodPost, "/v1/auth/login", "", map[string]string{
		"phone":    phone,
		"password": "test-pass-123",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("login(%s) status = %d, body = %s", phone, rr.Code, rr.Body.String())
	}
	var env struct {
		Data struct {
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	return env.Data.AccessToken, env.Data.RefreshToken
}

func TestHealthAndMetrics(t *testing.T) {
	_, h := newTestApp(t)
	rr := doJSON(t, h, http.MethodGet, "/v1/healthcheck", "", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("healthcheck = %d", rr.Code)
	}
	rr2 := doJSON(t, h, http.MethodGet, "/v1/metrics", "", nil)
	if rr2.Code != http.StatusOK {
		t.Fatalf("metrics = %d", rr2.Code)
	}
}

func TestAuthRefreshRotationAndReuseRejection(t *testing.T) {
	_, h := newTestApp(t)
	_, rt1 := loginAs(t, h, "0911223344")

	rr := doJSON(t, h, http.MethodPost, "/v1/auth/refresh", "", map[string]string{
		"refresh_token": rt1,
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("first refresh = %d, want 200", rr.Code)
	}

	// Reusing rotated token must fail with 401.
	rr2 := doJSON(t, h, http.MethodPost, "/v1/auth/refresh", "", map[string]string{
		"refresh_token": rt1,
	})
	if rr2.Code != http.StatusUnauthorized {
		t.Fatalf("reused refresh = %d, want 401", rr2.Code)
	}
}

func TestOrderContractBOLAAndTransitions(t *testing.T) {
	_, h := newTestApp(t)
	almazTok, _ := loginAs(t, h, "0911223344")
	abebeTok, _ := loginAs(t, h, "0922334455")
	kategnaTok, _ := loginAs(t, h, "0944556677")

	// Unknown field -> 400
	rrBad := doJSON(t, h, http.MethodPost, "/v1/orders", almazTok, map[string]any{
		"area":         "Bole",
		"total_santim": 1,
		"items":        []map[string]any{{"dish_id": "d-kategna-1", "quantity": 1}},
	})
	if rrBad.Code != http.StatusBadRequest {
		t.Fatalf("unknown field = %d, want 400", rrBad.Code)
	}

	// Restaurant trying to place order -> 403
	rrRole := doJSON(t, h, http.MethodPost, "/v1/orders", kategnaTok, map[string]any{
		"area":  "Bole",
		"items": []map[string]any{{"dish_id": "d-kategna-1", "quantity": 1}},
	})
	if rrRole.Code != http.StatusForbidden {
		t.Fatalf("restaurant create order = %d, want 403", rrRole.Code)
	}

	// Customer places valid order -> 201 + Location
	rrCreate := doJSON(t, h, http.MethodPost, "/v1/orders", almazTok, map[string]any{
		"area":  "Bole",
		"items": []map[string]any{{"dish_id": "d-kategna-1", "quantity": 2}},
	})
	if rrCreate.Code != http.StatusCreated {
		t.Fatalf("create order = %d, body = %s", rrCreate.Code, rrCreate.Body.String())
	}
	if rrCreate.Header().Get("Location") == "" {
		t.Fatal("missing Location header on 201")
	}

	var created struct {
		Data struct {
			ID          string `json:"id"`
			TotalSantim int    `json:"total_santim"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rrCreate.Body.Bytes(), &created)
	if created.Data.TotalSantim == 0 {
		t.Fatal("expected non-zero server-computed total_santim")
	}

	// Cross-user read (Abebe reading Almaz's order) -> 404 (not 403)
	rrBOLA := doJSON(t, h, http.MethodGet, "/v1/orders/"+created.Data.ID, abebeTok, nil)
	if rrBOLA.Code != http.StatusNotFound {
		t.Fatalf("cross-user GET = %d, want 404", rrBOLA.Code)
	}

	// Illegal transition (customer setting delivered) -> 422
	rrIllegal := doJSON(t, h, http.MethodPatch, "/v1/orders/"+created.Data.ID, almazTok, map[string]string{
		"status": "delivered",
	})
	if rrIllegal.Code != http.StatusUnprocessableEntity {
		t.Fatalf("illegal transition = %d, want 422", rrIllegal.Code)
	}

	// Valid transition (customer cancelling pending) -> 200
	rrCancel := doJSON(t, h, http.MethodPatch, "/v1/orders/"+created.Data.ID, almazTok, map[string]string{
		"status": "cancelled",
	})
	if rrCancel.Code != http.StatusOK {
		t.Fatalf("valid cancel = %d, want 200", rrCancel.Code)
	}

	// Complaint triage on own order -> 201
	rrComp := doJSON(t, h, http.MethodPost, "/v1/complaints", almazTok, map[string]string{
		"order_id": created.Data.ID,
		"text":     "The delivery arrived very late",
	})
	if rrComp.Code != http.StatusCreated {
		t.Fatalf("create complaint = %d, want 201", rrComp.Code)
	}
}

func TestDishImageUploadAndServe(t *testing.T) {
	_, h := newTestApp(t)
	kategnaTok, _ := loginAs(t, h, "0944556677")

	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("image", "dish.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write(pngBuf.Bytes())
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/v1/dishes/d-kategna-1/image", &body)
	req.Header.Set("Authorization", "Bearer "+kategnaTok)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("upload image = %d, body = %s", rr.Code, rr.Body.String())
	}

	rrGet := doJSON(t, h, http.MethodGet, "/v1/dishes/d-kategna-1/image", "", nil)
	if rrGet.Code != http.StatusOK {
		t.Fatalf("get image = %d", rrGet.Code)
	}
	if rrGet.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("content-type = %q, want image/png", rrGet.Header().Get("Content-Type"))
	}
}

func TestConcurrentReadsRaceSafe(t *testing.T) {
	_, h := newTestApp(t)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rr := doJSON(t, h, http.MethodGet, "/v1/dishes", "", nil)
			if rr.Code != http.StatusOK {
				t.Errorf("concurrent GET /v1/dishes = %d", rr.Code)
			}
		}()
	}
	wg.Wait()
}

func TestScopedOrderListThreeRoles(t *testing.T) {
	_, h := newTestApp(t)
	almazTok, _ := loginAs(t, h, "0911223344")   // customer: sees o-demo-1 (total 1)
	kategnaTok, _ := loginAs(t, h, "0944556677") // restaurant: sees o-demo-1 + o-demo-2 (total 2)
	dawitTok, _ := loginAs(t, h, "0933445566")   // courier: sees o-demo-2 (total 1)
	abebeTok, _ := loginAs(t, h, "0922334455")   // customer: sees o-demo-2 (total 1)

	cases := []struct {
		name      string
		token     string
		wantTotal int
		wantID    string
	}{
		{"customer_almaz", almazTok, 1, "o-demo-1"},
		{"restaurant_kategna", kategnaTok, 2, "o-demo-1"},
		{"courier_dawit", dawitTok, 1, "o-demo-2"},
		{"customer_abebe", abebeTok, 1, "o-demo-2"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rr := doJSON(t, h, http.MethodGet, "/v1/orders", tc.token, nil)
			if rr.Code != http.StatusOK {
				t.Fatalf("GET /v1/orders = %d", rr.Code)
			}
			var env struct {
				Data []struct {
					ID string `json:"id"`
				} `json:"data"`
				Meta struct {
					Total int `json:"total"`
				} `json:"meta"`
			}
			if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
				t.Fatal(err)
			}
			if env.Meta.Total != tc.wantTotal {
				t.Fatalf("meta.total = %d, want %d", env.Meta.Total, tc.wantTotal)
			}
			if len(env.Data) == 0 || env.Data[0].ID != tc.wantID {
				t.Fatalf("first order = %+v, want ID %s", env.Data, tc.wantID)
			}
		})
	}
}

func TestIllegalTransitionMessageNamesBothStates(t *testing.T) {
	_, h := newTestApp(t)
	dawitTok, _ := loginAs(t, h, "0933445566")

	// o-demo-2 is in "preparing"; courier trying to move preparing -> delivered (skipping on_the_way) must 422.
	rr := doJSON(t, h, http.MethodPatch, "/v1/orders/o-demo-2", dawitTok, map[string]string{
		"status": "delivered",
	})
	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rr.Code)
	}
	var env struct {
		Error struct {
			Fields map[string]string `json:"fields"`
		} `json:"error"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &env)
	msg := env.Error.Fields["status"]
	if !strings.Contains(msg, "preparing") || !strings.Contains(msg, "delivered") {
		t.Fatalf("error.fields.status = %q, expected both 'preparing' and 'delivered'", msg)
	}
}
