package dotclone

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"net/url"
	"strconv"
	"time"
)

// Object is one JSON object from the API, as the API reference shows it.
// The getters return the zero value when a field is missing or has another type.
type Object map[string]any

// String returns a text field (numbers are formatted).
func (o Object) String(key string) string {
	switch v := o[key].(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	case nil:
		return ""
	default:
		return fmt.Sprint(v)
	}
}

// Int returns a whole-number field.
func (o Object) Int(key string) int64 {
	switch v := o[key].(type) {
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return n
		}
		f, _ := v.Float64()
		return int64(f)
	case string:
		n, _ := strconv.ParseInt(v, 10, 64)
		return n
	}
	return 0
}

// Float returns a number field.
func (o Object) Float(key string) float64 {
	switch v := o[key].(type) {
	case json.Number:
		f, _ := v.Float64()
		return f
	case string:
		f, _ := strconv.ParseFloat(v, 64)
		return f
	}
	return 0
}

// Bool returns a true/false field.
func (o Object) Bool(key string) bool {
	b, _ := o[key].(bool)
	return b
}

// Object returns a nested object.
func (o Object) Object(key string) Object {
	if m, ok := o[key].(map[string]any); ok {
		return Object(m)
	}
	return nil
}

// List returns a list of objects (for example "results").
func (o Object) List(key string) []Object {
	raw, ok := o[key].([]any)
	if !ok {
		return nil
	}
	out := make([]Object, 0, len(raw))
	for _, x := range raw {
		if m, ok := x.(map[string]any); ok {
			out = append(out, Object(m))
		}
	}
	return out
}

// Decode copies the object into your own struct (with json tags).
func (o Object) Decode(v any) error {
	data, err := json.Marshal(o)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// Params are extra or optional fields, sent with the API's own names
// (see the API reference). Nil values are left out.
type Params map[string]any

func decodeObject(data []byte) (Object, error) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return Object{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return Object{"body": string(data)}, nil
	}
	switch x := v.(type) {
	case map[string]any:
		return Object(x), nil
	default:
		return Object{"data": x}, nil
	}
}

// merge turns a params struct into a JSON object and adds the extras.
// Nil extras are dropped; time.Time values become ISO 8601.
func merge(base any, extra Params) (map[string]any, error) {
	out := map[string]any{}
	if base != nil {
		data, err := json.Marshal(base)
		if err != nil {
			return nil, fmt.Errorf("dotclone: encode request: %w", err)
		}
		if err := json.Unmarshal(data, &out); err != nil {
			return nil, fmt.Errorf("dotclone: encode request: %w", err)
		}
	}
	for k, v := range extra {
		if v == nil {
			continue
		}
		if t, ok := v.(time.Time); ok {
			v = t.Format(time.RFC3339)
		}
		out[k] = v
	}
	return out, nil
}

// query builds URL parameters; empty strings and nil values are left out.
func query(p Params) url.Values {
	q := url.Values{}
	for k, v := range p {
		switch x := v.(type) {
		case nil:
		case string:
			if x != "" {
				q.Set(k, x)
			}
		case bool:
			q.Set(k, strconv.FormatBool(x))
		case int:
			if x != 0 {
				q.Set(k, strconv.Itoa(x))
			}
		case time.Time:
			q.Set(k, x.Format(time.RFC3339))
		default:
			q.Set(k, fmt.Sprint(x))
		}
	}
	return q
}

// paginate walks every page of a paged list.
func paginate(ctx context.Context, itemsKey string, pageSize int, fetch func(ctx context.Context, page int) (Object, error)) iter.Seq2[Object, error] {
	return func(yield func(Object, error) bool) {
		for page := 1; ; page++ {
			data, err := fetch(ctx, page)
			if err != nil {
				yield(nil, err)
				return
			}
			items := data.List(itemsKey)
			for _, item := range items {
				if !yield(item, nil) {
					return
				}
			}
			if len(items) == 0 {
				return
			}
			if _, ok := data["total_pages"]; ok {
				if int64(page) >= data.Int("total_pages") {
					return
				}
			} else if len(items) < pageSize {
				return
			}
		}
	}
}
