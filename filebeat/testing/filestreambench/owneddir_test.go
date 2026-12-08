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
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResetOwnedDir(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(t *testing.T, dir string)
		wantErr bool
	}{
		{"missing dir is created", func(*testing.T, string) {}, false},
		{"empty dir is taken over", func(t *testing.T, dir string) {
			require.NoError(t, os.Mkdir(dir, 0o755), "create dir")
		}, false},
		{"owned dir is cleared", func(t *testing.T, dir string) {
			require.NoError(t, resetOwnedDir(dir), "first reset")
			require.NoError(t, os.MkdirAll(filepath.Join(dir, "sub"), 0o755), "create subdir")
			require.NoError(t, os.WriteFile(filepath.Join(dir, "sub", "f"), []byte("x"), 0o644), "write file")
		}, false},
		{"foreign dir is refused", func(t *testing.T, dir string) {
			require.NoError(t, os.Mkdir(dir, 0o755), "create dir")
			require.NoError(t, os.WriteFile(filepath.Join(dir, "precious.txt"), []byte("keep"), 0o600), "write foreign file")
		}, true},
		{"directory marker is refused", func(t *testing.T, dir string) {
			require.NoError(t, os.MkdirAll(filepath.Join(dir, ownedMarker), 0o755), "create marker dir")
			require.NoError(t, os.WriteFile(filepath.Join(dir, "precious.txt"), []byte("keep"), 0o600), "write foreign file")
		}, true},
		{"symlink marker is refused", func(t *testing.T, dir string) {
			if runtime.GOOS == "windows" {
				t.Skip("creating symlinks needs privileges on Windows")
			}
			require.NoError(t, os.Mkdir(dir, 0o755), "create dir")
			require.NoError(t, os.WriteFile(filepath.Join(dir, "precious.txt"), []byte("keep"), 0o600), "write foreign file")
			require.NoError(t, os.Symlink("precious.txt", filepath.Join(dir, ownedMarker)), "plant marker symlink")
		}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "d")
			tc.setup(t, dir)
			err := resetOwnedDir(dir)
			entries, readErr := os.ReadDir(dir)
			require.NoError(t, readErr, "read dir")
			names := make([]string, 0, len(entries))
			for _, e := range entries {
				names = append(names, e.Name())
			}
			if tc.wantErr {
				assert.Error(t, err, "resetOwnedDir")
				data, readErr := os.ReadFile(filepath.Join(dir, "precious.txt"))
				assert.NoError(t, readErr, "a foreign dir must keep its files")
				assert.Equal(t, "keep", string(data), "a foreign file must keep its content")
				return
			}
			assert.NoError(t, err, "resetOwnedDir")
			assert.Equal(t, []string{ownedMarker}, names, "only the marker should remain")
		})
	}
}
