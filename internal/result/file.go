package result

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

// The one format of the files this package reads.
const format = 1

// ReadReplay reads a replay output. It refuses a field it does not know.
func ReadReplay(r io.Reader) (Replay, error) {
	var replay Replay
	err := ReadStrict(r, &replay)
	if err == nil && replay.Format != format {
		err = fmt.Errorf("format %d, want %d", replay.Format, format)
	}
	if err != nil {
		return Replay{}, fmt.Errorf("read replay output: %w", err)
	}
	return replay, nil
}

// ReadScore reads a score. It refuses a field it does not know.
func ReadScore(r io.Reader) (Score, error) {
	var score Score
	err := ReadStrict(r, &score)
	if err == nil && score.Format != format {
		err = fmt.Errorf("format %d, want %d", score.Format, format)
	}
	if err != nil {
		return Score{}, fmt.Errorf("read score: %w", err)
	}
	return score, nil
}

// ReadStrict reads one JSON value into v. A field that v does not have is an
// error, so that a misspelt or newer field is not dropped without a word. So is
// anything after the value.
func ReadStrict(r io.Reader, v any) error {
	decoder := json.NewDecoder(r)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(v); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("more text after the JSON value")
	}
	return nil
}

// WriteJSON writes v indented, for people to read too. If v cannot be written as
// JSON, nothing is written.
func WriteJSON(w io.Writer, v any) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(v); err != nil {
		return fmt.Errorf("write %T as JSON: %w", v, err)
	}
	return nil
}

// Time is a time as our files have it: UTC, with three digits of a second. A
// type that holds times writes them through this one.
type Time time.Time

// MarshalJSON cuts off what is finer than a millisecond.
func (t Time) MarshalJSON() ([]byte, error) {
	utc := time.Time(t).UTC()
	if year := utc.Year(); year < 0 || year > 9999 {
		return nil, fmt.Errorf("write the time %v: the year does not fit in four digits", utc)
	}
	return []byte(utc.Format(`"2006-01-02T15:04:05.000Z"`)), nil
}
