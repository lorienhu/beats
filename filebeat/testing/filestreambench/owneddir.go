// Licensed to Elasticsearch B.V. under one or more contributor
// license agreements. See the NOTICE file distributed with
// this work for additional information regarding copyright
// ownership. Elasticsearch B.V. licenses this file to you under
// the Apache License, Version 2.0 (the "License"); you may
// not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied.  See the License for the
// specific language governing permissions and limitations
// under the License.

package filestreambench

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// ownedMarker marks a dir that the harness created and may clear again.
const ownedMarker = ".filestreambench"

// resetOwnedDir leaves dir empty but for its marker, creating it if needed.
// It refuses a non-empty dir without the marker, so that a mistyped path never
// loses data. The marker stays, so that an interrupted reset can be retried.
func resetOwnedDir(dir string) error {
	entries, err := os.ReadDir(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return fmt.Errorf("read %s: %w", dir, err)
	case len(entries) > 0 && !slices.ContainsFunc(entries, isOwnedMarker):
		return fmt.Errorf("refusing to clear %s: it is not empty and filestream-bench did not create it", dir)
	}
	for _, e := range entries {
		if !isOwnedMarker(e) {
			if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
				return fmt.Errorf("clear %s: %w", dir, err)
			}
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	if err := os.WriteFile(filepath.Join(dir, ownedMarker), nil, 0o644); err != nil {
		return fmt.Errorf("mark %s: %w", dir, err)
	}
	return nil
}

// isOwnedMarker accepts only a regular file, so that a planted directory or
// symlink cannot authorize clearing a dir.
func isOwnedMarker(e fs.DirEntry) bool { return e.Name() == ownedMarker && e.Type().IsRegular() }
