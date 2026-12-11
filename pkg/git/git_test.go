// Copyright 2016 Palantir Technologies, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package git_test

import (
	"os"
	"path"
	"regexp"
	"testing"

	"github.com/nmiyake/pkg/dirs"
	"github.com/palantir/distgo/pkg/git"
	"github.com/palantir/pkg/gittest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProjectVersion(t *testing.T) {
	tmp, cleanup, err := dirs.TempDir("", "")
	defer cleanup()
	require.NoError(t, err)

	for i, currCase := range []struct {
		gitOperations func(gitDir string)
		want          string
	}{
		{
			gitOperations: func(gitDir string) {},
			want:          "^unspecified$",
		},
		{
			gitOperations: func(gitDir string) {
				gittest.CreateBranch(t, gitDir, "featureBranch")
				gittest.CommitRandomFile(t, gitDir, "commit on feature branch")
				gittest.CreateGitTag(t, gitDir, "featureBranchTag1.0")
				gittest.RunGitCommand(t, gitDir, "checkout", "master")
			},
			want: "^unspecified$",
		},
		{
			gitOperations: func(gitDir string) {
				gittest.CommitRandomFile(t, gitDir, "Second commit")
				err = os.WriteFile(path.Join(gitDir, "foo"), []byte("foo"), 0644)
				require.NoError(t, err)
			},
			want: "^unspecified$",
		},
		{
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "0.0.1")
			},
			want: "^" + regexp.QuoteMeta("0.0.1") + "$",
		},
		{
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "1.0.1")
				gittest.CreateGitTag(t, gitDir, "0.0.1")
			},
			// if same commit has multiple tags, matches based on order returned by git
			want: "^" + regexp.QuoteMeta("0.0.1") + "$",
		},
		{
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "v0.0.1")
			},
			want: "^" + regexp.QuoteMeta("0.0.1") + "$",
		},
		{
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "version-string")
			},
			want: "^" + regexp.QuoteMeta("version-string") + "$",
		},
		{
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "0.0.1")
				err = os.WriteFile(path.Join(gitDir, "foo"), []byte("foo"), 0644)
				require.NoError(t, err)
			},
			want: "^" + regexp.QuoteMeta("0.0.1.dirty") + "$",
		},
		{
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "0.0.1")
				gittest.CommitRandomFile(t, gitDir, "Second commit")
			},
			want: "^" + regexp.QuoteMeta("0.0.1-1-g") + "[a-f0-9]{7}$",
		},
		{
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "0.0.1")
				gittest.CommitRandomFile(t, gitDir, "Second commit")
				err = os.WriteFile(path.Join(gitDir, "foo"), []byte("foo"), 0644)
				require.NoError(t, err)
			},
			want: "^" + regexp.QuoteMeta("0.0.1-1-g") + "[a-f0-9]{7}" + regexp.QuoteMeta(".dirty") + "$",
		},
		{
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "v1.0.0")
			},
			want: "^" + regexp.QuoteMeta("1.0.0") + "$",
		},
		{
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "0.0.1")

				gittest.CreateBranch(t, gitDir, "hotfix-branch")
				gittest.CommitRandomFile(t, gitDir, "hotfix commit")
				gittest.CreateGitTag(t, gitDir, "0.0.1-hotfix")

				gittest.RunGitCommand(t, gitDir, "checkout", "master")
				gittest.Merge(t, gitDir, "hotfix-branch")
			},
			want: "^" + regexp.QuoteMeta("0.0.1-1-g") + "[a-f0-9]{7}$",
		},
		{
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "0.0.1")

				gittest.CreateBranch(t, gitDir, "hotfix-branch")
				gittest.CommitRandomFile(t, gitDir, "hotfix commit")
				gittest.CreateGitTag(t, gitDir, "0.0.1-hotfix")

				gittest.RunGitCommand(t, gitDir, "checkout", "master")
				gittest.Merge(t, gitDir, "hotfix-branch")

				gittest.CreateGitTag(t, gitDir, "0.0.2")
			},
			want: "^" + regexp.QuoteMeta("0.0.2") + "$",
		},
		{
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "v1.0.0")
				gittest.CommitRandomFile(t, gitDir, "Second commit")
				gittest.CreateGitTag(t, gitDir, "foo/v2.0.0")
				gittest.CreateGitTag(t, gitDir, "foo/bar/v3.0.0")
			},
			want: "^" + regexp.QuoteMeta("1.0.0-1-g") + "[a-f0-9]{7}$",
		},
		{
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "foo/v2.0.0")
			},
			want: "^unspecified$",
		},
	} {
		currTmp, err := os.MkdirTemp(tmp, "")
		require.NoError(t, err)

		gittest.InitGitDir(t, currTmp)
		currCase.gitOperations(currTmp)

		got, err := git.ProjectVersion(currTmp)
		require.NoError(t, err)

		assert.Regexp(t, currCase.want, got, "Case %d", i)
	}
}

func TestProjectVersionWithPrefix(t *testing.T) {
	tmp, cleanup, err := dirs.TempDir("", "")
	defer cleanup()
	require.NoError(t, err)

	for i, currCase := range []struct {
		gitOperations func(gitDir string)
		tagPrefix     string
		want          string
	}{
		{
			gitOperations: func(gitDir string) {},
			want:          "^unspecified$",
		},
		{
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "@org/product-1@0.0.1")
				gittest.CreateGitTag(t, gitDir, "@org/product-2@0.0.2")
			},
			tagPrefix: "@org/product-2@",
			want:      "^" + regexp.QuoteMeta("@org/product-2@0.0.2") + "$",
		},
		{
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "@org/product-1@0.0.1")
				gittest.CommitRandomFile(t, gitDir, "first modification")

				gittest.CommitRandomFile(t, gitDir, "second modification")
				gittest.CreateGitTag(t, gitDir, "@org/product-2@0.0.2")

				gittest.CommitRandomFile(t, gitDir, "third modification")
			},
			tagPrefix: "@org/product-1@",
			want:      "^" + regexp.QuoteMeta("@org/product-1@0.0.1-3-g") + "[a-f0-9]{7}$",
		},
		{
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "@org/product-1@0.0.1")
				gittest.CommitRandomFile(t, gitDir, "first modification")

				gittest.CommitRandomFile(t, gitDir, "second modification")
				gittest.CreateGitTag(t, gitDir, "@org/product-2@0.0.2")

				gittest.CommitRandomFile(t, gitDir, "third modification")
			},
			tagPrefix: "@org/product-2@",
			want:      "^" + regexp.QuoteMeta("@org/product-2@0.0.2-1-g") + "[a-f0-9]{7}$",
		},
	} {
		currTmp, err := os.MkdirTemp(tmp, "")
		require.NoError(t, err)

		gittest.InitGitDir(t, currTmp)
		currCase.gitOperations(currTmp)

		got, err := git.ProjectVersionWithPrefix(currTmp, currCase.tagPrefix)
		require.NoError(t, err)

		assert.Regexp(t, currCase.want, got, "Case %d", i)
	}
}

func TestModuleVersion(t *testing.T) {
	tmp, cleanup, err := dirs.TempDir("", "")
	defer cleanup()
	require.NoError(t, err)

	for _, tc := range []struct {
		name          string
		gitOperations func(gitDir string)
		subdir        string
		moduleDir     string
		// modulePath is written to the "go.mod" file of moduleDir if not empty
		modulePath string
		want       string
	}{
		{
			name:          "no tags",
			gitOperations: func(gitDir string) {},
			moduleDir:     "foo",
			want:          "^unspecified$",
		},
		{
			name: "only other module tags",
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "v1.0.0")
				gittest.CreateGitTag(t, gitDir, "foo/bar/v3.0.0")
			},
			moduleDir: "foo",
			want:      "^unspecified$",
		},
		{
			name: "module tag",
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "foo/v2.0.0")
				gittest.CommitRandomFile(t, gitDir, "Second commit")
				gittest.CreateGitTag(t, gitDir, "v1.0.0")
				gittest.CreateGitTag(t, gitDir, "foo/bar/v3.0.0")
			},
			moduleDir: "foo",
			want:      "^" + regexp.QuoteMeta("2.0.0-1-g") + "[a-f0-9]{7}$",
		},
		{
			name: "nested module tag",
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "foo/v2.0.0")
				gittest.CreateGitTag(t, gitDir, "foo/bar/v3.0.0")
			},
			moduleDir: "./foo/bar/",
			want:      "^" + regexp.QuoteMeta("3.0.0") + "$",
		},
		{
			name: "root module",
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "v1.0.0")
				gittest.CreateGitTag(t, gitDir, "foo/v2.0.0")
			},
			moduleDir: ".",
			want:      "^" + regexp.QuoteMeta("1.0.0") + "$",
		},
		{
			name: "major version subdirectory",
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "foo/v2.1.0")
				gittest.CreateGitTag(t, gitDir, "foo/v3.0.0")
			},
			moduleDir:  "foo/v2",
			modulePath: "example.com/repo/foo/v2",
			want:       "^" + regexp.QuoteMeta("2.1.0") + "$",
		},
		{
			name: "major version in module directory",
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "foo/v1.0.0")
				gittest.CreateGitTag(t, gitDir, "foo/v2.1.0")
				gittest.CreateGitTag(t, gitDir, "foo/v3.0.0")
			},
			moduleDir:  "foo",
			modulePath: "example.com/repo/foo/v2",
			want:       "^" + regexp.QuoteMeta("2.1.0") + "$",
		},
		{
			name: "major version subdirectory of the repository root",
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "v1.0.0")
				gittest.CreateGitTag(t, gitDir, "v2.1.0")
			},
			moduleDir:  "v2",
			modulePath: "example.com/repo/v2",
			want:       "^" + regexp.QuoteMeta("2.1.0") + "$",
		},
		{
			name: "module without major version suffix ignores later major versions",
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "foo/v1.2.0")
				gittest.CommitRandomFile(t, gitDir, "Second commit")
				gittest.CreateGitTag(t, gitDir, "foo/v2.0.0")
				gittest.CreateGitTag(t, gitDir, "foo/v10.0.0")
			},
			moduleDir:  "foo",
			modulePath: "example.com/repo/foo",
			want:       "^" + regexp.QuoteMeta("1.2.0-1-g") + "[a-f0-9]{7}$",
		},
		{
			name: "module relative to a subdirectory of the repository",
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "v1.0.0")
				gittest.CreateGitTag(t, gitDir, "sub/v2.0.0")
				gittest.CreateGitTag(t, gitDir, "sub/foo/v3.0.0")
			},
			subdir:    "sub",
			moduleDir: "foo",
			want:      "^" + regexp.QuoteMeta("3.0.0") + "$",
		},
		{
			name: "module of a subdirectory of the repository",
			gitOperations: func(gitDir string) {
				gittest.CreateGitTag(t, gitDir, "v1.0.0")
				gittest.CreateGitTag(t, gitDir, "sub/v2.0.0")
				gittest.CreateGitTag(t, gitDir, "sub/foo/v3.0.0")
			},
			subdir:    "sub",
			moduleDir: ".",
			want:      "^" + regexp.QuoteMeta("2.0.0") + "$",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			currTmp, err := os.MkdirTemp(tmp, "")
			require.NoError(t, err)

			gitDir := path.Join(currTmp, tc.subdir)
			require.NoError(t, os.MkdirAll(gitDir, 0755))
			if tc.modulePath != "" {
				writeGoMod(t, path.Join(gitDir, tc.moduleDir), tc.modulePath)
			}
			gittest.InitGitDir(t, currTmp)
			tc.gitOperations(currTmp)

			got, err := git.ModuleVersion(gitDir, tc.moduleDir)
			require.NoError(t, err)
			assert.Regexp(t, tc.want, got)
		})
	}
}

func TestModuleTagPrefix(t *testing.T) {
	gitDir := t.TempDir()
	gittest.InitGitDir(t, gitDir)
	require.NoError(t, os.MkdirAll(path.Join(gitDir, "sub"), 0755))
	writeGoMod(t, path.Join(gitDir, "foo", "v2"), "example.com/repo/foo/v2")
	writeGoMod(t, path.Join(gitDir, "bar"), "example.com/repo/bar/v3")
	writeGoMod(t, path.Join(gitDir, "v2"), "example.com/repo/v2")

	for _, tc := range []struct {
		dir       string
		moduleDir string
		want      string
	}{
		{dir: ".", moduleDir: ".", want: ""},
		{dir: ".", moduleDir: "", want: ""},
		{dir: ".", moduleDir: "./foo/bar/", want: "foo/bar/v"},
		{dir: ".", moduleDir: "foo/v2", want: "foo/v"},
		{dir: ".", moduleDir: "bar", want: "bar/v"},
		{dir: ".", moduleDir: "v2", want: "v"},
		{dir: ".", moduleDir: "baz/v2", want: "baz/v2/v"},
		{dir: "sub", moduleDir: ".", want: "sub/v"},
		{dir: "sub", moduleDir: "foo", want: "sub/foo/v"},
	} {
		got, err := git.ModuleTagPrefix(path.Join(gitDir, tc.dir), tc.moduleDir)
		require.NoError(t, err)
		assert.Equal(t, tc.want, got, "module %s of %s", tc.moduleDir, tc.dir)
	}

	got, err := git.ModuleTagPrefix(t.TempDir(), "foo")
	require.NoError(t, err)
	assert.Empty(t, got, "outside a repository")
}

func writeGoMod(t *testing.T, dir, modulePath string) {
	require.NoError(t, os.MkdirAll(dir, 0755))
	require.NoError(t, os.WriteFile(path.Join(dir, "go.mod"), []byte("module "+modulePath+"\n"), 0644))
}
