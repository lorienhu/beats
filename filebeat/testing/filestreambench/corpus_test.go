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
	"bufio"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCorpusSpecValidate(t *testing.T) {
	tests := []struct {
		name    string
		spec    CorpusSpec
		wantErr bool
	}{
		{"default", DefaultCorpusSpec(100_000), false},
		{"one file", DefaultCorpusSpec(1), false},
		{"no files", DefaultCorpusSpec(0), true},
		{"too many files", DefaultCorpusSpec(maxFiles + 1), true},
		{"files within the fingerprint", CorpusSpec{Files: 10, LinesPerFile: 12, FilesPerDir: 10}, true},
		{"too many lines", CorpusSpec{Files: 10, LinesPerFile: 100, FilesPerDir: 10}, true},
		{"no files per dir", CorpusSpec{Files: 10, LinesPerFile: 15}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.spec.Validate()
			if tc.wantErr {
				assert.Errorf(t, err, "Validate(%+v)", tc.spec)
			} else {
				assert.NoErrorf(t, err, "Validate(%+v)", tc.spec)
			}
		})
	}
}

func TestGenerateCorpus(t *testing.T) {
	spec := CorpusSpec{Files: 1000, LinesPerFile: 15, FilesPerDir: 300}
	c, err := GenerateCorpus(t.Context(), filepath.Join(t.TempDir(), "corpus"), spec)
	require.NoError(t, err, "generate corpus")

	paths, err := filepath.Glob(c.Glob())
	require.NoError(t, err, "glob corpus")
	assert.Len(t, paths, spec.Files, "the glob should match every file")

	seen := newBitset(spec.TotalLines())
	prefixes := map[string]string{}
	var total int64
	for i := range spec.Files {
		data, err := os.ReadFile(c.FilePath(i))
		require.NoErrorf(t, err, "read file %d", i)
		total += int64(len(data))
		require.Lenf(t, data, 1200, "size of file %d", i)

		prefix := string(data[:fingerprintBytes])
		if other, dup := prefixes[prefix]; dup {
			t.Errorf("files %s and %s share their first %d bytes", other, c.FilePath(i), fingerprintBytes)
		}
		prefixes[prefix] = c.FilePath(i)

		var lids []int64
		sc := bufio.NewScanner(bytes.NewReader(data))
		for sc.Scan() {
			assert.Lenf(t, sc.Text(), LineBytes-1, "line length in file %d", i)
			forEachLID(sc.Bytes(), func(lid int64) {
				lids = append(lids, lid)
				assert.Falsef(t, seen.set(lid), "LID %d appears twice", lid)
			})
		}
		want := make([]int64, spec.LinesPerFile)
		for j := range want {
			want[j] = int64(i*spec.LinesPerFile + j)
		}
		assert.Equalf(t, want, lids, "LIDs of file %d", i)
	}
	assert.Equal(t, spec.TotalBytes(), total, "corpus size")
	assert.Equal(t, spec.TotalLines(), seen.count(), "LIDs should cover [0, total)")
}

func TestGenerateCorpusReplacesPrevious(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "corpus")
	for _, files := range []int{25, 20} {
		c, err := GenerateCorpus(t.Context(), dir, CorpusSpec{Files: files, LinesPerFile: 15, FilesPerDir: 10})
		require.NoErrorf(t, err, "generate %d files", files)
		paths, err := filepath.Glob(c.Glob())
		require.NoError(t, err, "glob corpus")
		assert.Lenf(t, paths, files, "a corpus of %d files should hold no file of the previous one", files)
	}
}

func TestGenerateCorpusRefusesForeignDir(t *testing.T) {
	dir := t.TempDir()
	precious := filepath.Join(dir, "precious.txt")
	require.NoError(t, os.WriteFile(precious, []byte("keep"), 0o600), "write foreign file")
	_, err := GenerateCorpus(t.Context(), dir, DefaultCorpusSpec(10))
	assert.Error(t, err, "a non-empty dir without a corpus must not be replaced")
	assert.FileExists(t, precious, "the foreign file must survive")
}

func TestGenerateCorpusEmptyDir(t *testing.T) {
	_, err := GenerateCorpus(t.Context(), t.TempDir(), DefaultCorpusSpec(10))
	assert.NoError(t, err, "an existing empty dir can hold a new corpus")
}

func TestCorpusLineLength(t *testing.T) {
	spec := CorpusSpec{Files: maxFiles, LinesPerFile: maxLinesPerFile, FilesPerDir: 1000}
	for _, lid := range []int64{0, 1, spec.TotalLines() - 1} {
		assert.Lenf(t, spec.appendLine(nil, lid), LineBytes, "line with LID %d", lid)
	}
}

func TestGenerateCorpusCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	dir := filepath.Join(t.TempDir(), "corpus")
	_, err := GenerateCorpus(ctx, dir, DefaultCorpusSpec(10))
	assert.ErrorIs(t, err, context.Canceled, "generation should stop on cancellation")

	c, err := GenerateCorpus(t.Context(), dir, DefaultCorpusSpec(10))
	require.NoError(t, err, "an interrupted corpus should be replaced")
	paths, err := filepath.Glob(c.Glob())
	require.NoError(t, err, "glob corpus")
	assert.Len(t, paths, 10, "the regenerated corpus is complete")
}
