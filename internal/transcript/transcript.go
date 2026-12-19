// Package transcript reads gem-agent, lagent and nagent session transcripts.
//
// The runtimes write the same JSONL shape: a "session" header record
// first, then records of the form {"ts", "kind", "data"}. This package
// only reads; it never writes, moves or deletes a transcript.
package transcript

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// SupportedSchema is the header schema this reader understands.
const SupportedSchema = 2

// Record is one transcript line. Data stays raw so each consumer decodes
// only the kinds it counts.
type Record struct {
	TS   time.Time       `json:"ts"`
	Kind string          `json:"kind"`
	Data json.RawMessage `json:"data"`
}

// Header is the first record's data. The runtimes write more (the
// project, the region, nagent's profile names); only what the report
// counts is decoded.
type Header struct {
	Schema  int    `json:"schema"`
	Version string `json:"version"`
	Model   string `json:"model"`
	// Uses is nagent's assignment at the session's start: each use's
	// backend kind and model. The profile name beside them is free text
	// and is not decoded.
	Uses []Use `json:"uses"`
}

// Use is one entry of a nagent header's assignment.
type Use struct {
	Purpose     string `json:"purpose"`
	BackendKind string `json:"backend_kind"`
	Model       string `json:"model"`
	// Dest is where the use sends the conversation (nagent v0.19.0): a
	// project, location, bucket or server origin. It is kept as raw bytes
	// only to tell whether two assignments send main to the same place
	// (decoded there into a map of raw values and compared, nothing
	// more), and is never put into the report.
	Dest json.RawMessage `json:"dest"`
}

// File is one transcript, read whole.
type File struct {
	Header    Header
	HeaderTS  time.Time
	HasHeader bool
	Records   []Record // every record after the header
	BadLines  int      // lines that were not a JSON record
}

// Discover returns every *.jsonl file under root, sorted, and how many
// directories under it could not be read. The root itself may be a
// symbolic link (a relocated state directory); links below it are not
// followed. A missing root is reported with fs.ErrNotExist.
func Discover(root string) (files []string, unreadableDirs int, err error) {
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, 0, err
	}
	err = filepath.WalkDir(resolved, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			// An unreadable subdirectory is skipped and counted, not
			// fatal: the report counts what it could read.
			if d != nil && d.IsDir() && path != resolved {
				unreadableDirs++
				return fs.SkipDir
			}
			return err
		}
		if d.Type().IsRegular() && strings.HasSuffix(d.Name(), ".jsonl") {
			files = append(files, path)
		}
		return nil
	})
	sort.Strings(files)
	return files, unreadableDirs, err
}

// ReadFile reads one transcript.
func ReadFile(path string) (File, error) {
	f, err := os.Open(path)
	if err != nil {
		return File{}, err
	}
	defer func() { _ = f.Close() }()
	return Read(f)
}

// Read parses a transcript stream. A line that is not a JSON record is
// counted, not fatal: a session still being written can end in a torn
// line. Lines may be very long (inline images), so no line limit applies.
func Read(r io.Reader) (File, error) {
	var out File
	br := bufio.NewReader(r)
	first := true
	for {
		line, err := br.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			var rec Record
			if jerr := json.Unmarshal(line, &rec); jerr != nil || rec.Kind == "" {
				out.BadLines++
			} else if first && rec.Kind == "session" {
				var h Header
				if json.Unmarshal(rec.Data, &h) == nil {
					out.Header, out.HeaderTS, out.HasHeader = h, rec.TS, true
				} else {
					out.BadLines++
				}
			} else {
				out.Records = append(out.Records, rec)
			}
			first = false
		}
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return out, err
		}
	}
}
