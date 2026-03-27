package rollcall

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTypeFilterSpec_ToFunc(T *testing.T) {
	T.Parallel()

	T.Run("has_suffix filter", func(t *testing.T) {
		t.Parallel()

		spec := &TypeFilterSpec{HasSuffix: "Params"}
		fn, err := spec.ToFunc()

		require.NoError(t, err)
		assert.True(t, fn("CreateUserParams"))
		assert.True(t, fn("UpdateParams"))
		assert.False(t, fn("ParamsCreate"))
		assert.False(t, fn("User"))
	})

	T.Run("has_prefix filter", func(t *testing.T) {
		t.Parallel()

		spec := &TypeFilterSpec{HasPrefix: "Create"}
		fn, err := spec.ToFunc()

		require.NoError(t, err)
		assert.True(t, fn("CreateUser"))
		assert.False(t, fn("UpdateUser"))
	})

	T.Run("contains_any filter", func(t *testing.T) {
		t.Parallel()

		spec := &TypeFilterSpec{ContainsAny: []string{"Input", "Response"}}
		fn, err := spec.ToFunc()

		require.NoError(t, err)
		assert.True(t, fn("CreateUserInput"))
		assert.True(t, fn("GetUserResponse"))
		assert.False(t, fn("UserService"))
	})

	T.Run("combined filters are AND-ed", func(t *testing.T) {
		t.Parallel()

		spec := &TypeFilterSpec{
			HasSuffix:   "Input",
			ContainsAny: []string{"Create", "Update"},
		}
		fn, err := spec.ToFunc()

		require.NoError(t, err)
		assert.True(t, fn("CreateUserInput"))
		assert.True(t, fn("UpdateInput"))
		assert.False(t, fn("CreateUserOutput"))
		assert.False(t, fn("DeleteInput"))
	})

	T.Run("empty filter returns error", func(t *testing.T) {
		t.Parallel()

		spec := &TypeFilterSpec{}
		fn, err := spec.ToFunc()

		assert.Nil(t, fn)
		assert.Error(t, err)
	})
}

func TestLoadConfig(T *testing.T) {
	T.Parallel()

	T.Run("loads valid config", func(t *testing.T) {
		t.Parallel()

		content := `checks:
  - source_pkg: "internal/generated"
    target_pkgs:
      - "internal/repo"
    type_filter:
      has_suffix: "Params"
    pattern_type: "function_call_args"
    target_field_name: "generatedQuerier"
    description: "repo Params"
  - source_pkg: "internal/domain"
    target_pkgs:
      - "internal/converters"
    type_filter:
      contains_any: ["Input", "Response"]
    pattern_type: "struct_literals"
    description: "gRPC converters"
`
		dir := t.TempDir()
		path := filepath.Join(dir, ".rollcall.yml")
		err := os.WriteFile(path, []byte(content), 0o600)
		require.NoError(t, err)

		config, err := LoadConfig(path)

		require.NoError(t, err)
		require.Len(t, config.Checks, 2)

		assert.Equal(t, "internal/generated", config.Checks[0].SourcePkg)
		assert.Equal(t, "function_call_args", config.Checks[0].PatternType)
		assert.Equal(t, "generatedQuerier", config.Checks[0].TargetFieldName)
		assert.Equal(t, "Params", config.Checks[0].TypeFilter.HasSuffix)

		assert.Equal(t, "internal/domain", config.Checks[1].SourcePkg)
		assert.Equal(t, "struct_literals", config.Checks[1].PatternType)
		assert.Equal(t, []string{"Input", "Response"}, config.Checks[1].TypeFilter.ContainsAny)
	})

	T.Run("returns error for missing file", func(t *testing.T) {
		t.Parallel()

		config, err := LoadConfig("/nonexistent/.rollcall.yml")

		assert.Nil(t, config)
		assert.Error(t, err)
	})

	T.Run("returns error for invalid yaml", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		path := filepath.Join(dir, ".rollcall.yml")
		err := os.WriteFile(path, []byte("invalid: [yaml: {broken"), 0o600)
		require.NoError(t, err)

		config, err := LoadConfig(path)

		assert.Nil(t, config)
		assert.Error(t, err)
	})
}

func TestFileCheckConfig_ToCheckConfig(T *testing.T) {
	T.Parallel()

	T.Run("converts valid config", func(t *testing.T) {
		t.Parallel()

		fc := &FileCheckConfig{
			SourcePkg:       "internal/generated",
			TargetPkgs:      []string{"internal/repo"},
			TypeFilter:      TypeFilterSpec{HasSuffix: "Params"},
			PatternType:     PatternTypeFunctionCallArgs,
			TargetFieldName: "generatedQuerier",
			Description:     "repo Params",
		}

		cc, err := fc.ToCheckConfig()

		require.NoError(t, err)
		assert.Equal(t, "internal/generated", cc.SourcePkg)
		assert.Equal(t, PatternTypeFunctionCallArgs, cc.PatternType)
		assert.NotNil(t, cc.TypeFilter)
		assert.True(t, cc.TypeFilter("CreateParams"))
	})

	T.Run("returns error for empty filter", func(t *testing.T) {
		t.Parallel()

		fc := &FileCheckConfig{
			SourcePkg:   "internal/generated",
			TargetPkgs:  []string{"internal/repo"},
			TypeFilter:  TypeFilterSpec{},
			PatternType: PatternTypeFunctionCallArgs,
			Description: "bad config",
		}

		cc, err := fc.ToCheckConfig()

		assert.Nil(t, cc)
		assert.Error(t, err)
	})
}
