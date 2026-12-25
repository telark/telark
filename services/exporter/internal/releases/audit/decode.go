package audit

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/telark/telark/internal/releases/ingest"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

var (
	errNotList = errors.New(errNotListText)
	errBody    = errors.New(errBodyText)
	errEvents  = errors.New(errEventsText)
)

func Decode(r io.Reader, input, importer string) (events []model.Event, skipped int, err error) {
	c := &collector{input: input, importer: importer}
	if err := c.list(json.NewDecoder(&shallow{source: r})); err != nil {
		return nil, none, err
	}
	return c.events, c.skipped, nil
}

func DecodeLines(r io.Reader, input, importer string) (events []model.Event, skipped int, err error) {
	c := &collector{input: input, importer: importer}
	lines := bufio.NewScanner(&shallow{source: r, lines: true})
	lines.Buffer(make([]byte, none, lineStart), ingest.MaxBodyBytes+one)
	for lines.Scan() {
		if line := bytes.TrimSpace(lines.Bytes()); len(line) > none {
			if err := c.add(line); err != nil {
				return nil, none, err
			}
		}
	}
	if err := lines.Err(); err != nil {
		return nil, none, fmt.Errorf(errDecodeBody, errBody, err)
	}
	return c.events, c.skipped, nil
}

func (c *collector) list(decoder *json.Decoder) error {
	var kind, version string
	if err := open(decoder, json.Delim('{')); err != nil {
		return err
	}
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return fmt.Errorf(errDecodeBody, errBody, err)
		}
		switch key {
		case keyKind:
			err = value(decoder, &kind)
		case keyVersion:
			err = value(decoder, &version)
		case keyItems:
			err = c.items(decoder)
		default:
			err = value(decoder, &json.RawMessage{})
		}
		if err != nil {
			return err
		}
	}
	if _, err := decoder.Token(); err != nil {
		return fmt.Errorf(errDecodeBody, errBody, err)
	}
	if kind != listKind || version != listVersion {
		return errNotList
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errBody
	}
	return nil
}

func (c *collector) items(decoder *json.Decoder) error {
	if err := open(decoder, json.Delim('[')); err != nil {
		return err
	}
	for decoder.More() {
		var raw json.RawMessage
		if err := value(decoder, &raw); err != nil {
			return err
		}
		if err := c.add(raw); err != nil {
			return err
		}
	}
	_, err := decoder.Token()
	if err != nil {
		return fmt.Errorf(errDecodeBody, errBody, err)
	}
	return nil
}

func (c *collector) add(raw []byte) error {
	event, kept := reduce(raw)
	if !kept {
		c.skipped++
		return nil
	}
	if len(c.events) == ingest.MaxEvents {
		return errEvents
	}
	event.Input, event.Importer = c.input, c.importer
	c.events = append(c.events, event)
	return nil
}

func open(decoder *json.Decoder, want json.Delim) error {
	got, err := decoder.Token()
	if err != nil {
		return fmt.Errorf(errDecodeBody, errBody, err)
	}
	if got != want {
		return errNotList
	}
	return nil
}

func value(decoder *json.Decoder, into any) error {
	if err := decoder.Decode(into); err != nil {
		return fmt.Errorf(errDecodeBody, errBody, err)
	}
	return nil
}
