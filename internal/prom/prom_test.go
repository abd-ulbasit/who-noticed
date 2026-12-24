package prom

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Every question, as the recorder asks it, and the words that name it.
var questions = map[string]func(context.Context, Client) error{
	"GET /api/v1/query?query=time()": func(ctx context.Context, c Client) error { _, err := c.Time(ctx); return err },
	"GET /api/v1/rules":              func(ctx context.Context, c Client) error { _, err := c.Rules(ctx); return err },
	"GET /api/v1/metadata":           func(ctx context.Context, c Client) error { _, err := c.Metadata(ctx); return err },
	"GET /api/v1/status/buildinfo":   func(ctx context.Context, c Client) error { _, err := c.BuildInfo(ctx); return err },
	"GET /api/v1/query?query=up":     func(ctx context.Context, c Client) error { _, err := c.Number(ctx, "up"); return err },
	"POST /api/v1/admin/tsdb/snapshot": func(ctx context.Context, c Client) error {
		_, err := c.Snapshot(ctx)
		return err
	},
}

// serve starts a server that answers with handler, and gives a client for it.
func serve(t *testing.T, handler http.HandlerFunc) Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return New(server.URL)
}

// answer is a server that expects one question and gives one reply to it.
func answer(t *testing.T, question, reply string) Client {
	t.Helper()
	return serve(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Method + " " + r.URL.RequestURI(); got != question {
			t.Errorf("asked %q, want %q", got, question)
		}
		io.WriteString(w, reply)
	})
}

func TestTime(t *testing.T) {
	for seconds, want := range map[string]time.Time{
		"1798031483.009": time.Date(2026, 12, 23, 13, 11, 23, 9e6, time.UTC),
		// 1.001 times 1000 is a little under 1001 as a float: it must be rounded, not cut.
		// For times of our years the product is exact, so only a small number shows it.
		"1.001": time.Date(1970, 1, 1, 0, 0, 1, 1e6, time.UTC),
	} {
		c := answer(t, "GET /api/v1/query?query=time()",
			`{"status":"success","data":{"resultType":"scalar","result":[`+seconds+`,"`+seconds+`"]}}`)
		got, err := c.Time(t.Context())
		if err != nil || !got.Equal(want) || got.Location() != time.UTC {
			t.Errorf("got %v, %v, want %v", got, err, want)
		}
	}
}

func TestRulesAndMetadataAreTheBytesOfTheReply(t *testing.T) {
	// Odd spaces, an unknown field and a last newline: reading and writing it again would change them.
	const reply = `{ "status":"success",  "data":{"groups":[],"new_field":1.50} }` + "\n"
	for question, ask := range map[string]func(Client, context.Context) ([]byte, error){
		"GET /api/v1/rules": Client.Rules, "GET /api/v1/metadata": Client.Metadata,
	} {
		got, err := ask(answer(t, question, reply), t.Context())
		if err != nil || !bytes.Equal(got, []byte(reply)) {
			t.Errorf("%s: got %q, %v, want %q", question, got, err, reply)
		}
	}
}

func TestBuildInfoAndSnapshot(t *testing.T) {
	c := answer(t, "GET /api/v1/status/buildinfo", `{"status":"success","data":{"version":"3.17.0","branch":"HEAD"}}`)
	if got, err := c.BuildInfo(t.Context()); err != nil || got != "3.17.0" {
		t.Errorf("version: got %q, %v", got, err)
	}
	c = answer(t, "POST /api/v1/admin/tsdb/snapshot", `{"status":"success","data":{"name":"20261224T101503Z-2be6"}}`)
	if got, err := c.Snapshot(t.Context()); err != nil || got != "20261224T101503Z-2be6" {
		t.Errorf("snapshot: got %q, %v", got, err)
	}
}

func TestNumber(t *testing.T) {
	// Every character here means something else in an address, if it is not escaped.
	const query = `max(rate(a_total{b="c d&e=f+g%h#i"}[5m]))`
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query(); r.Method != http.MethodGet || r.URL.Path != "/api/v1/query" ||
			len(got) != 1 || got.Get("query") != query {
			t.Errorf("asked %s %s, want the query %q", r.Method, r.URL.RequestURI(), query)
		}
		io.WriteString(w, `{"status":"success","data":{"resultType":"vector",
			"result":[{"metric":{},"value":[1798031483.009,"0.1873"]}]}}`)
	})
	if got, err := c.Number(t.Context(), query); err != nil || got != 0.1873 {
		t.Errorf("got %v, %v, want 0.1873", got, err)
	}
}

// Each bad reply must be an error that says which question was asked and what was
// wrong, for every question.
func TestBadReplies(t *testing.T) {
	const ok = `{"status":"success","data":{}}`
	reply := func(code int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(code)
			io.WriteString(w, body)
		}
	}
	for name, bad := range map[string]struct {
		handler http.HandlerFunc
		want    string
	}{
		"no reply at all": {func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, "EOF"},
		"empty body":      {reply(200, ""), "empty reply"},
		// All of the JSON arrives, but less than the reply said it would send.
		"body shorter than announced": {func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "1000")
			io.WriteString(w, ok)
		}, "cut off after 30 bytes"},
		// No length to compare with: only the JSON shows that the end is missing.
		"half of the JSON": {reply(200, ok[:20]), "not JSON"},
		"status error": {reply(422, `{"status":"error","errorType":"execution","error":"admin APIs disabled"}`),
			`status "error": admin APIs disabled`},
		"no status":             {reply(200, `{}`), `status ""`},
		"success with HTTP 503": {reply(503, ok), "HTTP 503"},
	} {
		for question, ask := range questions {
			err := ask(t.Context(), serve(t, bad.handler))
			method, path, _ := strings.Cut(question, " ")
			path, _, _ = strings.Cut(path, "?")
			if err == nil || !strings.Contains(err.Error(), method) || !strings.Contains(err.Error(), path) ||
				!strings.Contains(err.Error(), bad.want) {
				t.Errorf("%s, %s: got error %v, want one with %q and the question", name, question, err, bad.want)
			}
		}
	}
}

// A reply can say "success" and still not hold what was asked for. The error says
// what was missing.
func TestRepliesWithoutTheAnswer(t *testing.T) {
	const noData = "read the data of the reply"
	const one, none = `{"value":[1,"1"]}`, "no number in the value"
	for question, replies := range map[string]map[string]string{ // question, reply, part of the error
		"GET /api/v1/query?query=time()": {
			`{"status":"success"}`: noData,
			`{"status":"success","data":{"resultType":"vector","result":[]}}`:                          "no time in the result",
			`{"status":"success","data":{"resultType":"scalar","result":["1798031483","1798031483"]}}`: "no time in the result",
		},
		"GET /api/v1/query?query=up": {
			`{"status":"success"}`: noData,
			`{"status":"success","data":{"resultType":"scalar","result":[1,"1"]}}`: noData,
			`{"status":"success","data":{"result":[]}}`:                            "0 series in the result",
			`{"status":"success","data":{"result":[` + one + `,` + one + `]}}`:     "2 series in the result",
			`{"status":"success","data":{"result":[{"metric":{}}]}}`:               none,
			`{"status":"success","data":{"result":[{"value":[1,2]}]}}`:             none,
			`{"status":"success","data":{"result":[{"value":[1,"much"]}]}}`:        none,
			`{"status":"success","data":{"result":[{"value":[1,"NaN"]}]}}`:         none,
			`{"status":"success","data":{"result":[{"value":[1,"+Inf"]}]}}`:        none,
			`{"status":"success","data":{"result":[{"value":[1,"-Inf"]}]}}`:        none,
		},
		"GET /api/v1/status/buildinfo": {
			`{"status":"success"}`:           noData,
			`{"status":"success","data":{}}`: "no version in the reply",
		},
		"POST /api/v1/admin/tsdb/snapshot": {
			`{"status":"success"}`:                    noData,
			`{"status":"success","data":{"name":""}}`: "no snapshot name in the reply",
		},
	} {
		for reply, want := range replies {
			c := serve(t, func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, reply) })
			if err := questions[question](t.Context(), c); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s, %s: got error %v, want one with %q", question, reply, err, want)
			}
		}
	}
}

// Left to itself, net/http asks again when a connection that it used before gives
// no reply, and the empty reply is never seen.
func TestNoReplyIsNotHiddenByAskingAgain(t *testing.T) {
	var asked atomic.Int32
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		if asked.Add(1) == 2 {
			panic(http.ErrAbortHandler) // hang up without a reply
		}
		io.WriteString(w, `{"status":"success","data":{}}`)
	})
	if _, err := c.Rules(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Rules(t.Context()); err == nil || asked.Load() != 2 {
		t.Errorf("second question: error %v after %d requests, want an error after 2", err, asked.Load())
	}
}

func TestContextEndsAQuestion(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for question, ask := range questions {
		c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, `{"status":"success","data":{"result":[1,"1"],"version":"1","name":"a"}}`)
		})
		// The caller must be able to tell this from other failures.
		if err := ask(ctx, c); !errors.Is(err, context.Canceled) {
			t.Errorf("%s: got error %v, want context.Canceled, as the context had ended", question, err)
		}
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// holdsTime says whether the reply has a number where the time belongs. A client
// that found none would give 1970, which is not the zero time.Time, and a reply
// may really say 0. So the reply is what is looked at, not the time.
func holdsTime(reply string) bool {
	var sent struct {
		Data struct {
			Result []any `json:"result"`
		} `json:"data"`
	}
	// An error still leaves what could be read, and what could not is no number.
	_ = json.Unmarshal([]byte(reply), &sent)
	if len(sent.Data.Result) != 2 {
		return false
	}
	_, isNumber := sent.Data.Result[0].(float64)
	return isNumber
}

// No reply, however odd, may stop the recorder with a panic. Rules gives only the
// bytes of a reply with code 200. Time, BuildInfo and Snapshot may not take a
// reply without their answer as an answer.
func FuzzReply(f *testing.F) {
	f.Add(200, `{"status":"success","data":{"result":[1798031483.009,"1798031483.009"]}}`)
	f.Add(200, `{"status":"success","data":{"version":"3.17.0","name":"20261224T101503Z-2be6"}}`)
	f.Add(200, `{"status":"success","data":null}`)
	f.Add(200, `{"status":"success","data":{"result":[{"value":[1798031483.009,"0.004"]}]}}`)
	f.Add(200, `{"status":"success","data":{"result":[{"value":[1798031483.009,"NaN"]}]}}`)
	f.Add(503, `{"status":"error","error":"x"}`)
	f.Add(200, ``)
	f.Fuzz(func(t *testing.T, code int, body string) {
		c := New("http://prometheus.invalid")
		c.http.Transport = transport(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}, nil
		})
		if reply, err := c.Rules(t.Context()); err == nil && (code != 200 || string(reply) != body) {
			t.Errorf("code %d, reply %q: taken as %q", code, body, reply)
		}
		if at, err := c.Time(t.Context()); err == nil && !holdsTime(body) {
			t.Errorf("reply %q: no time in it, but taken as %v", body, at)
		}
		if version, err := c.BuildInfo(t.Context()); err == nil && version == "" {
			t.Errorf("reply %q: no version, no error", body)
		}
		if name, err := c.Snapshot(t.Context()); err == nil && name == "" {
			t.Errorf("reply %q: no name, no error", body)
		}
		if number, err := c.Number(t.Context(), "up"); err == nil && (math.IsNaN(number) || math.IsInf(number, 0)) {
			t.Errorf("reply %q: taken as the number %v", body, number)
		}
	})
}
