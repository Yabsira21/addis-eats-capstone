package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/addis-eats/addis-eats-capstone/internal/order"
)

const maxJSONBodyBytes = 1 << 20 // 1 MiB

type envelope map[string]any

type pageMeta struct {
	Page       int `json:"page"`
	Limit      int `json:"limit"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
}

func newMeta(page, limit, total int) pageMeta {
	tp := 0
	if total > 0 && limit > 0 {
		tp = (total + limit - 1) / limit
	}
	return pageMeta{
		Page:       page,
		Limit:      limit,
		Total:      total,
		TotalPages: tp,
	}
}

func (app *application) writeJSON(w http.ResponseWriter, status int, data any, headers http.Header) error {
	js, err := json.Marshal(data)
	if err != nil {
		return err
	}
	js = append(js, '\n')
	for k, vals := range headers {
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, err = w.Write(js)
	return err
}

func (app *application) decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var syntaxErr *json.SyntaxError
		var unmarshalErr *json.UnmarshalTypeError
		var maxBytesErr *http.MaxBytesError

		switch {
		case errors.As(err, &syntaxErr):
			return fmt.Errorf("body contains badly-formed JSON at character %d", syntaxErr.Offset)
		case errors.Is(err, io.ErrUnexpectedEOF):
			return errors.New("body contains badly-formed JSON")
		case errors.As(err, &unmarshalErr):
			if unmarshalErr.Field != "" {
				return fmt.Errorf("body contains incorrect JSON type for field %q", unmarshalErr.Field)
			}
			return fmt.Errorf("body contains incorrect JSON type at character %d", unmarshalErr.Offset)
		case errors.Is(err, io.EOF):
			return errors.New("body must not be empty")
		case strings.HasPrefix(err.Error(), "json: unknown field "):
			field := strings.TrimPrefix(err.Error(), "json: unknown field ")
			return fmt.Errorf("body contains unknown key %s", field)
		case errors.As(err, &maxBytesErr):
			return fmt.Errorf("body must not be larger than %d bytes", maxBytesErr.Limit)
		default:
			return err
		}
	}

	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("body must contain only a single JSON value")
	}
	return nil
}

func readPositiveInt(qs url.Values, key string, def int) (int, error) {
	s := strings.TrimSpace(qs.Get(key))
	if s == "" {
		return def, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("query parameter %q must be a positive integer", key)
	}
	return n, nil
}

func readOptionalBool(qs url.Values, key string) (*bool, error) {
	s := strings.TrimSpace(qs.Get(key))
	if s == "" {
		return nil, nil
	}
	b, err := strconv.ParseBool(s)
	if err != nil {
		return nil, fmt.Errorf("query parameter %q must be true or false", key)
	}
	return &b, nil
}

func readOptionalStatus(qs url.Values, key string) (*order.Status, error) {
	s := strings.TrimSpace(qs.Get(key))
	if s == "" {
		return nil, nil
	}
	st := order.Status(s)
	if !st.Valid() {
		return nil, fmt.Errorf("query parameter %q must be a valid order status", key)
	}
	return &st, nil
}
