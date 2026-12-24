// Package prom asks a Prometheus server the questions that the recorder has: what
// time it is, which rules and metrics it has, which version it is, what the
// answer to a query with one number is, and to save a snapshot. It exists so
// that every question is asked the same way and every bad reply is an error that
// names the question. If it were wrong, an empty or broken reply could be stored
// in a recording as an answer, or a run could get wrong times.
package prom

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Client asks one Prometheus server. It sets no time limit of its own: the
// context of each question does.
type Client struct {
	url  string
	http *http.Client
}

// New gives a client for the server at url, such as "http://127.0.0.1:30090".
func New(url string) Client {
	// A new connection for every question. On a connection that is used again,
	// net/http asks a second time when no reply comes, and does not say so.
	transport := &http.Transport{DisableKeepAlives: true}
	return Client{url: url, http: &http.Client{Transport: transport}}
}

// Time gives the time by the clock of the server, to the millisecond.
func (c Client) Time(ctx context.Context) (time.Time, error) {
	var seconds float64
	_, err := c.ask(ctx, http.MethodGet, "/api/v1/query?query=time()", func(reply []byte) error {
		var data struct {
			Result []any `json:"result"` // of a scalar: [seconds since 1970, "value"]
		}
		if err := read(reply, &data); err != nil {
			return err
		}
		if len(data.Result) == 2 {
			var ok bool
			if seconds, ok = data.Result[0].(float64); ok {
				return nil
			}
		}
		return fmt.Errorf("no time in the result %v", data.Result)
	})
	if err != nil {
		return time.Time{}, err
	}
	return time.UnixMilli(int64(math.Round(seconds * 1000))).UTC(), nil
}

// Rules gives the whole reply about the rules that the server runs, byte for
// byte, because the recording stores it. What is in it is not checked here.
func (c Client) Rules(ctx context.Context) ([]byte, error) {
	return c.ask(ctx, http.MethodGet, "/api/v1/rules", nil)
}

// Metadata gives the whole reply about the metrics that the server's targets
// announce now, byte for byte. What is in it is not checked here.
func (c Client) Metadata(ctx context.Context) ([]byte, error) {
	return c.ask(ctx, http.MethodGet, "/api/v1/metadata", nil)
}

// BuildInfo gives the version of the server.
func (c Client) BuildInfo(ctx context.Context) (string, error) {
	var data struct {
		Version string `json:"version"`
	}
	_, err := c.ask(ctx, http.MethodGet, "/api/v1/status/buildinfo", func(reply []byte) error {
		if err := read(reply, &data); err != nil {
			return err
		}
		if data.Version == "" {
			return errors.New("no version in the reply")
		}
		return nil
	})
	return data.Version, err
}

// Number gives the answer to a query that has one number: one series, with a
// finite value. No series, as when there is no data to work it out from, is an
// error, and so is NaN.
func (c Client) Number(ctx context.Context, query string) (float64, error) {
	var number float64
	_, err := c.ask(ctx, http.MethodGet, "/api/v1/query?query="+url.QueryEscape(query), func(reply []byte) error {
		var data struct {
			Result []struct {
				Value []any `json:"value"` // [seconds since 1970, "value"]
			} `json:"result"`
		}
		if err := read(reply, &data); err != nil {
			return err
		}
		if len(data.Result) != 1 {
			return fmt.Errorf("%d series in the result, want one", len(data.Result))
		}
		if value := data.Result[0].Value; len(value) == 2 {
			text, _ := value[1].(string) // what is not a string stays "", which is no number
			var err error
			number, err = strconv.ParseFloat(text, 64)
			if err == nil && !math.IsNaN(number) && !math.IsInf(number, 0) {
				return nil
			}
		}
		return fmt.Errorf("no number in the value %v", data.Result[0].Value)
	})
	if err != nil {
		return 0, err
	}
	return number, nil
}

// Snapshot makes the server save its data to disk and gives the name of the
// folder under its "snapshots" folder. The server's admin API must be on.
func (c Client) Snapshot(ctx context.Context) (string, error) {
	var data struct {
		Name string `json:"name"`
	}
	_, err := c.ask(ctx, http.MethodPost, "/api/v1/admin/tsdb/snapshot", func(reply []byte) error {
		if err := read(reply, &data); err != nil {
			return err
		}
		// An empty name would make the caller copy every snapshot there is.
		if data.Name == "" {
			return errors.New("no snapshot name in the reply")
		}
		return nil
	})
	return data.Name, err
}

// ask puts one question and gives the whole reply, after it has checked that the
// reply says "success". When check is not nil, it then reads the answer from the
// reply. Every error names the question.
func (c Client) ask(ctx context.Context, method, path string, check func([]byte) error) ([]byte, error) {
	reply, err := c.send(ctx, method, path)
	if err == nil && check != nil {
		err = check(reply)
	}
	if err != nil {
		return nil, fmt.Errorf("ask Prometheus %s %s%s: %w", method, c.url, path, err)
	}
	return reply, nil
}

// send gives the body of the reply, or an error if it is not a whole reply that
// says "success".
func (c Client) send(ctx context.Context, method, path string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, method, c.url+path, nil)
	if err != nil {
		return nil, err
	}
	response, err := c.http.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	code := response.StatusCode
	if err != nil {
		return nil, fmt.Errorf("HTTP %d: reply cut off after %d bytes: %w", code, len(body), err)
	}
	if len(body) == 0 {
		return nil, fmt.Errorf("HTTP %d: empty reply", code)
	}
	var reply struct {
		Status string `json:"status"`
		Error  string `json:"error"`
	}
	if err := json.Unmarshal(body, &reply); err != nil {
		return nil, fmt.Errorf("HTTP %d: reply of %d bytes is not JSON: %w", code, len(body), err)
	}
	if code != http.StatusOK || reply.Status != "success" {
		return nil, fmt.Errorf("HTTP %d: status %q: %s", code, reply.Status, reply.Error)
	}
	return body, nil
}

// read reads the "data" of a whole reply into data.
func read(reply []byte, data any) error {
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(reply, &envelope); err != nil {
		return err
	}
	if err := json.Unmarshal(envelope.Data, data); err != nil {
		return fmt.Errorf("read the data of the reply: %w", err)
	}
	return nil
}
