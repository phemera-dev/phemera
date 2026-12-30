package command

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnknownCommandNamesASimilarCommand(t *testing.T) {
	t.Parallel()

	// act
	_, err := runPhemera(t, nil, "asse")

	// assert
	require.EqualError(t, err, `unknown command "asse". Did you mean "asset"?`)
	assert.Equal(t, `unknown command "asse". Did you mean "asset"?`, Message(err))
}

func TestUnknownCommandSuggestsNothingWhenNoCommandIsSimilar(t *testing.T) {
	t.Parallel()

	for description, test := range map[string]struct {
		arguments []string
		message   string
	}{
		"command":    {[]string{"xyz"}, `unknown command "xyz"`},
		"subcommand": {[]string{"asset", "zzz"}, `unknown command "zzz"`},
	} {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			_, err := runPhemera(t, nil, test.arguments...)

			// assert
			require.EqualError(t, err, test.message)
			assert.Equal(t, test.message, Message(err))
		})
	}
}
